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
// Reading the accepted design directions and the served stylesheets, and
// failing when the page has drifted off the design without the owner's word
// (TOR-253, widened by TOR-265). The cascade that decides which declaration
// wins for an element is designcascade_test.go; placement is
// designplacement_test.go.
// ---------------------------------------------------------------------------

// designRule is one flat rule: the selectors it was written with, the selector
// this file compares by (normalised, see normaliseSelector), and its
// declarations in source order.
type designRule struct {
	folder string // the accepted template folder this rule belongs to; "" on the served side
	// inherited marks a rule read from docs/templates/inherited rather than
	// from the template's own patch: below every template in precedence.
	inherited bool
	file      string
	line      int
	raw       string // the selector exactly as written, for failure messages
	sel       string // normalised
	atRule    string // the @media/@supports condition this rule sits inside, "" at top level
	decls     []designDecl
	byProp    map[string]string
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
// SELECTOR KEYS. TOR-253 matched a template rule to a served rule by
// normalising selector TEXT, and had to guess at the preview host's doubled
// ancestor (`.file-detail.file-detail .file-regen-go`, readme fold step 1)
// with candidate forms. TOR-265 does not match text at all: both sides'
// selectors are evaluated against the templates' own markup
// (designcascade_test.go), where `.x.x` matches exactly what `.x` matches and
// the card's host classes are really there. What remains of normalisation is
// only a KEY a person can read and an exception can be written against:
// whitespace around combinators collapsed, attribute quotes made double, and
// a class repeated inside one compound written once. It never decides what
// matches what.
// ---------------------------------------------------------------------------

var attrQuoteRe = regexp.MustCompile(`\[([^\]=]+)=["']([^"'\]]*)["']\]`)

// selectorCompounds splits a selector into its compounds, each combinator its
// own token, so `a>b` and `a > b` split alike.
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

	// A class followed by its compound's pseudo-classes or attributes
	// (`.picker.picker[data-parked="true"]`) repeats the class all the same:
	// the tail stays on the one occurrence kept.
	seen := map[string]int{}
	var kept []string
	for _, tk := range toks {
		name, tail := tk, ""
		if i := strings.IndexAny(tk, ":["); i >= 0 {
			name, tail = tk[:i], tk[i:]
		}
		if at, ok := seen[name]; ok {
			kept[at] += tail
			continue
		}
		seen[name] = len(kept)
		kept = append(kept, tk)
	}
	if len(kept) == 0 {
		return head
	}
	return head + "." + strings.Join(kept, ".")
}

// ---------------------------------------------------------------------------
// WHAT THE DESIGN IS, FOR THIS GUARD (TOR-265).
//
// TOR-253 compared only CONTROLS - selectors an accepted template also writes
// a :hover/:focus/:checked of - and only the declarations a template WRITES.
// Filing TOR-256 showed three ways a real divergence passed that: a stateless
// element (.runs-title, the reach blocks, the run row's progress segments)
// was never walked; a template that inherited a value from the stylesheet of
// its day wrote no declaration to compare (runtable-a1: "every state's
// colours are left exactly as table.css sets them"); and placement was never
// read at all (designplacement_test.go answers that one).
//
// So the design is now EVERY ELEMENT an accepted template draws, in every
// state a design rule dresses, decided by a cascade over two tiers of rules:
//
//  1. docs/templates/inherited/<folder>.css, the lower tier. What the
//     template's render took from torpeek's stylesheets at ace183e, the
//     commit the templates were drawn on - generated from that render, never
//     written by hand (docs/acceptance/designguard/DESIGNGUARD.md says how,
//     and why a render: only the render knows which of several matching
//     rules actually won).
//  2. The accepted templates' own patches, the upper tier, in the order
//     docs/templates/readme.md applies them. A template declaration that
//     reaches an element beats every inherited one for that property.
//
// A design rule no drawn element exercises (a replaying row, a full-zoom
// lightbox) is compared on the smallest markup its own selector describes.
//
// What adjusts the design is data below, each entry quoting its source and
// failing when stale: a template precedence (one template owning a rule
// another also drew), a template reuse (one template's rule drawn on another
// template's element), a rename the readme orders, and a template intent (a
// declaration the browser does not paint, and the template's own words for
// what it meant). An OWNER EXCEPTION changes nothing about the design: it
// records that the owner approved serving something else, in his words.
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// WHAT IS COMPARED, AND WHAT IS DELIBERATELY NOT.
//
// COLOUR, TYPE AND SHAPE; NOT GEOMETRY. A template carries a whole layout -
// paddings, tracks, sizes - and the served page legitimately reorganises it:
// filedetail-plate draws the metadata plate inside a preview with its own
// box, torpeek draws it inside a real <file-detail> that already has one.
// Demanding every length match would put the guard in permanent conflict
// with work the design never intended to freeze, and a guard in permanent
// conflict is deleted. Geometry is left to the rendered comparison, an
// acceptance step (docs/acceptance/designguard/DESIGNGUARD.md), not make check.
//
// A PROPERTY IS COMPARED AS A FAMILY: the one computed thing several declared
// properties can decide. `border`, `border-color`, `border-bottom` and
// `border-bottom-color` all decide border-bottom-color; `font` and
// `font-size` both decide font-size. declaredFamilies maps a declared
// property to the families it sets, and the cascade (designcascade_test.go)
// finds which declaration decides each family for an element.
//
// COLOUR families are compared by their colour TERMS, in order, with every
// non-colour term ignored: `border: 1px solid var(--accent)` and `border: 2px
// solid var(--accent)` are the same claim to this guard; `... var(--accent)`
// and `... var(--edge)` are not. `none` is not a colour term (it is the other
// spelling of "paints nothing", like a border's `0`); `transparent` and
// `currentColor` are. A var() term expands to the colour terms of the token's
// value in tokens.css, so a template's literal `rgba(6,9,10,.92)` and the
// served `var(--caption-fade)` that holds it compare equal; whether the
// token's own value is right is theme_test.go's job.
//
// TYPE AND SHAPE families - font-family, font-size, font-weight, font-style,
// letter-spacing, text-transform, border-radius, clip-path, outline-offset -
// are compared as whitespace-normalised text, with two stated equivalences:
// `0px` is `0`, and a font family named literally in a template is the token
// that serves that face (fontFamilyAliases, with the accepted readme's words).
//
// background-image is excluded, and it is the one exclusion that costs
// something: filelist-c's ticked checkbox writes its tick as an inline SVG
// data URI, the served sheet hoists the same image into --tick-mark, and
// comparing those compares tokenisation rather than colour. The `background`
// shorthand IS compared - it is where the progress segments and the reach
// blocks write their fill.

