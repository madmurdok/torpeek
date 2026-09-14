package web

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Reading the accepted design directions, and the served stylesheets, and
// failing when a control has drifted off the one without anybody saying so.
// ---------------------------------------------------------------------------

// designRule is one flat rule: the selectors it was written with, the selector
// this file compares by (normalised, see normaliseSelector), and its
// declarations in source order.
type designRule struct {
	file   string
	line   int
	raw    string // the selector exactly as written, for failure messages
	sel    string // normalised
	atRule string // the @media/@supports condition this rule sits inside, "" at top level
	decls  []designDecl
	byProp map[string]string
}

type designDecl struct {
	prop, value string
}

var cssCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)

// parseFlatCSS walks one stylesheet and returns its rules. It is a scanner
// rather than a parser because that is all this file needs and all the
// stylesheets contain: torpeek's own sheets and the seven patches are flat
// rule lists plus a handful of @media blocks, with no CSS nesting anywhere
// (checked by TestTheDesignGuardSeesAFlatStylesheet below, so the day nesting
// arrives this stops being silently wrong).
//
// An at-rule's own body is descended into and its rules are kept, tagged with
// the condition - not skipped. A conditional rule is not a resting rule and is
// never matched against a template, but a control's colour MOVING into a media
// query would otherwise become the one place a divergence could hide from this
// guard, so they are collected and reported rather than dropped.
func parseFlatCSS(name, text string) []designRule {
	// Line numbers are taken before the comments go, so a failure names a
	// line somebody can open.
	lineAt := func(off int) int { return 1 + strings.Count(text[:off], "\n") }

	// Blank the comments rather than delete them, so every offset still
	// indexes the original text.
	blanked := []byte(text)
	for _, m := range cssCommentRe.FindAllStringIndex(text, -1) {
		for i := m[0]; i < m[1]; i++ {
			if blanked[i] != '\n' {
				blanked[i] = ' '
			}
		}
	}
	src := string(blanked)

	var out []designRule
	var atStack []string
	pos := 0
	for pos < len(src) {
		open := strings.IndexByte(src[pos:], '{')
		if open < 0 {
			break
		}
		open += pos
		// A '}' before the next '{' closes an at-rule block.
		if closeIdx := strings.IndexByte(src[pos:open], '}'); closeIdx >= 0 {
			if len(atStack) > 0 {
				atStack = atStack[:len(atStack)-1]
			}
			pos += closeIdx + 1
			continue
		}
		prelude := strings.TrimSpace(src[pos:open])
		if strings.HasPrefix(prelude, "@") {
			// @media/@supports/@keyframes: descend, remembering the condition.
			atStack = append(atStack, prelude)
			pos = open + 1
			continue
		}
		end := strings.IndexByte(src[open:], '}')
		if end < 0 {
			break
		}
		end += open
		body := src[open+1 : end]
		at := ""
		if len(atStack) > 0 {
			at = strings.Join(atStack, " ")
		}
		for _, sel := range strings.Split(prelude, ",") {
			sel = strings.TrimSpace(sel)
			if sel == "" {
				continue
			}
			r := designRule{
				file: name, line: lineAt(pos + strings.Index(src[pos:open], strings.Fields(sel)[0])),
				raw: sel, sel: normaliseSelector(sel), atRule: at,
				byProp: map[string]string{},
			}
			for _, d := range strings.Split(body, ";") {
				p, v, ok := strings.Cut(d, ":")
				p, v = strings.TrimSpace(p), strings.TrimSpace(v)
				if !ok || p == "" || v == "" {
					continue
				}
				r.decls = append(r.decls, designDecl{p, v})
				r.byProp[p] = v
			}
			out = append(out, r)
		}
		pos = end + 1
	}
	return out
}

// ---------------------------------------------------------------------------
// SELECTOR NORMALISATION - criterion 4 of TOR-253, stated rather than only
// implemented, because a normalisation that quietly equates two different
// selectors is worse than no guard: it would match a future template's rule to
// the wrong served rule and then compare colours between two controls.
//
// Two things are treated as equivalent unconditionally, and nothing else:
//
//  1. WHITESPACE AROUND COMBINATORS. `a>b` and `a > b` are one selector.
//
//  2. QUOTES INSIDE AN ATTRIBUTE SELECTOR. `[type=checkbox]`, `[type="checkbox"]`
//     and `[type='checkbox']` are one selector.
//
// normaliseSelector applies exactly those two, plus collapsing a class
// repeated inside one compound down to a single occurrence - `.compare.compare`
// becomes `.compare`, `.a.b` (a genuinely different claim) is left alone, and
// so is `.a .a` (a descendant, not a repeat within one compound). That much IS
// mechanical and safe: it can never turn two different selectors into one,
// only remove a literal duplicate.
//
// WHAT IS NOT MECHANICAL, AND WHY THIS GUARD DOES NOT GUESS AT IT. The
// doubled-class ANCESTOR docs/templates/readme.md's fold-in step 1 describes
// (`.file-detail.file-detail .file-regen-go`, the preview host's specificity
// trick - see that file for why it exists) is dropped from the served
// selector ENTIRELY in most cases (`.file-regen-go`, `.reach-strip`,
// `.picker-all`, `.runs-title` are all bare in the served stylesheets, no
// ancestor at all) - but not every case: `.compare.compare .lightbox-close`
// keeps its ancestor, singular, as `.compare .lightbox-close`, because
// `.lightbox-close` is ALSO the lightbox's own close button
// (framepanel-hud-a's `.lightbox .lightbox-close`) and needs the scope to
// stay the compare dialog's own rule rather than colliding with that one.
// Nothing in a template's own text says which case a given rule is - it is a
// judgement call made once during fold-in and recorded nowhere but the
// served file itself, so no string transform of the template selector alone
// can predict it correctly in every case.
//
// So this guard does not pick one answer: selectorMatchCandidates (below)
// offers BOTH forms, most-literal first, and the guard takes whichever one
// the served stylesheet actually answers to. A selector that matches NEITHER
// candidate is reported as a template rule the served page does not draw -
// never silently matched to a neighbouring rule, and never silently skipped.
// ---------------------------------------------------------------------------

