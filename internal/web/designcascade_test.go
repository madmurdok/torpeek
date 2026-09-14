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
// A SMALL CASCADE, OVER THE TEMPLATES' OWN MARKUP (TOR-265).
//
// TOR-253 matched a template rule to a served rule by SELECTOR TEXT, and
// every way that went wrong was a way the served page reaches the same
// element with a different selector: a doubled preview-host ancestor dropped,
// `:not(:disabled)` added to beat intake.css on specificity, a `[data-known]`
// refinement where the template wrote the bare class, a shared
// `input[type="number"]` doing what the template wrote on the class, a
// `:checked:focus-visible` rule the template never wrote overriding the ring
// it did. Each of those was either a false failure somebody had to declare
// away or a real divergence the guard could not see.
//
// So the question is asked of ELEMENTS instead. Each accepted template's
// .dc.html is parsed into a DOM (the design's own markup, on torpeek's real
// classes); for every element it draws, in every state a design rule dresses,
// this file works out which design declaration wins and which served
// declaration wins - by matching selectors against that DOM and ordering the
// matches the way a browser does (specificity, then sheet order, then source
// order) - and designadherence_test.go compares the two.
//
// WHAT IT IS NOT: a browser. It matches the selectors torpeek's sheets and
// the templates actually use (type, #id, .class, [attr], [attr=value],
// :hover, :focus-visible, :focus, :active, :checked, :disabled, :empty,
// :not(), :is(), :where(), :has(), ::before/::after/::backdrop/::placeholder,
// and all four
// combinators) and reports any other pseudo-class rather than guessing at
// it (TestTheCascadeUnderstandsEverySelectorItIsGiven). It resolves
// inheritance only for the inherited properties it compares, walking the
// template's own parents. It does not lay anything out, so geometry stays
// with the rendered comparison (docs/acceptance/designguard/DESIGNGUARD.md).
// And it evaluates the SERVED sheets against the TEMPLATE's markup: a served
// selector that depends on markup only the served page has (`.run-row-group`
// around a row) does not match here, so a served value set only that way is
// read as unset - a loud false failure, never a silent pass.
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Selectors.
// ---------------------------------------------------------------------------

type selAttr struct{ name, op, value string } // op "" means presence

type selPseudo struct {
	name string       // without the colon: "hover", "not", "has", ...
	args []selComplex // for :not/:is/:where/:has
}

type selCompound struct {
	tag      string // "" or "*" for any
	id       string
	classes  []string
	attrs    []selAttr
	pseudos  []selPseudo
	pseudoEl string // "", "before", "after", "backdrop"
}

// selComplex is compounds joined by combinators, left to right. combs[i]
// joins compounds[i] and compounds[i+1]: ' ', '>', '+' or '~'. lead is the
// leading combinator of a relative selector inside :has(), 0 otherwise.
type selComplex struct {
	lead      byte
	compounds []selCompound
	combs     []byte
}

// knownPseudoClasses is every pseudo-class the matcher evaluates. Anything
// else is an unsupported selector, reported by name.
var knownPseudoClasses = map[string]bool{
	"hover": true, "focus-visible": true, "focus": true, "active": true, "focus-within": true,
	"checked": true, "disabled": true, "enabled": true, "empty": true, "root": true,
	"not": true, "is": true, "where": true, "has": true,
}

// statePseudoClasses are the ones that depend on what the user is doing, not
// on the markup - the states a context turns on.
var statePseudoClasses = []string{"hover", "focus-visible", "focus", "active"}

type selParser struct {
	s   string
	pos int
	err string
}

func parseSelector(s string) (selComplex, error) {
	p := &selParser{s: strings.TrimSpace(s)}
	c := p.complex(false)
	if p.err == "" && p.pos < len(p.s) {
		p.err = fmt.Sprintf("unexpected %q", p.s[p.pos:])
	}
	if p.err != "" {
		return selComplex{}, fmt.Errorf("selector %q: %s", s, p.err)
	}
	return c, nil
}