// declaredFamilies is every compared family a declared property sets.
func declaredFamilies(prop string) []string {
	sides := []string{"border-top-color", "border-right-color", "border-bottom-color", "border-left-color"}
	switch prop {
	case "color", "caret-color", "fill", "stroke", "box-shadow", "text-shadow", "text-decoration-color",
		"font-family", "font-size", "font-weight", "font-style", "letter-spacing", "text-transform",
		"clip-path", "outline-offset":
		return []string{prop}
	case "background", "background-color":
		return []string{"background"}
	case "border", "border-color":
		return sides
	case "border-top", "border-right", "border-bottom", "border-left":
		return []string{prop + "-color"}
	case "border-top-color", "border-right-color", "border-bottom-color", "border-left-color":
		return []string{prop}
	case "outline", "outline-color":
		return []string{"outline-color"}
	case "text-decoration":
		return []string{"text-decoration-color"}
	case "font":
		return []string{"font-family", "font-size", "font-weight", "font-style"}
	case "border-radius", "border-top-left-radius", "border-top-right-radius",
		"border-bottom-right-radius", "border-bottom-left-radius":
		return []string{"border-radius"}
	}
	return nil
}

func colourFamily(f string) bool {
	switch f {
	case "font-family", "font-size", "font-weight", "font-style", "letter-spacing", "text-transform",
		"clip-path", "outline-offset", "border-radius":
		return false
	}
	return true
}

// inheritedFamilies are the families CSS inherits from the parent when no
// rule sets them on the element itself.
var inheritedFamilies = map[string]bool{
	"color": true, "caret-color": true, "fill": true, "stroke": true, "text-shadow": true,
	"font-family": true, "font-size": true, "font-weight": true, "font-style": true,
	"letter-spacing": true, "text-transform": true,
}

// initialValues is what a non-inherited text family is when nothing sets it.
var initialValues = map[string]string{
	"border-radius": "0", "clip-path": "none", "outline-offset": "0",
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
		if normaliseColourTerm(a[i]) != normaliseColourTerm(b[i]) {
			return false
		}
	}
	return true
}

var leadingZeroRe = regexp.MustCompile(`([(,])0\.`)

func normaliseColourTerm(s string) string {
	s = strings.ToLower(strings.Join(strings.Fields(s), ""))
	return leadingZeroRe.ReplaceAllString(s, "$1.")
}

// familyText is the text a declaration gives one TYPE/SHAPE family: the value
// itself for a longhand, and the family's part of a `font` shorthand.
func familyText(d designDecl, family string) (string, bool) {
	if d.prop != "font" {
		return d.value, true
	}
	v := strings.TrimSpace(d.value)
	switch v {
	case "inherit", "initial", "unset":
		return v, true
	}
	// font: [style] [weight] size[/line-height] family...
	fields := strings.Fields(v)
	style, weight := "normal", "normal"
	for i, f := range fields {
		switch {
		case f == "italic" || f == "oblique":
			style = f
		case f == "bold" || f == "bolder" || f == "lighter" || (len(f) == 3 && f[1:] == "00" && f[0] >= '1' && f[0] <= '9'):
			weight = f
		case f == "normal":
		default:
			size, _, _ := strings.Cut(f, "/")
			switch family {
			case "font-style":
				return style, true
			case "font-weight":
				return weight, true
			case "font-size":
				return size, true
			case "font-family":
				rest := strings.Join(fields[i+1:], " ")
				if strings.Contains(f, "/") && strings.HasSuffix(f, "/") && len(fields) > i+1 {
					rest = strings.Join(fields[i+2:], " ")
				}
				return rest, rest != ""
			}
		}
	}
	return "", false
}

// fontFamilyAliases: a template names a face literally where torpeek serves
// it through a token, because the template loads it from Google Fonts and
// torpeek may not (the accepted readme, "Three edits to make in every patch"
// item 2: "Chakra Petch and Share Tech Mono have to arrive as local woff2").
// A literal family immediately followed by the token that serves that face
// is that token; nothing else about a family list is rewritten.
var fontFamilyAliases = map[string]string{
	`"chakra petch",var(--sans)`:    "var(--sans)",
	`'chakra petch',var(--sans)`:    "var(--sans)",
	`"share tech mono",var(--mono)`: "var(--mono)",
	`'share tech mono',var(--mono)`: "var(--mono)",
}

const fontAliasQuote = "Chakra Petch and Share Tech Mono have to arrive as local `woff2`"

var zeroUnitRe = regexp.MustCompile(`(^|[\s,(])0(px|rem|em)\b`)

func normaliseValue(v string) string {
	v = strings.Join(strings.Fields(v), " ")
	v = strings.ReplaceAll(v, ", ", ",")
	v = strings.ToLower(v)
	v = zeroUnitRe.ReplaceAllString(v, "${1}0")
	if a, ok := fontFamilyAliases[v]; ok {
		v = a
	}
	switch v {
	case "normal":
		return "normal"
	}
	return v
}

// TestTheFontAliasIsTheReadmesOwn checks the alias's justification is still
// what the accepted readme says.
func TestTheFontAliasIsTheReadmesOwn(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(templatesDir, "readme.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(strings.Fields(string(b)), " "), fontAliasQuote) {
		t.Errorf("docs/templates/readme.md no longer says %q; fontFamilyAliases rests on it", fontAliasQuote)
	}
}

// ---------------------------------------------------------------------------
// Reading which templates are ACCEPTED (TOR-253 criterion 3).
// ---------------------------------------------------------------------------

var (
	applyRowRe   = regexp.MustCompile("(?m)^\\|\\s*\\d+\\s*\\|[^|]*\\|\\s*`([a-z0-9-]+)/`\\s*\\|")
	keptRecRe    = regexp.MustCompile("`([a-z0-9-]+)/`")
	templatesDir = filepath.Join("..", "..", "docs", "templates")
	inheritedDir = filepath.Join(templatesDir, "inherited")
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
			r.folder = folder
			rules = append(rules, r)
		}
	}
	if !found {
		t.Errorf("%s is named as an accepted direction by docs/templates/readme.md but holds no "+
			".css, so nothing in it can be checked against the page", dir)
	}
	return rules
}