var attrQuoteRe = regexp.MustCompile(`\[([^\]=]+)=["']([^"'\]]*)["']\]`)

// selectorCompounds splits a selector into its compounds - combinators
// normalised to single spaces, so `a>b` and `a > b` both split into ["a",
// ">b"]... no: the combinator is folded INTO the following compound (`>b`),
// which is what keeps a combinator from ever being mistaken for a compound
// of its own. Classes are NOT yet deduplicated here - selectorMatchCandidates
// needs the raw compounds to tell a genuine doubled-class ancestor apart from
// an ordinary one.
func selectorCompounds(sel string) []string {
	sel = strings.Join(strings.Fields(sel), " ")
	sel = attrQuoteRe.ReplaceAllString(sel, `[$1="$2"]`)
	for _, comb := range []string{">", "+", "~"} {
		sel = strings.ReplaceAll(sel, " "+comb+" ", comb)
		sel = strings.ReplaceAll(sel, comb, " "+comb+" ")
	}
	sel = strings.Join(strings.Fields(sel), " ")
	return strings.Split(sel, " ")
}

func normaliseSelector(sel string) string {
	var parts []string
	for _, compound := range selectorCompounds(sel) {
		parts = append(parts, dedupeClasses(compound))
	}
	return strings.Join(parts, " ")
}

// isPureRepeatedClass reports whether a compound is nothing but ONE class
// name written two or more times - `.compare.compare`, `.file-detail.file-
// detail` - which is the unambiguous fingerprint of the preview host's
// specificity trick (see the section comment above) and never something a
// template author would write as an ordinary, meaningful ancestor.
// `.a.b` (two different classes) and `.a` (not doubled at all) are both
// false.
func isPureRepeatedClass(compound string) bool {
	if !strings.HasPrefix(compound, ".") || strings.ContainsAny(compound, "[(:") {
		return false
	}
	toks := strings.Split(compound[1:], ".")
	if len(toks) < 2 {
		return false
	}
	for _, tk := range toks[1:] {
		if tk != toks[0] {
			return false
		}
	}
	return true
}

// selectorMatchCandidates returns the selectors this guard will try against
// the served stylesheet for one template selector, most literal first: the
// fully normalised form (every doubled compound collapsed to one instance,
// kept), then - only for however many LEADING compounds are pure doubled-
// class ancestors - that same selector with those compounds dropped
// entirely, one at a time. Dropping only ever happens from the front, and
// only for a compound isPureRepeatedClass already cleared as an artifact,
// never for an ordinary compound a template author wrote deliberately and
// never for the selector's own last (target) compound.
func selectorMatchCandidates(rawSel string) []string {
	compounds := selectorCompounds(rawSel)
	deduped := make([]string, len(compounds))
	for i, c := range compounds {
		deduped[i] = dedupeClasses(c)
	}
	candidates := []string{strings.Join(deduped, " ")}
	for drop := 1; drop < len(compounds); drop++ {
		if !isPureRepeatedClass(compounds[drop-1]) {
			break
		}
		candidates = append(candidates, strings.Join(deduped[drop:], " "))
	}
	return candidates
}

// matchServed tries every candidate selectorMatchCandidates offers, in
// order, and returns the first one the served stylesheet has rules for. The
// primary (most literal) candidate is always returned alongside, for
// reporting, even on a miss.
func matchServed(served map[string][]designRule, rawSel string) (tried, matched string, rules []designRule, ok bool) {
	candidates := selectorMatchCandidates(rawSel)
	for _, cand := range candidates {
		if rs, exists := served[cand]; exists {
			return candidates[0], cand, rs, true
		}
	}
	return candidates[0], "", nil, false
}

// dedupeClasses collapses a class token repeated inside one compound selector.
// It splits on '.' only outside [...] and (...), so a class name inside an
// attribute value or a :not() argument is never mistaken for a compound break.
func dedupeClasses(compound string) string {
	if !strings.Contains(compound, ".") {
		return compound
	}
	var (
		head  string
		toks  []string
		depth int
		cur   strings.Builder
		begun bool
	)
	flush := func() {
		if begun {
			toks = append(toks, cur.String())
		} else {
			head = cur.String()
		}
		cur.Reset()
	}
	for _, r := range compound {
		switch r {
		case '[', '(':
			depth++
		case ']', ')':
			depth--
		case '.':
			if depth == 0 {
				flush()
				begun = true
				continue
			}
		}
		cur.WriteRune(r)
	}
	flush()

	seen := map[string]bool{}
	var kept []string
	for _, tk := range toks {
		// Only a bare class token collapses; ".a:hover" repeated is not a
		// thing any patch writes and would be a different claim if it were.
		if seen[tk] && !strings.ContainsAny(tk, ":[") {
			continue
		}
		seen[tk] = true
		kept = append(kept, tk)
	}
	if len(kept) == 0 {
		return head
	}
	return head + "." + strings.Join(kept, ".")
}