func (p *selParser) skipSpace() bool {
	start := p.pos
	for p.pos < len(p.s) && (p.s[p.pos] == ' ' || p.s[p.pos] == '\n' || p.s[p.pos] == '\t') {
		p.pos++
	}
	return p.pos > start
}

func (p *selParser) ident() string {
	start := p.pos
	for p.pos < len(p.s) && (isIdentByte(p.s[p.pos]) || p.s[p.pos] >= 0x80) {
		p.pos++
	}
	return p.s[start:p.pos]
}

// complex parses until the end of input, or a ',' / ')' at this level.
func (p *selParser) complex(relative bool) selComplex {
	var c selComplex
	p.skipSpace()
	if relative && p.pos < len(p.s) && strings.IndexByte(">+~", p.s[p.pos]) >= 0 {
		c.lead = p.s[p.pos]
		p.pos++
		p.skipSpace()
	}
	for p.err == "" {
		comp, ok := p.compound()
		if !ok {
			if p.err == "" {
				p.err = "expected a compound selector"
			}
			return c
		}
		c.compounds = append(c.compounds, comp)
		spaced := p.skipSpace()
		if p.pos >= len(p.s) || p.s[p.pos] == ',' || p.s[p.pos] == ')' {
			return c
		}
		comb := byte(' ')
		if strings.IndexByte(">+~", p.s[p.pos]) >= 0 {
			comb = p.s[p.pos]
			p.pos++
			p.skipSpace()
		} else if !spaced {
			p.err = fmt.Sprintf("unexpected %q", p.s[p.pos:])
			return c
		}
		c.combs = append(c.combs, comb)
	}
	return c
}

func (p *selParser) compound() (selCompound, bool) {
	var c selCompound
	any := false
	if p.pos < len(p.s) && p.s[p.pos] == '*' {
		c.tag = "*"
		p.pos++
		any = true
	} else if p.pos < len(p.s) && isIdentByte(p.s[p.pos]) {
		c.tag = strings.ToLower(p.ident())
		any = true
	}
	for p.pos < len(p.s) && p.err == "" {
		switch ch := p.s[p.pos]; ch {
		case '.':
			p.pos++
			c.classes = append(c.classes, p.ident())
		case '#':
			p.pos++
			c.id = p.ident()
		case '[':
			end := strings.IndexByte(p.s[p.pos:], ']')
			if end < 0 {
				p.err = "unclosed ["
				return c, false
			}
			body := p.s[p.pos+1 : p.pos+end]
			p.pos += end + 1
			a := selAttr{}
			if name, val, ok := strings.Cut(body, "="); ok {
				a.name, a.op = strings.TrimSpace(name), "="
				a.value = strings.Trim(strings.TrimSpace(val), `"'`)
			} else {
				a.name = strings.TrimSpace(body)
			}
			c.attrs = append(c.attrs, a)
		case ':':
			p.pos++
			if p.pos < len(p.s) && p.s[p.pos] == ':' {
				p.pos++
				c.pseudoEl = p.ident()
				any = true
				continue
			}
			ps := selPseudo{name: p.ident()}
			if p.pos < len(p.s) && p.s[p.pos] == '(' {
				p.pos++
				for p.err == "" {
					arg := p.complex(ps.name == "has")
					ps.args = append(ps.args, arg)
					p.skipSpace()
					if p.pos < len(p.s) && p.s[p.pos] == ',' {
						p.pos++
						continue
					}
					break
				}
				if p.pos >= len(p.s) || p.s[p.pos] != ')' {
					if p.err == "" {
						p.err = "unclosed ("
					}
					return c, false
				}
				p.pos++
			}
			c.pseudos = append(c.pseudos, ps)
		default:
			return c, any
		}
		any = true
	}
	return c, any
}