// inheritedRules parses docs/templates/inherited/<folder>.css, when there is
// one. accordion-scale has none, and that is recorded rather than assumed:
// its card is a report drawn in inline styles on no torpeek class, so its
// render takes nothing from a stylesheet (DESIGNGUARD.md). Every other
// accepted folder must have one - a template whose inherited half went
// missing would otherwise quietly shrink back to TOR-253's reading.
func inheritedRules(t *testing.T, folder string) []designRule {
	t.Helper()
	path := filepath.Join(inheritedDir, folder+".css")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) && folder == "accordion-scale" {
		return nil
	}
	if err != nil {
		t.Fatalf("reading %s, the design %s draws without writing: %v - regenerate it "+
			"(docs/acceptance/designguard/DESIGNGUARD.md) rather than dropping it", path, folder, err)
	}
	var rules []designRule
	for _, r := range parseFlatCSS("inherited/"+folder+".css", string(b)) {
		r.folder = folder
		r.inherited = true
		rules = append(rules, r)
	}
	if len(rules) == 0 {
		t.Fatalf("%s holds no rules", path)
	}
	return rules
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// THE SERVED TOKENS, for expanding a var() colour term (expandTerms): a
// template writing `background:#08110F` and the served page writing
// `background: var(--plate-ground)` reach one colour two ways (tokens.css
// records at --plate-ground why the patches spend some colours as literals,
// and TestEveryColourComesFromAToken forces them into tokens once folded in).
// ---------------------------------------------------------------------------

var tokenDeclRe = regexp.MustCompile(`(?m)^\s*(--[a-z0-9-]+):\s*([^;]+);`)

// tokenValues reads tokens.css's own :root block and indexes it by name.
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

// ---------------------------------------------------------------------------
// TEMPLATE PRECEDENCE - two accepted templates that draw the same rule, and
// the templates' OWN words saying which one owns it. This is not an
// exception: nothing here serves anything other than the design. It says
// which part of the design is the design where the handoff drew a rule twice.
//
// Every entry quotes the template text that decides it, and
// TestEveryPrecedenceQuotesItsTemplate checks the quote is really there - a
// precedence nobody can point at in docs/templates is a guess, and a guess is
// what an owner exception exists to replace. An entry that takes no rule out
// fails as stale (TestNoPrecedenceHasGoneStale).
// ---------------------------------------------------------------------------

type templatePrecedence struct {
	loser    string         // the accepted folder whose rules give way
	selector *regexp.Regexp // matched against the loser rule's normalised selector
	winner   string         // the folder that owns the rule
	source   string         // file under docs/templates holding the quote
	quote    string         // verbatim, whitespace-normalised when checked
}

// pickerClassRe matches a selector naming `.picker` or any `.picker-*` class.
var pickerClassRe = regexp.MustCompile(`\.picker(-[a-z0-9-]+)?\b`)

var templatePrecedences = []templatePrecedence{
	// TOR-253 declared rundetail-b2's six checkbox and open-row restatements
	// as divergences because no served selector answers to `.picker-file`'s
	// spelling of them; they were never divergences. filelist-c is the patch
	// that owns them, restates the ones it keeps (its readme's merge table:
	// rundetail-b2's block "kept, restated here"), and is compared on its own.
	{loser: "rundetail-b2", selector: pickerClassRe, winner: "filelist-c",
		source: "readme.md", quote: "`filelist-c/` owns every `.picker-*` rule."},
	// filelist-c still restates the kit chevron on .picker-open's ::before
	// (8px, --edge, --accent when open). accordion-scale, which owns the mark,
	// says that draft is the one it replaced (TOR-259, TOR-263).
	{loser: "filelist-c", selector: regexp.MustCompile(`\.picker-open::before$`), winner: "accordion-scale",
		source: "accordion-scale/accordion-scale.css",
		quote:  "the kit's chevron replaces the \"▸\"/\"▾\" glyph HERE, in the one rule, and not on .picker-open where an earlier draft of my patches put it"},
	{loser: "filelist-c", selector: regexp.MustCompile(`\.picker-open::before$`), winner: "accordion-scale",
		source: "readme.md",
		quote:  "It owns `.disclosure-mark` in `base.css` — one chevron for all three depths — and the open-state rail as a function of `data-accordion-level`. Later patches assume both and draw neither."},
}

// TEMPLATE REUSE - a rule one accepted template draws for ANOTHER template's
// element, in the accepted readme's own words. The compare dialog's close
// cross is framepanel-hud-a's: compare-hud-a draws the dialog, but "3 needs
// 2" - the cross is patch 2's `.lightbox-close` - and patch 2 writes it under
// its preview host's doubled `.lightbox.lightbox`, which the compare card's
// markup has no ancestor for. So patch 2's close-cross rules are read a
// second time with that host dropped, the way readme fold step 1 drops it,
// at patch 2's own place in the precedence. Every entry quotes the readme and
// fails when stale, like a precedence.
type templateReuse struct {
	folder   string         // the folder whose rules are reused
	selector *regexp.Regexp // matched against the raw selector
	replace  string         // the selector the reused copy is read under
	source   string
	quote    string
}

var templateReuses = []templateReuse{
	{folder: "framepanel-hud-a", selector: regexp.MustCompile(`^\.lightbox\.lightbox (\.lightbox-close\b.*)$`),
		replace: "$1", source: "readme.md",
		quote: "**3 needs 2.** The compare dialog's close cross reuses `.lightbox-close` from `framepanel.css`. " +
			"Alone, patch 3 leaves a round-cornered × on a chamfered panel."},
}

// ---------------------------------------------------------------------------
// A DECLARATION THE BROWSER DOES NOT PAINT, AND THE TEMPLATE'S OWN WORDS FOR
// WHAT IT MEANT. Not an owner exception, and not a way around one: an entry
// here needs (1) the template's own sentence stating what the declaration is
// for, checked to be in the template file, (2) a measured fact that the
// declaration as written never paints that, and (3) a test already in the
// repo that pins the served page to the template's stated intent - named, and
// checked to exist. The served page then answers to the template's words, and
// the question whether the owner wants the declaration's literal (invisible)
// result instead stays open and reported, not decided here.
// ---------------------------------------------------------------------------

type templateIntent struct {
	selector, family, served string // as an ownerException's key
	source, quote            string // the template's words
	fact                     string
	pinnedBy                 string // the Go test that holds the served page to the intent
}

var templateIntents = []templateIntent{
	{selector: ".grid .thumb-shifted img", family: "box-shadow", served: ".thumb-shifted img",
		source: "filedetail-plate/filedetail-plate.css",
		quote:  "shifted keeps its one signal and nothing more: the warn foot.",
		fact: "an inset box-shadow is painted below an element's content, and an <img>'s content is " +
			"the frame, so `inset 0 -3px 0 var(--warn)` draws no foot on any cell that has a picture " +
			"(TOR-230, measured against a <div> of the same size, which draws it); the served page " +
			"draws the foot as a 3px --warn bottom border, which is painted over the content",
		pinnedBy: "TestTheFourCellStatesStillReadAsFour"},
}