// ---------------------------------------------------------------------------
// FINDING THE CONTROLS BY WALKING (criterion 6).
//
// A control is not a name on a list in this file. It is any selector an
// accepted template writes a STATE VARIANT of: a second rule whose selector is
// that selector plus one or more state pseudo-classes. `.file-regen-go` is a
// control because filedetail-plate also writes `.file-regen-go:hover`;
// `.picker input[type="checkbox"]` is one because filelist-c also writes
// `:checked`, `:disabled` and `:focus-visible` of it.
//
// That definition is the direct answer to how TOR-249's audit missed TOR-238:
// it compared HOVERS. Here the base rule - the resting colour - is half of
// every control by construction, and it cannot be left out of the comparison
// without leaving the control out entirely.
// ---------------------------------------------------------------------------

// statePseudos are the pseudo-classes that make a rule a STATE of the same
// control rather than a different control. :not() is deliberately absent from
// the list but tolerated inside a state selector (`:hover:not(:disabled)` is
// filelist-c's own form), because it narrows when a state applies rather than
// naming a different element.
var statePseudos = []string{
	":hover", ":focus-visible", ":focus-within", ":focus",
	":active", ":checked", ":disabled", ":enabled", ":indeterminate",
}

var notArgRe = regexp.MustCompile(`:not\([^()]*\)`)

// stripStates removes every state pseudo-class from a selector and reports how
// many it removed. A :not(...) is dropped with them: it qualifies a state, and
// `.picker-all:hover:not(:disabled)` has to reduce to `.picker-all` for the
// hover to be recognised as that control's hover at all.
func stripStates(sel string) (base string, n int) {
	out := notArgRe.ReplaceAllStringFunc(sel, func(s string) string { n++; return "" })
	for {
		changed := false
		for _, p := range statePseudos {
			// A longer pseudo must not be eaten by a shorter prefix of it:
			// the list is ordered so :focus-visible is tried before :focus,
			// and the boundary check below refuses a partial match anyway.
			for i := strings.Index(out, p); i >= 0; i = strings.Index(out, p) {
				after := out[i+len(p):]
				// isIdentByte (stylesheet_test.go) already treats '-' as an
				// ident byte, which is exactly the boundary this needs: a
				// bare '-' right after the match is what makes ":focus" a
				// false match inside ":focus-visible".
				if after != "" && isIdentByte(after[0]) {
					break // :focus inside :focus-visible, say
				}
				out = out[:i] + after
				n++
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return strings.Join(strings.Fields(out), " "), n
}

// ---------------------------------------------------------------------------
// WHAT IS COMPARED, AND WHAT IS DELIBERATELY NOT.
//
// COLOUR ONLY, which is TOR-253's stated minimum and is also the most this
// guard can demand without becoming the thing that gets switched off. A
// template carries a whole layout - paddings, tracks, clip-paths, type scales -
// and the served page legitimately reorganises it: filedetail-plate draws the
// metadata plate inside a preview with its own box, torpeek draws it inside a
// real <file-detail> that already has one. Demanding every declaration match
// would put the guard in permanent conflict with work the design never
// intended to freeze, and a guard in permanent conflict is deleted.
//
// So: for each property below, the COLOUR TERMS of the declaration are
// compared, in order, and every non-colour term is ignored. `border: 1px solid
// var(--accent)` and `border: 2px solid var(--accent)` are the same claim to
// this guard (the width is geometry); `border: 1px solid var(--accent)` and
// `border: 1px solid var(--edge)` are not. A declaration with no colour term at
// all - `border: 0`, `background: none` - contributes nothing on the template
// side and is skipped, but is still a MISMATCH if the served side has a colour
// where the template has none, and vice versa.
//
// `none` ITSELF IS NOT A COLOUR TERM, for exactly that reason - it is the
// other spelling of "this paints nothing", the same claim `0` makes for a
// border's width. filedetail-plate writes `.meta-toggle { border: 0 }` and
// the served rule (folded in beside four other properties on the same
// selector) writes `border: none`; extracting `none` as if it were a colour
// keyword would compare a ZERO-length template list against a ONE-length
// served list and report a divergence that is not there - two ways of
// saying "no border" are not a colour that moved. `transparent` and
// `currentColor` stay: both name a REAL colour (transparent black, or
// whatever `color` currently resolves to), so `background: transparent`
// against `background: var(--accent)` is exactly the kind of divergence
// this guard exists to catch.
//
// background-image is excluded on purpose and it is the one exclusion that
// costs something. filelist-c's ticked checkbox writes the tick as an inline
// SVG data URI with `stroke='%2306090A'` in it; the served sheet hoists the
// same image into tokens.css's --tick-mark. Comparing those would compare
// tokenisation, not colour, and the ink inside it is already pinned where it
// belongs - tokens.css's own comment on why that literal is written out there.
// ---------------------------------------------------------------------------

// colourProps is the property allowlist. Shorthands are included because the
// patches write them (`border: 1px solid var(--accent)`), and the colour-term
// extraction is what makes a shorthand comparable to a longhand.
var colourProps = map[string]bool{
	"color": true, "background": true, "background-color": true,
	"border": true, "border-color": true,
	"border-top": true, "border-right": true, "border-bottom": true, "border-left": true,
	"border-top-color": true, "border-right-color": true,
	"border-bottom-color": true, "border-left-color": true,
	"outline": true, "outline-color": true,
	"text-decoration-color": true, "caret-color": true,
	"fill": true, "stroke": true,
	"box-shadow": true, "text-shadow": true,
}

var colourTermRe = regexp.MustCompile(
	`var\(--[a-z0-9-]+\)|#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|color-mix)\([^()]*(?:\([^()]*\)[^()]*)*\)|\b(?:transparent|currentColor|inherit|unset|initial)\b`)

// colourTerms extracts a declaration's colour-bearing terms in source order.
func colourTerms(value string) []string {
	return colourTermRe.FindAllString(value, -1)
}

func sameTerms(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Reading which templates are ACCEPTED (criterion 3).
// ---------------------------------------------------------------------------

var (
	applyRowRe   = regexp.MustCompile("(?m)^\\|\\s*\\d+\\s*\\|[^|]*\\|\\s*`([a-z0-9-]+)/`\\s*\\|")
	keptRecRe    = regexp.MustCompile("`([a-z0-9-]+)/`")
	templatesDir = filepath.Join("..", "..", "docs", "templates")
)

// acceptedTemplates reads docs/templates/readme.md and returns the folders its
// "Apply in this order" table names, in that order.
//
// THE TABLE IS THE AUTHORITY AND NOTHING ELSE IS. Two cheaper heuristics were
// tried and both are wrong on today's tree:
//
//   - "a folder with a readme.md is accepted" - accordion-scale is accepted and
//     has none, so that rule silently drops a seventh of the design.
//   - "a folder with a .css is accepted" - cyberpunk-skin has one and is the
//     superseded first probe, explicitly filed under "Explorations kept as the
//     record".
//
// The rejected directions are read too, from that same section, and a folder
// appearing in both lists fails: it means the handoff contradicts itself about
// what was accepted, and this guard must not pick a side quietly.
func acceptedTemplates(t *testing.T) (accepted, rejected []string) {
	t.Helper()
	path := filepath.Join(templatesDir, "readme.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s, which records which design directions were accepted: %v", path, err)
	}
	text := string(b)

	for _, m := range applyRowRe.FindAllStringSubmatch(text, -1) {
		accepted = append(accepted, m[1])
	}
	if len(accepted) == 0 {
		t.Fatalf("%s has no rows this can read in its \"Apply in this order\" table; the guard "+
			"has no idea which directions are accepted and must not fall back to \"every "+
			"directory under docs/templates\" - a rejected alternative would then be able to "+
			"fail the build (TOR-253 criterion 3)", path)
	}

	i := strings.Index(text, "Explorations kept as the record")
	if i < 0 {
		t.Fatalf("%s no longer has its \"Explorations kept as the record\" section, which is "+
			"the only place the losing directions are named; without it this guard cannot "+
			"check that an accepted folder is not also a rejected one", path)
	}
	for _, m := range keptRecRe.FindAllStringSubmatch(text[i:], -1) {
		rejected = append(rejected, m[1])
	}
	if len(rejected) == 0 {
		t.Fatalf("%s's \"Explorations kept as the record\" section names no folders", path)
	}

	acc := map[string]bool{}
	for _, a := range accepted {
		acc[a] = true
	}
	for _, r := range rejected {
		if acc[r] {
			t.Errorf("%s names %s/ both in \"Apply in this order\" and under \"Explorations kept "+
				"as the record\"; one of the two is wrong and this guard will not pick", path, r)
		}
	}
	return accepted, rejected
}

// templateRules parses one accepted template's stylesheet. The :root block is
// dropped: a patch restates the tokens it needs so it can be judged standalone
// (docs/templates/readme.md, "Keep one copy of each token"), and tokens.css is
// where the served values are checked - by theme_test.go, which owns that.
func templateRules(t *testing.T, folder string) []designRule {
	t.Helper()
	dir := filepath.Join(templatesDir, folder)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading the accepted template %s: %v", dir, err)
	}
	var rules []designRule
	found := false
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".css") {
			continue
		}
		found = true
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("reading %s: %v", filepath.Join(dir, e.Name()), err)
		}
		for _, r := range parseFlatCSS(folder+"/"+e.Name(), string(b)) {
			if r.sel == ":root" || strings.HasPrefix(r.sel, "@") {
				continue
			}
			rules = append(rules, r)
		}
	}
	if !found {
		t.Errorf("%s is named as an accepted direction by docs/templates/readme.md but holds no "+
			".css, so nothing in it can be checked against the page", dir)
	}
	return rules
}