// unsupported names the first pseudo-class this matcher does not evaluate, or
// "" when it evaluates every part of the selector.
func (c selComplex) unsupported() string {
	for _, comp := range c.compounds {
		for _, ps := range comp.pseudos {
			if !knownPseudoClasses[ps.name] {
				return ":" + ps.name
			}
			for _, a := range ps.args {
				if u := a.unsupported(); u != "" {
					return u
				}
			}
		}
		if comp.pseudoEl != "" && comp.pseudoEl != "before" && comp.pseudoEl != "after" && comp.pseudoEl != "backdrop" && comp.pseudoEl != "placeholder" {
			return "::" + comp.pseudoEl
		}
	}
	return ""
}

// specificity is (ids, classes/attributes/pseudo-classes, types/pseudo-elements).
type specificity [3]int

func (a specificity) less(b specificity) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func (c selComplex) specificity() specificity {
	var s specificity
	for _, comp := range c.compounds {
		if comp.id != "" {
			s[0]++
		}
		s[1] += len(comp.classes) + len(comp.attrs)
		if comp.tag != "" && comp.tag != "*" {
			s[2]++
		}
		if comp.pseudoEl != "" {
			s[2]++
		}
		for _, ps := range comp.pseudos {
			switch ps.name {
			case "where":
			case "not", "is", "has":
				var max specificity
				for _, a := range ps.args {
					if as := a.specificity(); max.less(as) {
						max = as
					}
				}
				for i := range s {
					s[i] += max[i]
				}
			default:
				s[1]++
			}
		}
	}
	return s
}

// states is every state pseudo-class the selector names, anywhere in it.
func (c selComplex) states() []string {
	var out []string
	for _, comp := range c.compounds {
		for _, ps := range comp.pseudos {
			if contains(statePseudoClasses, ps.name) && !contains(out, ps.name) {
				out = append(out, ps.name)
			}
		}
	}
	return out
}

func (c selComplex) targetPseudoElement() string {
	if len(c.compounds) == 0 {
		return ""
	}
	return c.compounds[len(c.compounds)-1].pseudoEl
}

// ---------------------------------------------------------------------------
// The templates' markup.
// ---------------------------------------------------------------------------

type domEl struct {
	tag      string
	id       string
	classes  []string
	attrs    map[string]string
	parent   *domEl
	children []*domEl
	text     string // this element's own text, whitespace-trimmed
}

func (e *domEl) hasClass(c string) bool { return contains(e.classes, c) }

// describe is a short, readable name for an element in a failure message.
func (e *domEl) describe() string {
	var b strings.Builder
	b.WriteString(e.tag)
	for _, c := range e.classes {
		b.WriteString("." + c)
	}
	for _, k := range []string{"data-state", "data-known", "data-parked", "data-armed", "data-video",
		"data-detail", "data-tick", "data-expanded", "data-live", "data-absent", "data-zoom", "data-health", "type"} {
		if v, ok := e.attrs[k]; ok {
			fmt.Fprintf(&b, "[%s=%s]", k, v)
		}
	}
	for _, k := range []string{"checked", "disabled"} {
		if _, ok := e.attrs[k]; ok {
			b.WriteString(":" + k)
		}
	}
	return b.String()
}

func (e *domEl) walk(fn func(*domEl)) {
	fn(e)
	for _, k := range e.children {
		k.walk(fn)
	}
}

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

var htmlAttrRe = regexp.MustCompile(`([^\s"'>/=]+)(?:\s*=\s*("[^"]*"|'[^']*'|[^\s"'>]+))?`)