func findTemplateIntent(selector, family, served string) (int, bool) {
	for i, e := range templateIntents {
		if e.selector == selector && e.family == family && e.served == served {
			return i, true
		}
	}
	return -1, false
}

// ---------------------------------------------------------------------------
// OWNER EXCEPTIONS (TOR-253 criterion 5, TOR-265 criterion 5). The owner's
// standing rule, 2026-09-14: the accepted templates are the specification of
// appearance, "а не просто как референс"; a divergence is a defect unless he
// approved that exception in his own words.
//
// So every entry carries the question he was asked and his answer VERBATIM -
// not a paraphrase, and not a session's argument for why the divergence is
// reasonable. TestEveryOwnerExceptionQuotesTheOwnerAtItsRule checks the answer
// is non-empty AND appears in the served stylesheet that sets the divergent
// value, so the rule a reader opens carries the same words this list does.
// An exception covers one (design selector, property family) - a rule that
// gains a second divergence still fails on it - and one that no longer
// explains any divergence fails as stale.
//
// The question is kept beside the answer because the answer is a choice
// among options ("Внутри, видно (рекомендую)") and means nothing without
// what the options were.
// ---------------------------------------------------------------------------

type ownerException struct {
	selector string // the deciding design rule's selector, normalised
	family   string // the property family (declaredFamilies)
	served   string // the deciding served rule's selector, normalised; "" when nothing is served
	// approves is what the owner's answer allows the served value to be - so
	// the exception covers the value he chose, not whatever that served rule
	// might later say.
	approves approval
	asked    string // what the owner was asked, in brief
	answer   string // the owner's words, verbatim
	date     string
}

type approval struct {
	what string
	ok   func(served resolved, tokens map[string]string) bool
}

// servesColour approves exactly one colour, token-expanded.
func servesColour(value string) approval {
	return approval{"serves " + value, func(r resolved, tokens map[string]string) bool {
		return r.ok && sameTerms(r.terms, expandTerms(tokens, colourTerms(value), 0))
	}}
}

// insideTheClip approves any negative outline offset: the answer was "inside",
// not a number of pixels.
var insideTheClip = approval{"a negative outline-offset", func(r resolved, _ map[string]string) bool {
	return r.ok && strings.HasPrefix(r.text, "-")
}}

const (
	ownerRingInside = "Внутри, видно (рекомендую)"
	askedRingInside = "focus ring on a control with a clip-path: inside at a negative offset (visible), " +
		"or outside as the design draws it (clipped away, invisible)"
	ownerRingDark = "Тёмное, видно (рекомендую)"
	askedRingDark = "focus ring on an accent-filled control: --plate-ink (visible), or the design's " +
		"--highlight/--accent ring (1.46 contrast on --accent)"
	ownerInk2 = "--ink-2, читаемо (рекомендую)"
	askedInk2 = "faint text the design draws in --ink-3 (3.14-4.14 contrast, under 4.5): keep --ink-2, " +
		"or --ink-3 as drawn"
	ownerDate = "2026-09-14"
)

var ownerExceptions = []ownerException{
	// The ring inside the clip. Each of these controls has a clip-path, and
	// an outline painted outside the border box is clipped away entirely
	// (TOR-245 measured it: +2px draws no ring at all).
	{`.picker input[type="checkbox"]:focus-visible`, "outline-offset",
		`.picker input[type="checkbox"]:focus-visible`, insideTheClip, askedRingInside, ownerRingInside, ownerDate},
	{`.lightbox .lightbox-close:focus-visible`, "outline-offset",
		`.lightbox-close:focus-visible`, insideTheClip, askedRingInside, ownerRingInside, ownerDate},
	{`.lightbox-close:focus-visible`, "outline-offset", // the compare dialog's close cross, patch 2's rule reused
		`.lightbox-close:focus-visible`, insideTheClip, askedRingInside, ownerRingInside, ownerDate},
	{`.compare-flip:focus-visible`, "outline-offset",
		`.compare-flip:focus-visible`, insideTheClip, askedRingInside, ownerRingInside, ownerDate},

	// The dark ring on an accent-filled control: the ticked checkbox. The
	// same answer covers Regenerate, and has no entry here because the design
	// gives Regenerate no focus ring of its own to diverge from - filedetail-
	// plate writes none and its render inherited none; the quote is at
	// filelist.css's .file-regen-go:focus-visible all the same.
	{`.picker input[type="checkbox"]:focus-visible`, "outline-color",
		`.picker input[type="checkbox"]:checked:focus-visible`, servesColour("var(--plate-ink)"), askedRingDark, ownerRingDark, ownerDate},

	// Faint text at --ink-2, not the design's --ink-3.
	{`.runs .run-th-unit`, "color", `.run-th-unit`, servesColour("var(--ink-2)"), askedInk2, ownerInk2, ownerDate},
	{`.runs .run-cell-metric[data-absent="true"]`, "color", `.run-cell-metric[data-absent="true"]`,
		servesColour("var(--ink-2)"), askedInk2, ownerInk2, ownerDate},
	{`.picker .picker-mark`, "color", `.picker-mark`, servesColour("var(--ink-2)"), askedInk2, ownerInk2, ownerDate},
}

func findOwnerException(d divergence, tokens map[string]string) (int, bool) {
	for i, e := range ownerExceptions {
		if e.selector == d.designSel && e.family == d.family && e.served == d.servedSel && e.approves.ok(d.served, tokens) {
			return i, true
		}
	}
	return -1, false
}

// ---------------------------------------------------------------------------
// THE GUARD ITSELF.
// ---------------------------------------------------------------------------

// designModel is the design and the served sheets, compiled for the cascade.
type designModel struct {
	folders        []string
	design         []cascadeRule // inherited (tier 0) and template (tier 1) rules
	served         []cascadeRule
	usedPrecedence map[int]bool
	usedReuse      map[int]bool
	usedIntents    map[int]bool
	fontFaces      []fontFace
	unreadable     map[string]string // selector -> why the matcher cannot read it
}