// servedRules parses every served stylesheet, in the order the page links them
// (stylesheetFiles, theme_test.go), and returns them indexed by normalised
// selector. LATER rules are appended, not replaced: the served sheets state a
// control in one rule and correct it in another further down (filelist.css
// writes `.file-regen-go, .file-compare` once for the shared geometry and then
// `.file-regen-go` again for its ground), and a guard that kept only the first
// or only the last would read half of what the browser paints.
func servedRules(t *testing.T) map[string][]designRule {
	t.Helper()
	out := map[string][]designRule{}
	for _, name := range stylesheetFiles {
		b, err := embedded.ReadFile("assets/" + name)
		if err != nil {
			t.Fatalf("reading the embedded %s: %v", name, err)
		}
		for _, r := range parseFlatCSS(name, string(b)) {
			out[r.sel] = append(out[r.sel], r)
		}
	}
	return out
}

// servedValue answers what the page finally declares for one property of one
// selector: the last rule for that selector that sets it wins, which is the
// cascade among equal-specificity rules in one sheet order. "" and false means
// no rule for that selector sets it.
//
// Conditional rules (inside @media) are skipped here and reported separately -
// see TestNoControlHidesItsColourInAMediaQuery.
func servedValue(rules []designRule, prop string) (string, designRule, bool) {
	var got string
	var from designRule
	ok := false
	for _, r := range rules {
		if r.atRule != "" {
			continue
		}
		if v, has := r.byProp[prop]; has {
			got, from, ok = v, r, true
		}
	}
	return got, from, ok
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// RESOLVING A var() REFERENCE AGAINST THE SERVED TOKENS - not part of
// criterion 4's selector normalisation, but the same kind of problem in
// colour space, found while writing this guard rather than anticipated by
// the task: tokens.css records, at --plate-ground's own declaration, that
// three colours load-bearing for TOR-227 "are not named in the type A
// patch's own :root - that file judges itself standalone and spends these as
// bare literals instead", and that the repo's own TestEveryColourComesFromAToken
// then FORCES them into a token once folded in. A template writing
// `background:#08110F` and the served page writing `background:
// var(--plate-ground)` are the same colour reached two different ways, not a
// divergence - and literal comparison (sameTerms on the raw colourTerms)
// would report every one of these as one, which is worse than not checking:
// a real reviewer would learn to ignore this guard's noise and then miss the
// divergence hiding under the next one.
//
// So a var() term on EITHER side resolves against tokens.css - the served
// values, since that file is the one place a token's value is checked
// (theme_test.go owns that job; this guard only asks whether the two sides
// are reaching for the same colour, never whether the token's own value is
// right) - but ONLY when what it resolves to is itself one plain colour
// term. --edge-gradient, --frame-glow and --scanlines resolve to a multi-stop
// gradient or a filter, and collapsing one of those to "the same" as
// whatever a template wrote would compare functions as if they were flat
// colours, which is worse than leaving them unresolved: an unresolved
// var(--edge-gradient) on both sides still compares equal literally, since
// both the template and the served sheet reach it by the same name.
var tokenDeclRe = regexp.MustCompile(`(?m)^\s*(--[a-z0-9-]+):\s*([^;]+);`)

// tokenValues reads tokens.css's own :root block - the served token values -
// and indexes it by custom-property name.
func tokenValues(t *testing.T) map[string]string {
	t.Helper()
	b, err := embedded.ReadFile("assets/tokens.css")
	if err != nil {
		t.Fatalf("reading the embedded tokens.css: %v", err)
	}
	text := cssCommentRe.ReplaceAllString(string(b), "")
	i := strings.Index(text, ":root")
	if i < 0 {
		t.Fatalf("tokens.css has no :root block - every token this guard could resolve a " +
			"var() reference against is declared there")
	}
	end := strings.Index(text[i:], "\n}\n")
	if end < 0 {
		t.Fatalf("tokens.css's :root block is never closed")
	}
	out := map[string]string{}
	for _, m := range tokenDeclRe.FindAllStringSubmatch(text[i:i+end], -1) {
		out[m[1]] = strings.TrimSpace(m[2])
	}
	if len(out) == 0 {
		t.Fatal("tokens.css's :root block declares no custom properties this can read")
	}
	return out
}

var varRefRe = regexp.MustCompile(`^var\((--[a-z0-9-]+)\)$`)

// resolveColourTerm replaces a var(--x) term with tokens.css's own value for
// --x, when and only when that value is itself exactly one colour term - see
// the section comment above for why a gradient or a filter is left alone.
// Anything that is not a bare var(--x) reference - a literal, a function, an
// unresolvable name - passes through unchanged.
func resolveColourTerm(tokens map[string]string, term string) string {
	m := varRefRe.FindStringSubmatch(term)
	if m == nil {
		return term
	}
	val, ok := tokens[m[1]]
	if !ok {
		return term
	}
	if colourTermRe.FindString(val) == val {
		return val
	}
	return term
}

func resolveTerms(tokens map[string]string, terms []string) []string {
	out := make([]string, len(terms))
	for i, term := range terms {
		out[i] = resolveColourTerm(tokens, term)
	}
	return out
}

// ---------------------------------------------------------------------------
// FINDING THE CONTROLS, FOR REAL (criterion 6, continued from the section
// above that defines what a control IS). designControl gathers, for one
// control base, every accepted template rule that touches it - the resting
// rule(s), if any template writes one, and every state variant, keyed by
// that state's own normalised selector so ".file-regen-go:hover" and
// ".file-regen-go:focus-visible" are kept apart.
//
// A base can be split across more than one rule (`.file-regen-go,
// .file-compare { <geometry> }` plus `.file-regen-go { <colour> }` is
// filedetail-plate's own shape for exactly this), so restRules and each
// state's slice are ORDERED, not deduplicated - servedValue's last-wins
// cascade is reused below to collapse them the same way it collapses the
// served side, rather than trusting whichever rule happened to declare a
// property first.
type designControl struct {
	base      string
	folders   []string
	restRules []designRule
	states    map[string][]designRule
}

// discoverControls walks every accepted template's rules and returns every
// control found - see the STATE PSEUDOS section above for the rule that
// decides what counts as one. Nothing here is a hand-written list: a folder
// that starts drawing a state of a selector no other template touches
// creates a new entry the next time this runs, which is the whole point of
// criterion 6.
func discoverControls(t *testing.T, folders []string) map[string]*designControl {
	t.Helper()
	controls := map[string]*designControl{}
	for _, folder := range folders {
		rules := templateRules(t, folder)

		hasState := map[string]bool{}
		for _, r := range rules {
			if base, n := stripStates(r.sel); n > 0 {
				hasState[base] = true
			}
		}

		for _, r := range rules {
			base, n := stripStates(r.sel)
			if !hasState[base] {
				continue // no rule for this selector ever adds a state: not a control
			}
			c, ok := controls[base]
			if !ok {
				c = &designControl{base: base, states: map[string][]designRule{}}
				controls[base] = c
			}
			if !contains(c.folders, folder) {
				c.folders = append(c.folders, folder)
			}
			if n == 0 {
				c.restRules = append(c.restRules, r)
			} else {
				c.states[r.sel] = append(c.states[r.sel], r)
			}
		}
	}
	return controls
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// unionColourProps is every colour-bearing property some rule in the list
// declares - the set this guard has anything to check for that selector.
func unionColourProps(rules []designRule) []string {
	seen := map[string]bool{}
	for _, r := range rules {
		for p := range r.byProp {
			if colourProps[p] {
				seen[p] = true
			}
		}
	}
	return sortedKeys(seen)
}

// ---------------------------------------------------------------------------
// DECLARED EXCEPTIONS (criterion 5). A divergence declared here PASSES, but
// only for as long as it stays true: TestNoDeclaredDivergenceHasGoneStale
// below re-derives every mismatch this test finds and fails on any entry
// that was not needed to explain one - a rule that came back into line, or a
// selector/property that no longer exists. Nothing here is exempted forever;
// it is exempted for a stated reason, checked every run.
//
// selector is the exact normalised selector the exception covers (a
// control's base, or one of its states - normaliseSelector's output, so
// write it the way normaliseSelector would produce it: single classes, no
// doubling). prop is the one declaration it covers - an exception never
// covers a whole rule, so a control that gains a second, undeclared colour
// divergence still fails on that property.
//
// THREE OF TOR-238's SIX DEMOTIONS ARE DELIBERATELY ABSENT BELOW, and that is
// not an oversight: the runs plate (`.runs-title`), the reach strip's ground
// (`.reach-strip`) and the row's progress bar are none of them a CONTROL by
// this file's own definition (the STATE PSEUDOS section above) - no accepted
// template ever gives any of the three a `:hover`/`:focus`/`:checked` rule,
// so discoverControls never surfaces them and nothing below would ever mark
// such an entry USED; declaring one anyway would leave it permanently stale,
// which is exactly what TestNoDeclaredDivergenceHasGoneStale exists to
// refuse. Checked anyway, by hand, while writing this guard, because the
// task these fixed (TOR-253) named them explicitly: `.runs-title`'s served
// background/colour and `.reach-strip`'s served background both still
// disagree with their templates, on purpose, and both disagreements are
// already recorded and guarded elsewhere - `.runs-title` at docs/front-end.md
// ("What was demoted, and what it wears instead") and `.reach-strip` at
// filedetailplate_test.go's own TestTheSwarmChipStaysItsOwnBoxAgainstA
// SegmentedStrip, which pins its exact served value. Neither is a regression
// this ticket found; both are simply outside what a CONTROL guard checks.
type declaredDivergence struct {
	selector string
	prop     string
	reason   string
}

var declaredDivergences = []declaredDivergence{
	// rundetail-b2's OWN readme records this one: "Both this patch and the
	// accepted FileList [sic] one touch .picker-file... Mechanically they
	// merge". rundetail-b2.css restates filelist-c's already-accepted
	// checkbox and open-row-link rules verbatim - same selector shape (only
	// the preview-host ancestor differs: `.picker-file.picker-file` here
	// against filelist-c's `.picker.picker`), same values - so the patch can
	// be judged standalone without a reader having to cross-reference
	// filelist-c. Folded in, only ONE rule survives, scoped from filelist-c's
	// `.picker` (filelist.css lines 280-357, already checked by this guard's
	// own `.picker input[type="checkbox"]` control above) - rundetail-b2's
	// own `.picker-file`-scoped spelling was never meant to become a served
	// rule of its own, so no candidate selectorMatchCandidates can offer for
	// it will ever exist on the page. Verified line by line against
	// filelist-c/filelist-c.css: background var(--s2), border 1px solid
	// var(--edge) at rest; background-color/border-color var(--accent) on
	// :checked; outline 2px solid var(--accent) on :focus-visible;
	// text-decoration-color var(--accent) on the open row's hovered link -
	// every value here is the one filelist-c's own control already passes.
	{`.picker-file input[type="checkbox"]`, "background", "rundetail-b2 restates filelist-c's " +
		"own checkbox rule (own readme: \"this patch and the accepted FileList one touch " +
		".picker-file\") for standalone review; the served page keeps one merged rule, " +
		"scoped from filelist-c's .picker, and that rule already matches"},
	{`.picker-file input[type="checkbox"]`, "border", "same restatement as the background " +
		"entry above - filelist-c's own rule is what actually ships"},
	{`.picker-file input[type="checkbox"]:checked`, "background-color", "same restatement, " +
		"for the checked state - filelist-c's :checked rule is what actually ships and " +
		"already matches"},
	{`.picker-file input[type="checkbox"]:checked`, "border-color", "same restatement, for " +
		"the checked state - filelist-c's :checked rule is what actually ships and already " +
		"matches"},
	{`.picker-file input[type="checkbox"]:focus-visible`, "outline", "same restatement, for " +
		"the focus ring - filelist-c's :focus-visible rule is what actually ships and " +
		"already matches"},
	{`.picker-item[data-detail="true"] > .picker-file.picker-file:hover .picker-name`,
		"text-decoration-color", "same restatement, for the open row's hovered link - " +
			"filelist-c writes the identical selector and value, and that rule is what " +
			"actually ships"},
	// TOR-258: rundetail-b2.css:154 writes `.run-detail.run-detail
	// .run-detail-cancel:hover` (background/border-color/color: --bad-dim/
	// --bad/--bad), which folds to `.run-detail .run-detail-cancel:hover`
	// once the preview-host's doubled ancestor is dropped - but that alone
	// only weighs (0,2,0), and intake.css's shared `button:hover:not
	// (:disabled)` (0,2,1) beats it regardless of source order, so the
	// served rule measured --accent instead of --bad (confirmed live via
	// CSS.forcePseudoState + CSS.getMatchedStylesForNode before writing the
	// fix, not assumed from the stylesheet text). detail.css's own rule adds
	// `:not(:disabled)` to reach (0,3,0) - the same fix filelist.css's
	// .picker-clear:hover and .picker-all[data-armed]:hover already carry
	// against the same intake.css rule, both written into THEIR OWN template
	// selector (filelist-c.css) rather than added at fold time. This guard's
	// selectorMatchCandidates does not try a `:not(:disabled)`-appended
	// candidate, so it reports no served selector at all even though the
	// values match exactly - verified with the same live census this ticket
	// used for the whole component (out/rundetail-A.summary.json, TOR-256's
	// rig pointed at this worktree's build): background/border-color/color
	// all read --bad(-dim) under forced :hover, matching the template.
	{`.run-detail .run-detail-cancel:hover`, "background", "matches at rest and under " +
		"forced :hover (verified live); the served rule needs :not(:disabled) appended to " +
		"beat intake.css's button:hover:not(:disabled) on specificity, which this guard's " +
		"selector matching does not try as a candidate"},
	{`.run-detail .run-detail-cancel:hover`, "border-color", "same specificity fix as the " +
		"background entry above - values already match, the served selector just needs " +
		":not(:disabled)"},
	{`.run-detail .run-detail-cancel:hover`, "color", "same specificity fix as the " +
		"background entry above - values already match, the served selector just needs " +
		":not(:disabled)"},
}

// findDeclaredDivergence returns the index of the declared exception that
// covers (selector, prop), if any.
func findDeclaredDivergence(selector, prop string) (int, bool) {
	for i, d := range declaredDivergences {
		if d.selector == selector && d.prop == prop {
			return i, true
		}
	}
	return -1, false
}

// ---------------------------------------------------------------------------
// THE GUARD ITSELF.
// ---------------------------------------------------------------------------

// designDivergences walks every control discoverControls finds, compares its
// resting and state colours against the served stylesheets, and reports one
// divergence per (selector, property) that differs and carries no declared
// exception. It is a function rather than being written inline in the Test
// below so TestNoDeclaredDivergenceHasGoneStale can call it a second time and
// read which declared exceptions it actually needed.
type divergence struct {
	control, selector, prop    string
	templateValue, servedValue string
	templateRule               designRule
	servedOK                   bool
	servedSel                  string // the selector actually matched, see matchServed
	servedRule                 designRule
	noMatch                    bool // no served rule for ANY candidate selector at all
}

func designDivergences(t *testing.T) (undeclared []divergence, usedExceptions map[int]bool) {
	t.Helper()
	accepted, _ := acceptedTemplates(t)
	controls := discoverControls(t, accepted)
	served := servedRules(t)
	tokens := tokenValues(t)
	usedExceptions = map[int]bool{}

	// check compares one template rule GROUP (a control's resting rules, or
	// one of its state's) against whichever served rule matchServed finds for
	// it - see the SELECTOR NORMALISATION section above for why that can be
	// a different literal selector than the template's own. `selector` is the
	// KEY this guard reports and declared exceptions are written against: the
	// template's own normalised text, not whatever the served side happens to
	// spell it as, so an exception reads the same regardless of which form
	// fold-in chose.
	check := func(control, selector string, rules []designRule) {
		if len(rules) == 0 {
			return // no template rule for this selector: nothing to check
		}
		_, servedSel, servedList, matched := matchServed(served, rules[0].raw)

		for _, prop := range unionColourProps(rules) {
			tplVal, tplRule, tplOK := servedValue(rules, prop)
			if !tplOK {
				continue // an @media-only declaration: not a resting claim, see below
			}
			var srvVal string
			var srvRule designRule
			srvOK := false
			if matched {
				srvVal, srvRule, srvOK = servedValue(servedList, prop)
			}

			tplTerms := resolveTerms(tokens, colourTerms(tplVal))
			var srvTerms []string
			if srvOK {
				srvTerms = resolveTerms(tokens, colourTerms(srvVal))
			}
			if sameTerms(tplTerms, srvTerms) {
				continue
			}
			if len(tplTerms) == 0 && len(srvTerms) == 0 {
				continue // neither side makes a colour claim on this property
			}
			if idx, declared := findDeclaredDivergence(selector, prop); declared {
				usedExceptions[idx] = true
				continue
			}
			undeclared = append(undeclared, divergence{
				control: control, selector: selector, prop: prop,
				templateValue: tplVal, servedValue: srvVal,
				templateRule: tplRule, servedOK: srvOK, servedSel: servedSel,
				servedRule: srvRule, noMatch: !matched,
			})
		}
	}

	for _, base := range sortedKeys(controls) {
		c := controls[base]
		check(base, base, c.restRules)
		for _, stateSel := range sortedKeys(c.states) {
			check(base, stateSel, c.states[stateSel])
		}
	}

	sort.Slice(undeclared, func(i, j int) bool {
		if undeclared[i].selector != undeclared[j].selector {
			return undeclared[i].selector < undeclared[j].selector
		}
		return undeclared[i].prop < undeclared[j].prop
	})
	return undeclared, usedExceptions
}

// TestNoServedControlColourDriftsOffItsAcceptedTemplateWithoutADeclaredException
// is TOR-253's guard, and the direct answer to how TOR-249 missed Regenerate:
// that audit compared hovers by hand, once. This one compares every colour-
// bearing declaration an accepted template gives a control, AT REST and on
// every state the template itself dresses, found by walking the templates
// rather than by a list of names - so a fourth demotion has to be either
// undone or declared here, and cannot ship by simply not being on anyone's
// list.
func TestNoServedControlColourDriftsOffItsAcceptedTemplateWithoutADeclaredException(t *testing.T) {
	undeclared, _ := designDivergences(t)
	for _, d := range undeclared {
		served := "no served rule sets it"
		switch {
		case d.noMatch:
			served = "no served selector at all - neither the literal form nor the " +
				"doubled-ancestor-dropped fallback (selectorMatchCandidates) matches any " +
				"served rule; this control is not drawn on the page under any selector this " +
				"guard can derive from the template"
		case d.servedOK:
			via := ""
			if d.servedSel != d.selector {
				via = fmt.Sprintf(" (served as %q)", d.servedSel)
			}
			served = fmt.Sprintf("%q%s (%s:%d)", d.servedValue, via, d.servedRule.file, d.servedRule.line)
		}
		t.Errorf("%s (%s): the accepted template wants %s: %q (%s:%d); the served "+
			"stylesheet has %s. If this is a real, argued-for departure from the design, "+
			"add a declaredDivergence{%q, %q, \"...\"} recording why; otherwise the served "+
			"rule has drifted off the design and needs fixing", d.control, d.selector, d.prop,
			d.templateValue, d.templateRule.file, d.templateRule.line, served, d.selector, d.prop)
	}
}

// TestNoDeclaredDivergenceHasGoneStale is criterion 5's other half: a
// declaration is not a one-time excuse, it is checked every run. An entry
// that designDivergences never needed - because the served rule was fixed to
// agree with the template again, or because the selector or property it
// names no longer exists at all - passes TestNoServedControlColourDriftsOff...
// for the wrong reason and has to fail here instead, or the exceptions list
// only ever grows.
func TestNoDeclaredDivergenceHasGoneStale(t *testing.T) {
	_, used := designDivergences(t)
	for i, d := range declaredDivergences {
		if !used[i] {
			t.Errorf("declaredDivergence{%q, %q, ...} is stale: no undeclared divergence in "+
				"this run needed it, which means either the served rule now agrees with the "+
				"template again, or %q/%q no longer names a real control and property. "+
				"Remove the entry or find out which happened - a stale exception is exactly "+
				"the kind of rot criterion 5 exists to catch", d.selector, d.prop, d.selector, d.prop)
		}
	}
}

// ---------------------------------------------------------------------------
// TWO FLOORS, so a broken walk or a broken scanner cannot pass as nothing to
// check - the failure mode TOR-227 and TOR-245 both paid for by hand before
// their own guards adopted this shape (filedetailplate_test.go's
// TestAClippedControlKeepsItsFocusRingInsideTheClip is the precedent).
// ---------------------------------------------------------------------------

// TestTheDesignGuardSeesAFlatStylesheet is parseFlatCSS's own claim, checked:
// the served stylesheets and the seven accepted templates are flat rule
// lists plus at most one level of @media/@supports, with no rule nested
// inside a rule. parseFlatCSS finds a rule's body by scanning to the NEXT
// "}", so a real nested rule would truncate the outer rule's body at the
// inner rule's own close brace instead of being reported - silently wrong
// rather than loudly - which is exactly why this exists rather than trusting
// the comment at parseFlatCSS's own definition.
func TestTheDesignGuardSeesAFlatStylesheet(t *testing.T) {
	check := func(name, text string) {
		depth := 0
		blanked := cssCommentRe.ReplaceAllString(text, "")
		for _, r := range blanked {
			switch r {
			case '{':
				depth++
				if depth > 2 {
					t.Errorf("%s nests a rule inside a rule (brace depth %d reached). "+
						"parseFlatCSS only descends one level, for @media/@supports - real "+
						"CSS nesting would be silently folded into the outer rule's body "+
						"instead of read as its own rule", name, depth)
				}
			case '}':
				if depth > 0 {
					depth--
				}
			}
		}
	}
	for _, name := range stylesheetFiles {
		b, err := embedded.ReadFile("assets/" + name)
		if err != nil {
			t.Fatalf("reading the embedded %s: %v", name, err)
		}
		check(name, string(b))
	}
	accepted, _ := acceptedTemplates(t)
	for _, folder := range accepted {
		dir := filepath.Join(templatesDir, folder)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("reading the accepted template %s: %v", dir, err)
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".css") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatalf("reading %s: %v", filepath.Join(dir, e.Name()), err)
			}
			check(folder+"/"+e.Name(), string(b))
		}
	}
}