// parseMarkup reads HTML into a DOM under a synthetic root. It is a tokenizer
// with a stack, not an HTML5 parser: it respects quotes inside a tag (the
// compare card's image stand-ins carry `<svg .../>` inside a src="..."), skips
// comments, <script>/<style> bodies and the card's <helmet>, and closes an
// unclosed element when an ancestor closes.
func parseMarkup(text string) *domEl {
	root := &domEl{tag: "#root", attrs: map[string]string{}}
	cur := root
	var textBuf strings.Builder
	flushText := func() {
		if t := strings.TrimSpace(textBuf.String()); t != "" {
			if cur.text != "" {
				cur.text += " "
			}
			cur.text += t
		}
		textBuf.Reset()
	}
	i := 0
	for i < len(text) {
		if text[i] != '<' {
			textBuf.WriteByte(text[i])
			i++
			continue
		}
		if strings.HasPrefix(text[i:], "<!--") {
			end := strings.Index(text[i:], "-->")
			if end < 0 {
				break
			}
			i += end + 3
			continue
		}
		if strings.HasPrefix(text[i:], "<!") {
			end := strings.IndexByte(text[i:], '>')
			if end < 0 {
				break
			}
			i += end + 1
			continue
		}
		// Scan to the tag's closing '>', outside quotes.
		j := i + 1
		var quote byte
		for ; j < len(text); j++ {
			ch := text[j]
			if quote != 0 {
				if ch == quote {
					quote = 0
				}
				continue
			}
			if ch == '"' || ch == '\'' {
				quote = ch
			} else if ch == '>' {
				break
			}
		}
		if j >= len(text) {
			break
		}
		inner := text[i+1 : j]
		i = j + 1
		flushText()
		if strings.HasPrefix(inner, "/") {
			name := strings.ToLower(strings.TrimSpace(inner[1:]))
			for n := cur; n != root; n = n.parent {
				if n.tag == name {
					cur = n.parent
					break
				}
			}
			continue
		}
		selfClose := strings.HasSuffix(inner, "/")
		inner = strings.TrimSuffix(inner, "/")
		nameEnd := strings.IndexAny(inner, " \t\n")
		if nameEnd < 0 {
			nameEnd = len(inner)
		}
		el := &domEl{tag: strings.ToLower(inner[:nameEnd]), attrs: map[string]string{}, parent: cur}
		for _, m := range htmlAttrRe.FindAllStringSubmatch(inner[nameEnd:], -1) {
			v := m[2]
			if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') {
				v = v[1 : len(v)-1]
			}
			el.attrs[strings.ToLower(m[1])] = v
		}
		el.id = el.attrs["id"]
		el.classes = strings.Fields(el.attrs["class"])
		if el.tag == "script" || el.tag == "style" || el.tag == "helmet" {
			end := strings.Index(strings.ToLower(text[i:]), "</"+el.tag)
			if end < 0 {
				break
			}
			i += end
			if close := strings.IndexByte(text[i:], '>'); close >= 0 {
				i += close + 1
			}
			continue
		}
		cur.children = append(cur.children, el)
		if !selfClose && !voidElements[el.tag] {
			cur = el
		}
	}
	flushText()
	return root
}

// ---------------------------------------------------------------------------
// Matching.
// ---------------------------------------------------------------------------

// matchCtx is the situation an element is matched in: which state is on, on
// which element, and which pseudo-element is being styled.
type matchCtx struct {
	target   *domEl
	state    string // "", "hover", "focus-visible", "focus", "active"
	pseudoEl string
}

func (ctx matchCtx) stateOn(e *domEl, name string) bool {
	switch name {
	case "hover":
		// A pointer over an element is over every ancestor too.
		if ctx.state != "hover" {
			return false
		}
		for n := ctx.target; n != nil; n = n.parent {
			if n == e {
				return true
			}
		}
		return false
	case "focus-visible", "active":
		return ctx.state == name && e == ctx.target
	case "focus":
		return (ctx.state == "focus" || ctx.state == "focus-visible") && e == ctx.target
	case "focus-within":
		if ctx.state != "focus" && ctx.state != "focus-visible" {
			return false
		}
		for n := ctx.target; n != nil; n = n.parent {
			if n == e {
				return true
			}
		}
	}
	return false
}