// buildDesign assembles the design - every accepted template's rules and its
// inherited table, minus what a template precedence takes out - and the
// served sheets, both compiled for the cascade.
func buildDesign(t *testing.T) designModel {
	t.Helper()
	accepted, _ := acceptedTemplates(t)
	m := designModel{folders: accepted, usedPrecedence: map[int]bool{}, usedReuse: map[int]bool{},
		fontFaces: servedFontFaces(t), unreadable: map[string]string{}}
	reuse := func(folder string, rules []designRule) []designRule {
		out := rules
		for i, ru := range templateReuses {
			if ru.folder != folder {
				continue
			}
			for _, r := range rules {
				if !ru.selector.MatchString(r.raw) {
					continue
				}
				c := r
				c.raw = ru.selector.ReplaceAllString(r.raw, ru.replace)
				c.sel = normaliseSelector(c.raw)
				out = append(out, c)
				m.usedReuse[i] = true
			}
		}
		return out
	}

	keep := func(rules []designRule) []designRule {
		var out []designRule
		for _, r := range rules {
			superseded := false
			for i, p := range templatePrecedences {
				if p.loser == r.folder && p.selector.MatchString(r.sel) {
					m.usedPrecedence[i] = true
					superseded = true
				}
			}
			if !superseded {
				out = append(out, r)
			}
		}
		return out
	}
	absorb := func(rules []cascadeRule, unreadable map[string]string) []cascadeRule {
		for k, v := range unreadable {
			m.unreadable[k] = v
		}
		return rules
	}

	for i, folder := range accepted {
		inh, u := compileRules(keep(renameRules(inheritedRules(t, folder))), 0, i)
		m.design = append(m.design, absorb(inh, u)...)
		tpl, u := compileRules(keep(reuse(folder, renameRules(templateRules(t, folder)))), 1, i)
		m.design = append(m.design, absorb(tpl, u)...)
	}
	for i, name := range stylesheetFiles {
		b, err := embedded.ReadFile("assets/" + name)
		if err != nil {
			t.Fatalf("reading the embedded %s: %v", name, err)
		}
		srv, u := compileRules(parseFlatCSS(name, string(b)), 0, i)
		m.served = append(m.served, absorb(srv, u)...)
	}
	return m
}

// renameRules applies markupRenames to a design rule's selector, the same way
// templateMarkup applies them to the markup.
func renameRules(rules []designRule) []designRule {
	for i := range rules {
		for _, rn := range markupRenames {
			re := regexp.MustCompile(`\.` + regexp.QuoteMeta(rn.from) + `\b`)
			rules[i].raw = re.ReplaceAllString(rules[i].raw, "."+rn.to)
			rules[i].sel = normaliseSelector(rules[i].raw)
		}
	}
	return rules
}

// expandTerms replaces each var(--x) colour term with the colour terms of
// tokens.css's value for --x, recursively. A token whose value holds no
// colour term at all (a pattern, a length) stays as its var() reference,
// which still compares equal to the same reference on the other side.
func expandTerms(tokens map[string]string, terms []string, depth int) []string {
	var out []string
	for _, term := range terms {
		m := varRefRe.FindStringSubmatch(term)
		if m == nil || depth > 4 {
			out = append(out, term)
			continue
		}
		val, ok := tokens[m[1]]
		inner := colourTerms(val)
		if !ok || len(inner) == 0 {
			out = append(out, term)
			continue
		}
		out = append(out, expandTerms(tokens, inner, depth+1)...)
	}
	return out
}

// sideTerm picks one side's colour out of a multi-value border-color.
func sideTerm(d designDecl, family string, terms []string) []string {
	if d.prop != "border-color" || len(terms) < 2 {
		return terms
	}
	idx := map[string][4]int{
		"2": {0, 1, 0, 1}, "3": {0, 1, 2, 1}, "4": {0, 1, 2, 3},
	}[fmt.Sprint(len(terms))]
	side := map[string]int{"border-top-color": 0, "border-right-color": 1, "border-bottom-color": 2, "border-left-color": 3}[family]
	return []string{terms[idx[side]]}
}

// resolved is what one side ends on for one family of one element in one
// context, after inheritance and `inherit`.
type resolved struct {
	decl    designDecl
	rule    cascadeRule
	ok      bool
	via     *domEl // the ancestor the value was inherited from, nil when set on the element
	terms   []string
	text    string
	initial bool // nothing sets it: the property's initial value
}

func resolveFamily(rules []cascadeRule, tokens map[string]string, e *domEl, ctx matchCtx, family string) resolved {
	el := e
	c := ctx
	for depth := 0; el != nil && el.tag != "#root" && depth < 64; depth++ {
		decl, rule, ok := cascadeWinner(rules, el, c, family)
		inheritKeyword := false
		if ok {
			if colourFamily(family) {
				terms := sideTerm(decl, family, colourTerms(decl.value))
				if len(terms) == 1 && strings.EqualFold(terms[0], "inherit") {
					inheritKeyword = true
				} else {
					r := resolved{decl: decl, rule: rule, ok: true, terms: expandTerms(tokens, terms, 0)}
					if el != e || c.pseudoEl != ctx.pseudoEl {
						r.via = el
					}
					return r
				}
			} else if text, has := familyText(decl, family); has {
				if normaliseValue(text) == "inherit" {
					inheritKeyword = true
				} else {
					r := resolved{decl: decl, rule: rule, ok: true, text: normaliseValue(text)}
					if el != e || c.pseudoEl != ctx.pseudoEl {
						r.via = el
					}
					return r
				}
			}
		}
		if !inheritKeyword && !inheritedFamilies[family] {
			break
		}
		// Inherit: a pseudo-element from its element, an element from its parent.
		if c.pseudoEl != "" {
			c.pseudoEl = ""
		} else {
			el = el.parent
		}
	}
	return resolved{initial: true, text: initialValues[family]}
}

func (r resolved) String() string {
	if !r.ok {
		if r.text != "" {
			return "nothing (initial " + r.text + ")"
		}
		return "nothing"
	}
	s := fmt.Sprintf("%s: %s (%s:%d)", r.decl.prop, r.decl.value, r.rule.file, r.rule.line)
	if r.via != nil {
		s += " inherited from " + r.via.describe()
	}
	return s
}

func sameResolved(family string, design, served resolved) bool {
	if colourFamily(family) {
		return sameTerms(design.terms, served.terms)
	}
	if !served.ok && design.ok {
		return initialValues[family] != "" && normaliseValue(design.text) == initialValues[family]
	}
	return design.text == served.text
}