// TestNoControlHidesItsColourInAMediaQuery is servedValue's own gap, checked:
// a conditional rule (inside @media) is skipped by every resting comparison
// above by design, on purpose - the guard has to know what "resting" means,
// and there is no browser here to ask which query is active. That would be
// the perfect place for a fifth demotion to hide: move a control's colour
// into `@media (min-width: 1px)` and every check above sees a selector with
// no resting rule for that property at all, rather than a wrong one. This
// closes it directly: no conditional served rule may set a colour-bearing
// property on a selector this guard has identified as a control.
func TestNoControlHidesItsColourInAMediaQuery(t *testing.T) {
	accepted, _ := acceptedTemplates(t)
	controls := discoverControls(t, accepted)
	served := servedRules(t)

	// The SERVED selector, not the template's own - matchServed's doubled-
	// ancestor fallback (see SELECTOR NORMALISATION above) means the two can
	// differ, and a conditional rule's own r.sel below is always served text.
	controlSelectors := map[string]bool{}
	add := func(rules []designRule) {
		if len(rules) == 0 {
			return
		}
		if _, sel, _, ok := matchServed(served, rules[0].raw); ok {
			controlSelectors[sel] = true
		}
	}
	for _, c := range controls {
		add(c.restRules)
		for _, rules := range c.states {
			add(rules)
		}
	}

	for _, name := range stylesheetFiles {
		b, err := embedded.ReadFile("assets/" + name)
		if err != nil {
			t.Fatalf("reading the embedded %s: %v", name, err)
		}
		for _, r := range parseFlatCSS(name, string(b)) {
			if r.atRule == "" || !controlSelectors[r.sel] {
				continue
			}
			for _, d := range r.decls {
				if colourProps[d.prop] && len(colourTerms(d.value)) > 0 {
					t.Errorf("%s:%d sets %s: %q on %q inside %q - a colour-bearing "+
						"declaration on a control, hidden inside a conditional rule where "+
						"none of the resting comparisons above ever look", r.file, r.line,
						d.prop, d.value, r.raw, r.atRule)
				}
			}
		}
	}
}