// matches reports whether the selector matches element e in ctx. The target
// compound's pseudo-element must be the one ctx styles.
func (c selComplex) matches(e *domEl, ctx matchCtx) bool {
	if len(c.compounds) == 0 || c.targetPseudoElement() != ctx.pseudoEl {
		return false
	}
	return c.matchFrom(len(c.compounds)-1, e, ctx)
}

func (c selComplex) matchFrom(i int, e *domEl, ctx matchCtx) bool {
	if e == nil || e.tag == "#root" || !c.compounds[i].matchesEl(e, ctx) {
		return false
	}
	if i == 0 {
		return true
	}
	switch c.combs[i-1] {
	case '>':
		return c.matchFrom(i-1, e.parent, ctx)
	case ' ':
		for n := e.parent; n != nil; n = n.parent {
			if c.matchFrom(i-1, n, ctx) {
				return true
			}
		}
		return false
	case '+':
		return c.matchFrom(i-1, previousSibling(e), ctx)
	case '~':
		for n := previousSibling(e); n != nil; n = previousSibling(n) {
			if c.matchFrom(i-1, n, ctx) {
				return true
			}
		}
	}
	return false
}

func previousSibling(e *domEl) *domEl {
	if e.parent == nil {
		return nil
	}
	for i, k := range e.parent.children {
		if k == e {
			if i == 0 {
				return nil
			}
			return e.parent.children[i-1]
		}
	}
	return nil
}

func (comp selCompound) matchesEl(e *domEl, ctx matchCtx) bool {
	if comp.tag != "" && comp.tag != "*" && comp.tag != e.tag {
		return false
	}
	if comp.id != "" && comp.id != e.id {
		return false
	}
	for _, c := range comp.classes {
		if !e.hasClass(c) {
			return false
		}
	}
	for _, a := range comp.attrs {
		v, ok := e.attrs[a.name]
		if !ok || (a.op == "=" && v != a.value) {
			return false
		}
	}
	for _, ps := range comp.pseudos {
		if !ps.matchesEl(e, ctx) {
			return false
		}
	}
	return true
}

func (ps selPseudo) matchesEl(e *domEl, ctx matchCtx) bool {
	// The arguments of :not/:is/:where/:has describe elements, not
	// pseudo-elements: they are matched with no pseudo-element.
	plain := ctx
	plain.pseudoEl = ""
	switch ps.name {
	case "hover", "focus-visible", "focus", "active", "focus-within":
		return ctx.stateOn(e, ps.name)
	case "checked":
		_, ok := e.attrs["checked"]
		return ok
	case "disabled":
		_, ok := e.attrs["disabled"]
		return ok
	case "enabled":
		_, ok := e.attrs["disabled"]
		return !ok
	case "empty":
		return len(e.children) == 0 && e.text == ""
	case "root":
		return false
	case "not":
		for _, a := range ps.args {
			if a.matchFrom(len(a.compounds)-1, e, plain) {
				return false
			}
		}
		return true
	case "is", "where":
		for _, a := range ps.args {
			if a.matchFrom(len(a.compounds)-1, e, plain) {
				return true
			}
		}
		return false
	case "has":
		for _, a := range ps.args {
			if hasRelative(a, e, plain) {
				return true
			}
		}
		return false
	}
	return false
}

// hasRelative evaluates one :has() argument anchored at e.
func hasRelative(a selComplex, anchor *domEl, ctx matchCtx) bool {
	found := false
	var candidates []*domEl
	switch a.lead {
	case '>':
		candidates = anchor.children
	case '+', '~':
		if anchor.parent != nil {
			after := false
			for _, k := range anchor.parent.children {
				if after {
					candidates = append(candidates, k)
					if a.lead == '+' {
						break
					}
				}
				if k == anchor {
					after = true
				}
			}
		}
	default:
		for _, k := range anchor.children {
			k.walk(func(n *domEl) { candidates = append(candidates, n) })
		}
	}
	for _, cand := range candidates {
		// The relative selector's leftmost compound must sit where the lead
		// combinator says relative to the anchor; for a descendant lead any
		// candidate under the anchor qualifies, and the chain above the
		// rightmost compound must stay inside the anchor.
		if a.matchWithin(len(a.compounds)-1, cand, anchor, ctx) {
			found = true
			break
		}
	}
	return found
}