// sameFace settles a font-weight that differs as text but renders the same
// face: CSS picks a weight from the faces a family actually has, and torpeek
// ships some families in one weight only (Torpeek Tech Mono is 400 alone, and
// font_test.go's TestEveryWeightTheCSSAsksForIsCovered keeps it so). A
// design's 500 and a served 400 in that family both select the 400 face, and
// neither is emboldened (a browser synthesises bold only for 600 and up) -
// the page looks the same, so this is not a divergence of appearance. Both
// weights are matched against the family the SERVED page renders the element
// in; a family that differs is its own font-family comparison.
func sameFace(m designModel, tokens map[string]string, e *domEl, ctx matchCtx, family string, design, served resolved) bool {
	if family != "font-weight" || !design.ok || !served.ok {
		return false
	}
	fam := resolveFamily(m.served, tokens, e, ctx, "font-family")
	if !fam.ok {
		return false
	}
	first := fam.text
	if mm := regexp.MustCompile(`^var\((--[a-z0-9-]+)\)`).FindStringSubmatch(first); mm != nil {
		first = strings.ToLower(tokens[mm[1]])
	}
	first = strings.Trim(strings.TrimSpace(strings.Split(first, ",")[0]), `"'`)
	dw, ok1 := weightNumber(design.text)
	sw, ok2 := weightNumber(served.text)
	if !ok1 || !ok2 {
		return false
	}
	df, dsyn, ok1 := selectFace(m.fontFaces, first, dw)
	sf, ssyn, ok2 := selectFace(m.fontFaces, first, sw)
	return ok1 && ok2 && df == sf && dsyn == ssyn
}

type divergence struct {
	folder, element, context string
	family                   string
	design, served           resolved
	designSel, servedSel     string
	count                    int
}

func (d divergence) String() string {
	return fmt.Sprintf("%s %s%s on %s (%s, x%d): the design has %s; the served stylesheets have %s",
		d.designSel, d.family, d.context, d.element, d.folder, d.count, d.design, d.served)
}

// contexts is every (pseudo-element, state) a design rule dresses.
func designContexts(rules []cascadeRule) []matchCtx {
	seen := map[[2]string]bool{{"", ""}: true}
	out := []matchCtx{{}}
	for _, r := range rules {
		pe := r.sel.targetPseudoElement()
		states := append([]string{""}, r.sel.states()...)
		for _, st := range states {
			k := [2]string{pe, st}
			if !seen[k] {
				seen[k] = true
				out = append(out, matchCtx{state: st, pseudoEl: pe})
			}
		}
	}
	return out
}

// designDivergences walks every element every accepted template draws, in
// every context a design rule dresses, and returns each family where the
// design and the served stylesheets end on different values - grouped by
// (design rule, family, served rule) - with the owner exceptions it needed
// and the model it used.
func designDivergences(t *testing.T) (undeclared []divergence, used map[int]divergence, model designModel) {
	t.Helper()
	model = buildDesign(t)
	usedIntents := map[int]bool{}
	defer func() { model.usedIntents = usedIntents }()
	tokens := tokenValues(t)
	used = map[int]divergence{}
	contexts := designContexts(model.design)
	matched := map[*cascadeRule]bool{}
	byKey := map[string]*divergence{}
	var order []string

	compare := func(folder string, e *domEl, ctx matchCtx, onlyRule *cascadeRule) {
		ctx.target = e
		// The families some design rule decides for e in this context, and
		// for a state context only the ones a rule OF that state decides -
		// the rest were compared at rest.
		var designHere []cascadeRule
		for i := range model.design {
			r := &model.design[i]
			if r.atRule == "" && r.sel.matches(e, ctx) {
				designHere = append(designHere, *r)
				matched[r] = true
			}
		}
		if len(designHere) == 0 {
			return
		}
		families := map[string]bool{}
		for _, r := range designHere {
			for _, d := range r.decls {
				for _, f := range declaredFamilies(d.prop) {
					families[f] = true
				}
			}
		}
		for _, family := range sortedKeys(families) {
			design := resolveFamily(designHere, tokens, e, ctx, family)
			if !design.ok || design.via != nil {
				continue // decided on an ancestor: compared there
			}
			if ctx.state != "" && !contains(design.rule.sel.states(), ctx.state) {
				continue // the state does not dress this family: compared at rest
			}
			if onlyRule != nil && design.rule.raw != onlyRule.raw {
				continue
			}
			// The served side resolves over every served rule, walking the
			// template's parents for inheritance.
			served := resolveFamily(model.served, tokens, e, ctx, family)
			if sameResolved(family, design, served) || sameFace(model, tokens, e, ctx, family, design, served) {
				continue
			}
			cx := ""
			if ctx.pseudoEl != "" {
				cx += " ::" + ctx.pseudoEl
			}
			if ctx.state != "" {
				cx += " :" + ctx.state
			}
			d := divergence{folder: folder, element: e.describe(), context: cx, family: family,
				design: design, served: served, designSel: normaliseSelector(design.rule.raw)}
			if served.ok {
				d.servedSel = normaliseSelector(served.rule.raw)
			}
			key := strings.Join([]string{d.designSel, family, d.servedSel, fmt.Sprint(design.terms), design.text,
				fmt.Sprint(served.terms), served.text}, "\x00")
			if prev, ok := byKey[key]; ok {
				prev.count++
				continue
			}
			d.count = 1
			byKey[key] = &d
			order = append(order, key)
		}
	}

	for _, folder := range model.folders {
		root := templateMarkup(t, folder)
		root.walk(func(e *domEl) {
			if e == root {
				return
			}
			for _, ctx := range contexts {
				compare(folder, e, ctx, nil)
			}
		})
	}

	// A design rule no drawn element exercises - a state the cards do not
	// draw, like a replaying row or a full-zoom lightbox - is compared on the
	// smallest markup its own selector describes.
	for i := range model.design {
		r := &model.design[i]
		if matched[r] || r.atRule != "" || r.inherited {
			continue
		}
		target, ctx := exemplar(r.sel)
		compare(r.folder+" (exemplar of its own selector)", target, ctx, r)
	}

	for _, key := range order {
		d := *byKey[key]
		if idx, ok := findTemplateIntent(d.designSel, d.family, d.servedSel); ok {
			usedIntents[idx] = true
			continue
		}
		if idx, ok := findOwnerException(d, tokens); ok {
			if prev, seen := used[idx]; seen {
				d.count += prev.count
			}
			used[idx] = d
			continue
		}
		undeclared = append(undeclared, d)
	}
	sort.SliceStable(undeclared, func(i, j int) bool { return undeclared[i].designSel < undeclared[j].designSel })
	return undeclared, used, model
}

// exemplar builds the smallest markup a selector describes and returns its
// target element and the context its states and pseudo-element put it in.
func exemplar(c selComplex) (*domEl, matchCtx) {
	root := &domEl{tag: "#root", attrs: map[string]string{}}
	var ctx matchCtx
	var prev *domEl
	for i, comp := range c.compounds {
		el := exemplarEl(comp, &ctx)
		switch {
		case i == 0:
			el.parent = root
			root.children = append(root.children, el)
		case c.combs[i-1] == '+' || c.combs[i-1] == '~':
			el.parent = prev.parent
			prev.parent.children = append(prev.parent.children, el)
		default:
			el.parent = prev
			prev.children = append(prev.children, el)
		}
		for _, ps := range comp.pseudos {
			if ps.name == "has" && len(ps.args) > 0 {
				attachExemplar(el, ps.args[0])
			}
			if contains(statePseudoClasses, ps.name) && ctx.state == "" {
				ctx.state = ps.name
				ctx.target = el
			}
		}
		prev = el
	}
	ctx.pseudoEl = c.targetPseudoElement()
	if ctx.target == nil {
		ctx.target = prev
	}
	return prev, ctx
}

func exemplarEl(comp selCompound, ctx *matchCtx) *domEl {
	el := &domEl{tag: comp.tag, id: comp.id, attrs: map[string]string{}}
	if el.tag == "" || el.tag == "*" {
		el.tag = "div"
	}
	el.classes = append(el.classes, comp.classes...)
	for _, a := range comp.attrs {
		el.attrs[a.name] = a.value
	}
	for _, ps := range comp.pseudos {
		switch ps.name {
		case "checked", "disabled":
			el.attrs[ps.name] = ""
		case "is", "where":
			if len(ps.args) > 0 && len(ps.args[0].compounds) == 1 {
				inner := exemplarEl(ps.args[0].compounds[0], ctx)
				el.classes = append(el.classes, inner.classes...)
				for k, v := range inner.attrs {
					el.attrs[k] = v
				}
			}
		}
	}
	return el
}

func attachExemplar(anchor *domEl, rel selComplex) {
	parent := anchor
	for i, comp := range rel.compounds {
		var ctx matchCtx
		el := exemplarEl(comp, &ctx)
		if i > 0 && (rel.combs[i-1] == '+' || rel.combs[i-1] == '~') {
			parent = parent.parent
		}
		el.parent = parent
		parent.children = append(parent.children, el)
		parent = el
	}
}

// TestNoServedStyleDriftsOffTheAcceptedDesignWithoutTheOwnersWord is TOR-253's
// guard, widened by TOR-265 to every element the accepted templates draw -
// stateless ones included - and to what their renders inherited, compared
// through a cascade over the templates' own markup rather than by selector
// text.
func TestNoServedStyleDriftsOffTheAcceptedDesignWithoutTheOwnersWord(t *testing.T) {
	undeclared, _, _ := designDivergences(t)
	for _, d := range undeclared {
		t.Errorf("%s. The accepted design is the specification (owner, 2026-09-14): fix the served "+
			"rule, or - only if the owner approved serving something else, in his own words - add "+
			"ownerException{%q, %q, %q, ...} quoting him, and quote him at the rule too",
			d, d.designSel, d.family, d.servedSel)
	}
}

// TestTheCascadeUnderstandsEverySelectorItIsGiven: a selector the matcher
// cannot read is a rule the guard cannot see, on either side.
func TestTheCascadeUnderstandsEverySelectorItIsGiven(t *testing.T) {
	model := buildDesign(t)
	for _, k := range sortedKeys(model.unreadable) {
		t.Errorf("%s: %s - teach designcascade_test.go's matcher this, rather than letting the "+
			"rule drop out of the comparison", k, model.unreadable[k])
	}
}

// TestNoOwnerExceptionHasGoneStale fails on an exception no divergence needed
// this run: the served rule came back to the design, or the rules it names no
// longer exist. Either way it is not an exception any more.
func TestNoOwnerExceptionHasGoneStale(t *testing.T) {
	_, used, _ := designDivergences(t)
	for i, e := range ownerExceptions {
		if _, ok := used[i]; !ok {
			t.Errorf("ownerException{%q, %q, %q, %s} is stale: no divergence in this run needed it - the "+
				"served rule now agrees with the design, serves something other than what the owner "+
				"approved, or one of the rules it names no longer exists. Remove the entry and its "+
				"quote at the rule, or put back what he approved", e.selector, e.family, e.served, e.approves.what)
		}
	}
}

// TestEveryOwnerExceptionQuotesTheOwnerAtItsRule is criterion 5's "each must
// quote the owner", checked rather than trusted: the answer is there, it is
// dated, and the served stylesheet whose rule serves the excused value carries
// the same words at that rule - in its body or the 40 lines above it - so an exception cannot be
// added here without the rule a reader opens saying who approved it.
func TestEveryOwnerExceptionQuotesTheOwnerAtItsRule(t *testing.T) {
	_, used, _ := designDivergences(t)
	for i, e := range ownerExceptions {
		if strings.TrimSpace(e.answer) == "" || strings.TrimSpace(e.asked) == "" || e.date == "" {
			t.Errorf("ownerException{%q, %q} has no verbatim answer, question or date; an exception "+
				"without the owner's own words is not an exception", e.selector, e.family)
			continue
		}
		d, ok := used[i]
		if !ok || !d.served.ok {
			continue // stale: reported by the stale test
		}
		b, err := embedded.ReadFile("assets/" + d.served.rule.file)
		if err != nil {
			t.Fatalf("reading %s: %v", d.served.rule.file, err)
		}
		lines := strings.Split(string(b), "\n")
		from := d.served.rule.line - 40
		if from < 0 {
			from = 0
		}
		to := d.served.rule.line
		for to < len(lines) && !strings.Contains(lines[to-1], "}") {
			to++ // through the rule's own body, where a comment can sit too
		}
		near := strings.Join(strings.Fields(strings.Join(lines[from:to], " ")), " ")
		if !strings.Contains(near, e.answer) {
			t.Errorf("ownerException{%q, %q}: %s:%d serves %s: %s, and neither the rule nor the 40 lines "+
				"above it quote the owner's answer %q - record it at the rule as well as here",
				e.selector, e.family, d.served.rule.file, d.served.rule.line, d.served.decl.prop,
				d.served.decl.value, e.answer)
		}
	}
}

// TestEveryTemplateIntentIsQuotedPinnedAndLive checks each templateIntent's
// three legs: the template says it, a test pins the served page to it, and a
// divergence still needs it.
func TestEveryTemplateIntentIsQuotedPinnedAndLive(t *testing.T) {
	_, _, model := designDivergences(t)
	tests, _ := filepath.Glob("*_test.go")
	var all strings.Builder
	for _, f := range tests {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(b)
	}
	for i, in := range templateIntents {
		b, err := os.ReadFile(filepath.Join(templatesDir, in.source))
		if err != nil {
			t.Fatalf("reading %s: %v", in.source, err)
		}
		if !strings.Contains(strings.Join(strings.Fields(string(b)), " "), in.quote) {
			t.Errorf("templateIntent %s/%s quotes %q, which docs/templates/%s does not say",
				in.selector, in.family, in.quote, in.source)
		}
		if in.fact == "" || !strings.Contains(all.String(), "func "+in.pinnedBy+"(t *testing.T)") {
			t.Errorf("templateIntent %s/%s names no measured fact, or its pinning test %s does not exist",
				in.selector, in.family, in.pinnedBy)
		}
		if !model.usedIntents[i] {
			t.Errorf("templateIntent %s/%s is stale: no divergence needed it; remove it", in.selector, in.family)
		}
	}
}