func (c selComplex) matchWithin(i int, e, anchor *domEl, ctx matchCtx) bool {
	if e == nil || e == anchor || !c.compounds[i].matchesEl(e, ctx) {
		return false
	}
	if i == 0 {
		switch c.lead {
		case '>':
			return e.parent == anchor
		case '+', '~':
			return e.parent == anchor.parent
		}
		for n := e.parent; n != nil; n = n.parent {
			if n == anchor {
				return true
			}
		}
		return false
	}
	switch c.combs[i-1] {
	case '>':
		return c.matchWithin(i-1, e.parent, anchor, ctx)
	case ' ':
		for n := e.parent; n != nil && n != anchor; n = n.parent {
			if c.matchWithin(i-1, n, anchor, ctx) {
				return true
			}
		}
	case '+':
		return c.matchWithin(i-1, previousSibling(e), anchor, ctx)
	case '~':
		for n := previousSibling(e); n != nil; n = previousSibling(n) {
			if c.matchWithin(i-1, n, anchor, ctx) {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Rules with their parsed selectors, and the cascade.
// ---------------------------------------------------------------------------

// cascadeRule is a designRule with its selector parsed and its place in the
// cascade: tier (inherited 0, template 1; served rules are all tier 0),
// order (sheet or folder index), and line.
type cascadeRule struct {
	designRule
	sel   selComplex
	spec  specificity
	tier  int
	order int
}

func (a cascadeRule) before(b cascadeRule) bool {
	if a.tier != b.tier {
		return a.tier < b.tier
	}
	if a.spec != b.spec {
		return a.spec.less(b.spec)
	}
	if a.order != b.order {
		return a.order < b.order
	}
	return a.line < b.line
}

// cascadeWinner returns the declaration that decides one property family for
// element e in ctx, over the given rules, and the rule it came from.
func cascadeWinner(rules []cascadeRule, e *domEl, ctx matchCtx, family string) (designDecl, cascadeRule, bool) {
	var best cascadeRule
	var bestDecl designDecl
	found := false
	for _, r := range rules {
		if r.atRule != "" {
			continue
		}
		var decl designDecl
		has := false
		for _, d := range r.decls {
			if contains(declaredFamilies(d.prop), family) {
				decl, has = d, true
			}
		}
		if !has || !r.sel.matches(e, ctx) {
			continue
		}
		if !found || !r.before(best) {
			best, bestDecl, found = r, decl, true
		}
	}
	return bestDecl, best, found
}

// compileRules parses each rule's selector; a selector this matcher cannot
// read is returned by name, and the rule is left out.
func compileRules(rules []designRule, tier, order int) (out []cascadeRule, unreadable map[string]string) {
	unreadable = map[string]string{}
	for _, r := range rules {
		sel, err := parseSelector(r.raw)
		if err != nil {
			unreadable[r.file+": "+r.raw] = err.Error()
			continue
		}
		if u := sel.unsupported(); u != "" {
			unreadable[r.file+": "+r.raw] = "uses " + u
			continue
		}
		out = append(out, cascadeRule{designRule: r, sel: sel, spec: sel.specificity(), tier: tier, order: order})
	}
	return out, unreadable
}

// templateMarkup parses one accepted template's .dc.html and applies the
// accepted readme's renames to it (see markupRenames).
func templateMarkup(t *testing.T, folder string) *domEl {
	t.Helper()
	dir := filepath.Join(templatesDir, folder)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".dc.html") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) != 1 {
		t.Fatalf("%s holds %d .dc.html files; the guard reads the one design card an accepted "+
			"template draws", dir, len(names))
	}
	b, err := os.ReadFile(filepath.Join(dir, names[0]))
	if err != nil {
		t.Fatalf("reading %s: %v", names[0], err)
	}
	root := parseMarkup(string(b))
	root.walk(func(e *domEl) {
		for i, c := range e.classes {
			for _, rn := range markupRenames {
				if c == rn.from {
					e.classes[i] = rn.to
				}
			}
		}
	})
	return root
}

// markupRename is a class the accepted readme renames on the way into the
// repo. The templates still draw the old name - they were drawn before the
// rename - so the guard reads their markup and their rules with the new one.
type markupRename struct {
	from, to, quote string
}

var markupRenames = []markupRename{
	{"lightbox-marks", "lightbox-plate", "`.lightbox-marks` → **`.lightbox-plate`**."},
}

// TestEveryRenameIsTheReadmesOwn checks each rename is stated by the accepted
// readme in those words, so the guard cannot quietly map one class onto
// another.
func TestEveryRenameIsTheReadmesOwn(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(templatesDir, "readme.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(b)), " ")
	for _, rn := range markupRenames {
		if !strings.Contains(text, rn.quote) {
			t.Errorf("markupRename %s -> %s quotes %q, which docs/templates/readme.md does not say",
				rn.from, rn.to, rn.quote)
		}
	}
}

// TestTheCascadeMatchesWhatABrowserWould pins the matcher on the cases this
// guard depends on, each one a way TOR-253's text matching went wrong.
func TestTheCascadeMatchesWhatABrowserWould(t *testing.T) {
	dom := parseMarkup(`<section class="runs"><div class="run-row" data-expanded="true">` +
		`<div class="run-cell run-cell-name"><span class="run-name">x</span></div>` +
		`<div class="run-cell run-cell-status"><span class="run-badge" data-state="running">r</span></div>` +
		`</div><label class="picker-file"><input type="checkbox" checked="{{ yes }}" disabled="{{ yes }}">` +
		`<img alt="" src="data:image/svg+xml;utf8,<svg width='1'/>"><span class="picker-name"></span></label></section>`)
	find := func(class string) *domEl {
		var got *domEl
		dom.walk(func(e *domEl) {
			if got == nil && (e.hasClass(class) || e.tag == class) {
				got = e
			}
		})
		if got == nil {
			t.Fatalf("the test markup has no %s", class)
		}
		return got
	}
	row, name, input := find("run-row"), find("run-name"), find("input")
	for _, c := range []struct {
		sel  string
		el   *domEl
		ctx  matchCtx
		want bool
	}{
		{".runs.runs .run-name", name, matchCtx{}, true},
		{".run-row:has(.run-badge[data-state=\"running\"])", row, matchCtx{}, true},
		{".run-row:where(:has(.run-badge[data-state=\"failed\"]))", row, matchCtx{}, false},
		{".run-row:hover", row, matchCtx{target: name, state: "hover"}, true},
		{".run-row:focus-visible", row, matchCtx{target: name, state: "focus-visible"}, false},
		{"input[type=\"checkbox\"]:checked:disabled", input, matchCtx{}, true},
		{"button:hover:not(:disabled)", input, matchCtx{target: input, state: "hover"}, false},
		{".picker-file > .picker-name:empty", find("picker-name"), matchCtx{}, true},
		{".run-name::before", name, matchCtx{pseudoEl: "before"}, true},
		{".run-name", name, matchCtx{pseudoEl: "before"}, false},
		{"img + .picker-name", find("picker-name"), matchCtx{}, true},
	} {
		sel, err := parseSelector(c.sel)
		if err != nil {
			t.Fatal(err)
		}
		if got := sel.matches(c.el, c.ctx); got != c.want {
			t.Errorf("%q on %s (state %q) = %v, want %v", c.sel, c.el.describe(), c.ctx.state, got, c.want)
		}
	}
	if find("picker-name").parent != find("picker-file") {
		t.Error("an attribute value holding <svg .../> broke the markup parser's nesting")
	}
	a, _ := parseSelector(".x:hover:not(:disabled)")
	b, _ := parseSelector("button:hover:not(:disabled)")
	if !b.specificity().less(a.specificity()) {
		t.Errorf("specificity: %v should outweigh %v", a.specificity(), b.specificity())
	}
}

// ---------------------------------------------------------------------------
// Font faces: which shipped face a weight selects.
// ---------------------------------------------------------------------------

// fontFace is one served @font-face: its family and weight range.
type fontFace struct {
	family   string
	min, max int
}

var (
	fontFaceRe   = regexp.MustCompile(`(?s)@font-face\s*\{([^}]*)\}`)
	faceFamilyRe = regexp.MustCompile(`font-family:\s*["']?([^"';]+)["']?\s*;`)
	faceWeightRe = regexp.MustCompile(`font-weight:\s*(\d+)(?:\s+(\d+))?\s*;`)
)

func servedFontFaces(t *testing.T) []fontFace {
	t.Helper()
	var out []fontFace
	for _, name := range stylesheetFiles {
		b, err := embedded.ReadFile("assets/" + name)
		if err != nil {
			t.Fatalf("reading the embedded %s: %v", name, err)
		}
		for _, m := range fontFaceRe.FindAllStringSubmatch(cssCommentRe.ReplaceAllString(string(b), ""), -1) {
			fam := faceFamilyRe.FindStringSubmatch(m[1])
			w := faceWeightRe.FindStringSubmatch(m[1])
			if fam == nil || w == nil {
				continue
			}
			f := fontFace{family: strings.ToLower(strings.TrimSpace(fam[1]))}
			fmt.Sscan(w[1], &f.min)
			f.max = f.min
			if w[2] != "" {
				fmt.Sscan(w[2], &f.max)
			}
			out = append(out, f)
		}
	}
	return out
}

func weightNumber(v string) (int, bool) {
	switch v {
	case "normal":
		return 400, true
	case "bold":
		return 700, true
	}
	var n int
	if _, err := fmt.Sscan(v, &n); err != nil || n < 1 || n > 1000 {
		return 0, false
	}
	return n, true
}

// selectFace is CSS Fonts 4's weight matching (section 5.2, step 4) over one
// family's faces: the weight of the face a desired weight renders with, and
// whether the browser would embolden it synthetically (a desired weight of
// 600 or more met by a face lighter than 600). ok is false when the family
// has no face at all - then nothing about the weight can be settled here.
func selectFace(faces []fontFace, family string, desired int) (weight int, synthetic, ok bool) {
	var ws []int
	for _, f := range faces {
		if f.family != family {
			continue
		}
		for w := f.min; w <= f.max; w += 100 {
			ws = append(ws, w)
		}
	}
	if len(ws) == 0 {
		return 0, false, false
	}
	sort.Ints(ws)
	pick := -1
	switch {
	case desired >= 400 && desired <= 500:
		for _, w := range ws {
			if w >= desired && w <= 500 {
				pick = w
				break
			}
		}
		if pick < 0 {
			for i := len(ws) - 1; i >= 0; i-- {
				if ws[i] < desired {
					pick = ws[i]
					break
				}
			}
		}
		if pick < 0 {
			for _, w := range ws {
				if w > 500 {
					pick = w
					break
				}
			}
		}
	case desired < 400:
		for i := len(ws) - 1; i >= 0; i-- {
			if ws[i] <= desired {
				pick = ws[i]
				break
			}
		}
		if pick < 0 {
			pick = ws[0]
		}
	default:
		for _, w := range ws {
			if w >= desired {
				pick = w
				break
			}
		}
		if pick < 0 {
			pick = ws[len(ws)-1]
		}
	}
	return pick, desired >= 600 && pick < 600, true
}