// TestEveryPrecedenceQuotesItsTemplate checks each precedence's quote is in
// the template file it names, and that loser and winner are accepted folders.
func TestEveryPrecedenceQuotesItsTemplate(t *testing.T) {
	accepted, _ := acceptedTemplates(t)
	for _, ru := range templateReuses {
		b, err := os.ReadFile(filepath.Join(templatesDir, ru.source))
		if err != nil {
			t.Fatalf("reading %s: %v", ru.source, err)
		}
		if !strings.Contains(strings.Join(strings.Fields(string(b)), " "), strings.Join(strings.Fields(ru.quote), " ")) {
			t.Errorf("templateReuse of %s quotes %q, which docs/templates/%s does not say", ru.folder, ru.quote, ru.source)
		}
	}
	for _, p := range templatePrecedences {
		if !contains(accepted, p.loser) || !contains(accepted, p.winner) {
			t.Errorf("templatePrecedence %s -> %s names a folder that is not an accepted template", p.loser, p.winner)
		}
		b, err := os.ReadFile(filepath.Join(templatesDir, p.source))
		if err != nil {
			t.Fatalf("reading %s: %v", p.source, err)
		}
		text := strings.Join(strings.Fields(cssCommentMarkRe.ReplaceAllString(string(b), " ")), " ")
		if !strings.Contains(text, strings.Join(strings.Fields(p.quote), " ")) {
			t.Errorf("templatePrecedence %s -> %s quotes %q, which docs/templates/%s does not say",
				p.loser, p.winner, p.quote, p.source)
		}
	}
}

var cssCommentMarkRe = regexp.MustCompile(`/\*|\*/`)

// TestNoPrecedenceHasGoneStale fails on a precedence that took no rule out,
// or a reuse that reused none.
func TestNoPrecedenceHasGoneStale(t *testing.T) {
	model := buildDesign(t)
	for i, ru := range templateReuses {
		if !model.usedReuse[i] {
			t.Errorf("templateReuse of %s (%s) matched no rule; remove it", ru.folder, ru.selector)
		}
	}
	for i, p := range templatePrecedences {
		if !model.usedPrecedence[i] {
			t.Errorf("templatePrecedence %s -> %s (%s) matched no rule of %s; remove it",
				p.loser, p.winner, p.selector, p.loser)
		}
	}
}

// TestTheDesignGuardSeesAFlatStylesheet is parseFlatCSS's own claim, checked:
// the served stylesheets, the accepted templates and the inherited tables are
// flat rule lists plus at most one level of @media/@supports. parseFlatCSS
// finds a rule's body by scanning to the NEXT "}", so a nested rule would be
// silently misread rather than reported.
func TestTheDesignGuardSeesAFlatStylesheet(t *testing.T) {
	check := func(name, text string) {
		depth := 0
		for _, r := range cssCommentRe.ReplaceAllString(text, "") {
			switch r {
			case '{':
				depth++
				if depth > 2 {
					t.Errorf("%s nests a rule inside a rule (brace depth %d reached); parseFlatCSS "+
						"only descends one level, for @media/@supports", name, depth)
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
		paths, _ := filepath.Glob(filepath.Join(templatesDir, folder, "*.css"))
		paths = append(paths, filepath.Join(inheritedDir, folder+".css"))
		for _, p := range paths {
			b, err := os.ReadFile(p)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			check(p, string(b))
		}
	}
}

// TestTheDesignCoversWhatTheInventoryFound is the walk's floor: elements
// TOR-256 found diverging while no guard looked must be ones this guard
// compares, with the family that diverged, on an element a template draws.
func TestTheDesignCoversWhatTheInventoryFound(t *testing.T) {
	model := buildDesign(t)
	tokens := tokenValues(t)
	for _, want := range []struct{ folder, class, family string }{
		{"runtable-a1", "runs-title", "background"},       // TOR-238's plate demotion
		{"runtable-a1", "runs-title", "color"},            //
		{"runtable-a1", "run-progress-seg", "background"}, // inherited: the progress fill
		{"filedetail-plate", "reach-block", "background"}, // inherited: the reach blocks
		{"filedetail-plate", "file-regen-go", "background"},
		{"filelist-c", "picker-mark", "color"},
	} {
		root := templateMarkup(t, want.folder)
		found := false
		root.walk(func(e *domEl) {
			if found || !e.hasClass(want.class) {
				return
			}
			if r := resolveFamily(model.design, tokens, e, matchCtx{target: e}, want.family); r.ok && r.via == nil {
				found = true
			}
		})
		if !found {
			t.Errorf("no %s element %s draws has a design %s this guard compares; the markup, "+
				"a precedence or docs/templates/inherited has stopped covering it",
				want.class, want.folder, want.family)
		}
	}
}

// TestNoDesignRuleHidesInAMediaQuery closes the resting comparison's gap:
// conditional rules are skipped, so a divergence moved into `@media
// (min-width: 1px)` would read as "nothing declared". No conditional served
// rule may set a colour on an element a template draws.
func TestNoDesignRuleHidesInAMediaQuery(t *testing.T) {
	model := buildDesign(t)
	for _, folder := range model.folders {
		root := templateMarkup(t, folder)
		root.walk(func(e *domEl) {
			for _, r := range model.served {
				if r.atRule == "" || !r.sel.matches(e, matchCtx{target: e}) {
					continue
				}
				for _, d := range r.decls {
					if colourProps[d.prop] && len(colourTerms(d.value)) > 0 {
						t.Errorf("%s:%d sets %s: %q on %s (drawn by %s) inside %q - a colour "+
							"hidden in a conditional rule, where no resting comparison looks",
							r.file, r.line, d.prop, d.value, e.describe(), folder, r.atRule)
					}
				}
			}
		})
	}
}

// colourProps is used by the media-query floor.
var colourProps = map[string]bool{
	"color": true, "background": true, "background-color": true,
	"border": true, "border-color": true,
	"border-top": true, "border-right": true, "border-bottom": true, "border-left": true,
	"border-top-color": true, "border-right-color": true, "border-bottom-color": true, "border-left-color": true,
	"outline": true, "outline-color": true, "text-decoration-color": true, "caret-color": true,
	"fill": true, "stroke": true, "box-shadow": true, "text-shadow": true,
}
