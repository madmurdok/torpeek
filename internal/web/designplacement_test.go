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
// PLACEMENT (TOR-265 criterion 1). The accepted templates draw each element
// under a parent; the served page builds it under one too, and nothing
// compared the two. RunTableA1.dc.html puts .run-meta and .run-progress in
// .run-cell-name, under the torrent's name; run-table.js appended them to
// .run-cell-status under the badge from TOR-194 until TOR-257, through a
// release whose whole purpose was design adherence.
//
// THE TEMPLATE SIDE is the .dc.html markup, parsed (designcascade_test.go).
// An element's parent is its nearest ancestor that carries a class - the
// card's own inline-styled scaffolding carries none.
//
// THE SERVED SIDE is read statically, because there is no browser in make
// check and the served markup is built by JavaScript: index.html's static
// markup, the HTML strings the custom elements write through innerHTML
// (DETAIL, LIST, BODY), and the document.createElement / className / append
// calls that build rows. servedMarkup reads those into a graph of every
// parent each element CAN be given - all branches, not one run - so it answers
// "where can this be built", which is the question placement asks.
//
// WHAT IS TRANSPARENT on the served side, and stated: a node with no class
// (a DocumentFragment, a bare <div id="run-list">, a custom element's own
// tag), and a node whose classes no accepted template draws at all
// (.run-row-group, which exists for the grid and the accordion, not for the
// eye). Walking past those to the nearest template-drawn ancestor is what
// lets a served-only wrapper exist without failing, while a template element
// moved into a different template-drawn parent - through a wrapper or not -
// still fails.
//
// TWO DIRECTIONS, both required:
//
//	(i)  every element a template draws is built by the served page under a
//	     parent carrying the template parent's classes;
//	(ii) every place the served page builds an element a template draws is a
//	     parent some template draws it under.
//
// (i) alone would pass a bar left in the name cell and ALSO appended to the
// status cell; (ii) alone would pass a bar the served page stopped building.
//
// LIMITS. The JavaScript is read by pattern, not parsed; an append whose
// target or argument it cannot resolve produces no edge, and
// TestTheServedMarkupGraphResolvesEveryDrawnElement fails on any drawn class
// left without a parent, so a gap in the reading is loud. Placement is
// parent and class only - order among siblings and tag names are left to the
// rendered comparison (docs/acceptance/DESIGNGUARD.md).
// ---------------------------------------------------------------------------

type pnode struct {
	file    string
	tag     string
	classes []string // possible classes; a trailing "-" is a prefix of a class built at runtime
	id      string
	parents []*pnode
	frag    bool
}

func (n *pnode) describe() string {
	s := n.tag
	for _, c := range n.classes {
		s += "." + c
		if strings.HasSuffix(c, "-") {
			s += "*"
		}
	}
	return s + " (" + n.file + ")"
}

func (n *pnode) hasClass(c string) bool {
	for _, own := range n.classes {
		if own == c || (strings.HasSuffix(own, "-") && strings.HasPrefix(c, own)) {
			return true
		}
	}
	return false
}

func (n *pnode) addParent(p *pnode) {
	if p == nil || p == n {
		return
	}
	for _, q := range n.parents {
		if q == p {
			return
		}
	}
	n.parents = append(n.parents, p)
}

// ---------------------------------------------------------------------------
// Reading the served JavaScript.
// ---------------------------------------------------------------------------

// stripJS blanks comments, keeping strings, template literals and regular
// expression literals intact and every offset where it was.
func stripJS(src string) string {
	b := []byte(src)
	out := make([]byte, len(b))
	copy(out, b)
	blank := func(from, to int) {
		for k := from; k < to && k < len(out); k++ {
			if out[k] != '\n' {
				out[k] = ' '
			}
		}
	}
	lastSignificant := byte(0)
	for i := 0; i < len(b); i++ {
		ch := b[i]
		switch {
		case ch == '"' || ch == '\'' || ch == '`':
			j := i + 1
			for ; j < len(b) && b[j] != ch; j++ {
				if b[j] == '\\' {
					j++
				}
			}
			i = j
			lastSignificant = ch
		case ch == '/' && i+1 < len(b) && b[i+1] == '/':
			j := i
			for ; j < len(b) && b[j] != '\n'; j++ {
			}
			blank(i, j)
			i = j - 1
		case ch == '/' && i+1 < len(b) && b[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				blank(i, len(b))
				return string(out)
			}
			blank(i, i+2+end+2)
			i = i + 2 + end + 1
		case ch == '/' && (lastSignificant == 0 || strings.IndexByte("(,=:[!&|?{};+", lastSignificant) >= 0):
			j := i + 1
			inClass := false
			for ; j < len(b) && b[j] != '\n'; j++ {
				if b[j] == '\\' {
					j++
					continue
				}
				if b[j] == '[' {
					inClass = true
				} else if b[j] == ']' {
					inClass = false
				} else if b[j] == '/' && !inClass {
					break
				}
			}
			i = j
			lastSignificant = '/'
		case ch != ' ' && ch != '\n' && ch != '\t' && ch != '\r':
			lastSignificant = ch
		}
	}
	return string(out)
}

var jsStringRe = regexp.MustCompile("\"(?:[^\"\\\\]|\\\\.)*\"|'(?:[^'\\\\]|\\\\.)*'|`(?:[^`\\\\]|\\\\.)*`")

// jsStrings is the string literals in an expression, unquoted, with any
// template-literal ${...} interpolation removed.
func jsStrings(expr string) []string {
	var out []string
	for _, m := range jsStringRe.FindAllString(expr, -1) {
		s := m[1 : len(m)-1]
		s = regexp.MustCompile(`\$\{[^}]*\}`).ReplaceAllString(s, "")
		out = append(out, s)
	}
	return out
}

// balanced returns the text between the parenthesis at open and its match.
func balanced(src string, open int) (string, int) {
	depth := 0
	for i := open; i < len(src); i++ {
		switch src[i] {
		case '"', '\'', '`':
			q := src[i]
			for i++; i < len(src) && src[i] != q; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				return src[open+1 : i], i
			}
		}
	}
	return "", len(src)
}

// topLevelSplit splits an argument list on its top-level commas.
func topLevelSplit(args string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case '"', '\'', '`':
			q := args[i]
			for i++; i < len(args) && args[i] != q; i++ {
				if args[i] == '\\' {
					i++
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(args[start:i]))
				start = i + 1
			}
		}
	}
	if s := strings.TrimSpace(args[start:]); s != "" {
		out = append(out, s)
	}
	return out
}

type binding struct {
	name string
	pos  int
	node *pnode
}

type servedGraph struct {
	nodes      []*pnode
	tagNodes   map[string]*pnode // custom elements, one node per tag
	propAlias  map[string][]*pnode
	unreadKids []*pnode
	unread     []string // appends the reader could not resolve, for the floor
	// runtime is every class a module adds to an element it receives rather
	// than builds - accordion.js's `(mark || toggle).classList.add(
	// "disclosure-mark")` - which no static reading can attach to one node.
	runtime map[string]bool
}

func (g *servedGraph) node(file, tag string) *pnode {
	if strings.Contains(tag, "-") {
		if n, ok := g.tagNodes[tag]; ok {
			return n
		}
		n := &pnode{file: file, tag: tag}
		g.tagNodes[tag] = n
		g.nodes = append(g.nodes, n)
		return n
	}
	n := &pnode{file: file, tag: tag}
	g.nodes = append(g.nodes, n)
	return n
}

// addMarkup adds a parsed DOM's elements under parent and returns them.
func (g *servedGraph) addMarkup(file string, dom *domEl, parent *pnode) []*pnode {
	var added []*pnode
	var walk func(e *domEl, p *pnode)
	walk = func(e *domEl, p *pnode) {
		for _, k := range e.children {
			n := g.node(file, k.tag)
			n.classes = append(n.classes, k.classes...)
			n.id = k.id
			n.addParent(p)
			added = append(added, n)
			walk(k, n)
		}
	}
	walk(dom, parent)
	return added
}

var (
	jsDefineRe    = regexp.MustCompile(`customElements\.define\(\s*["']([a-z0-9-]+)["']`)
	jsConstStrRe  = regexp.MustCompile(`(?m)^const\s+([A-Z_][A-Z0-9_]*)\s*=\s*`)
	jsCreateRe    = regexp.MustCompile(`(?:(?:const|let|var)\s+)?([\w$.]+)\s*=\s*document\.createElement\(`)
	jsFragRe      = regexp.MustCompile(`(?:(?:const|let|var)\s+)?([\w$.]+)\s*=\s*document\.createDocumentFragment\(\)`)
	jsQueryRe     = regexp.MustCompile("(?:(?:const|let|var)\\s+)?([\\w$.]+)\\s*=\\s*[\\w$.]+\\.(querySelector|getElementById)\\(\\s*[\"'`]([^\"'`]+)[\"'`]\\s*\\)")
	jsClassNameRe = regexp.MustCompile(`([\w$.]+)\.className\s*=\s*([^;\n]+)`)
	jsClassAddRe  = regexp.MustCompile(`([\w$.]+)\.classList\.(?:add|toggle)\(\s*["']([^"']+)["']`)
	jsAppendRe    = regexp.MustCompile(`([\w$.]+)\.(append|appendChild|prepend|replaceChildren|insertBefore|before|after)\(`)
	jsInnerRe     = regexp.MustCompile(`([\w$.]+)\.innerHTML\s*=\s*`)
	jsAliasRe     = regexp.MustCompile(`(?:(?:const|let|var)\s+)?([\w$.]+)\s*=\s*([\w$.]+)\s*;`)
	jsPropRe      = regexp.MustCompile(`[{,\s](\w+)\s*:\s*([\w$]+)\s*[,}\n]`)
	jsShorthandRe = regexp.MustCompile(`(?m)^\s*(\w+),\s*$`)
	jsRuntimeRe   = regexp.MustCompile(`\)\.classList\.(?:add|toggle)\(\s*["']([^"']+)["']`)
	jsReturnRe    = regexp.MustCompile(`return\s+([\w$.]+)\s*;`)
)

// servedMarkup reads index.html and every served module into a graph.
func servedMarkup(t *testing.T) *servedGraph {
	t.Helper()
	g := &servedGraph{tagNodes: map[string]*pnode{}, propAlias: map[string][]*pnode{}, runtime: map[string]bool{}}
	idx, err := embedded.ReadFile("assets/index.html")
	if err != nil {
		t.Fatal(err)
	}
	indexNodes := g.addMarkup("index.html", parseMarkup(string(idx)), nil)

	entries, err := embedded.ReadDir("assets")
	if err != nil {
		t.Fatal(err)
	}
	type fileState struct {
		name     string
		src      string
		this     *pnode
		bindings []binding
		markup   []*pnode
	}
	var files []*fileState
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		b, err := embedded.ReadFile("assets/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		fs := &fileState{name: e.Name(), src: stripJS(string(b))}
		if m := jsDefineRe.FindStringSubmatch(fs.src); m != nil {
			fs.this = g.node(fs.name, m[1])
		}
		files = append(files, fs)
	}

	constText := func(fs *fileState, name string) (string, bool) {
		for _, m := range jsConstStrRe.FindAllStringSubmatchIndex(fs.src, -1) {
			if fs.src[m[2]:m[3]] != name {
				continue
			}
			end := strings.Index(fs.src[m[1]:], ";")
			if end < 0 {
				return "", false
			}
			return strings.Join(jsStrings(fs.src[m[1]:m[1]+end]), ""), true
		}
		return "", false
	}
	bind := func(fs *fileState, name string, pos int, n *pnode) {
		fs.bindings = append(fs.bindings, binding{name, pos, n})
	}

	// Pass 1: nodes, fragments, markup strings, classes.
	for _, fs := range files {
		for _, m := range jsCreateRe.FindAllStringSubmatchIndex(fs.src, -1) {
			args, _ := balanced(fs.src, m[1]-1)
			tags := jsStrings(args)
			if len(tags) == 0 {
				continue
			}
			n := g.node(fs.name, tags[0])
			bind(fs, fs.src[m[2]:m[3]], m[0], n)
		}
		for _, m := range jsFragRe.FindAllStringSubmatchIndex(fs.src, -1) {
			n := g.node(fs.name, "#fragment")
			n.frag = true
			bind(fs, fs.src[m[2]:m[3]], m[0], n)
		}
		for _, m := range jsInnerRe.FindAllStringSubmatchIndex(fs.src, -1) {
			end := strings.Index(fs.src[m[1]:], ";")
			if end < 0 {
				continue
			}
			expr := fs.src[m[1] : m[1]+end]
			var html strings.Builder
			for _, part := range strings.Split(expr, "+") {
				part = strings.TrimSpace(part)
				if s := jsStrings(part); len(s) > 0 {
					html.WriteString(strings.Join(s, ""))
				} else if txt, ok := constText(fs, part); ok {
					html.WriteString(txt)
				}
			}
			target := fs.src[m[2]:m[3]]
			var parent *pnode
			if target == "this" {
				parent = fs.this
			}
			added := g.addMarkup(fs.name, parseMarkup(html.String()), parent)
			fs.markup = append(fs.markup, added...)
			if parent == nil {
				// Attached in pass 2, once the target's binding is known.
				holder := &pnode{file: fs.name, tag: "#innerHTML:" + target, frag: true}
				for _, a := range added {
					if len(a.parents) == 0 {
						a.addParent(holder)
					}
				}
				bind(fs, "#innerHTML:"+target, m[0], holder)
			}
		}
	}
	resolveSelector := func(fs *fileState, sel string) *pnode {
		match := func(n *pnode) bool {
			if strings.HasPrefix(sel, "#") {
				return n.id == sel[1:]
			}
			parts := strings.Fields(sel)
			last := parts[len(parts)-1]
			for _, c := range strings.Split(strings.TrimPrefix(last, "."), ".") {
				if c != "" && !contains(n.classes, c) {
					return false
				}
			}
			return strings.HasPrefix(last, ".")
		}
		for _, n := range fs.markup {
			if match(n) {
				return n
			}
		}
		for _, n := range indexNodes {
			if match(n) {
				return n
			}
		}
		return nil
	}
	for _, fs := range files {
		for _, m := range jsQueryRe.FindAllStringSubmatchIndex(fs.src, -1) {
			if n := resolveSelector(fs, fs.src[m[6]:m[7]]); n != nil {
				bind(fs, fs.src[m[2]:m[3]], m[0], n)
			}
		}
	}

	var resolve func(fs *fileState, name string, pos int, depth int) []*pnode
	resolve = func(fs *fileState, name string, pos int, depth int) []*pnode {
		if depth > 6 {
			return nil
		}
		if name == "this" && fs.this != nil {
			return []*pnode{fs.this}
		}
		var best *binding
		for i := range fs.bindings {
			b := &fs.bindings[i]
			if b.name != name {
				continue
			}
			if b.pos <= pos && (best == nil || best.pos > pos || b.pos > best.pos) {
				best = b
			} else if best == nil || (best.pos > pos && b.pos < best.pos) {
				best = b
			}
		}
		if best != nil {
			return []*pnode{best.node}
		}
		if i := strings.LastIndex(name, "."); i >= 0 {
			if ns, ok := g.propAlias[name[i+1:]]; ok {
				return ns
			}
		}
		return nil
	}

	// Pass 2: aliases and object-literal properties, repeated so a chain of
	// assignments settles.
	for round := 0; round < 3; round++ {
		for _, fs := range files {
			for _, m := range jsAliasRe.FindAllStringSubmatchIndex(fs.src, -1) {
				lhs, rhs := fs.src[m[2]:m[3]], fs.src[m[4]:m[5]]
				if lhs == rhs {
					continue
				}
				for _, n := range resolve(fs, rhs, m[0], 0) {
					bind(fs, lhs, m[0], n)
				}
			}
			for _, m := range jsPropRe.FindAllStringSubmatchIndex(fs.src, -1) {
				for _, n := range resolve(fs, fs.src[m[4]:m[5]], m[0], 0) {
					g.propAlias[fs.src[m[2]:m[3]]] = appendUnique(g.propAlias[fs.src[m[2]:m[3]]], n)
				}
			}
			for _, m := range jsShorthandRe.FindAllStringSubmatchIndex(fs.src, -1) {
				id := fs.src[m[2]:m[3]]
				for _, n := range resolve(fs, id, m[0], 0) {
					g.propAlias[id] = appendUnique(g.propAlias[id], n)
				}
			}
		}
	}

	// Classes.
	for _, fs := range files {
		for _, m := range jsClassNameRe.FindAllStringSubmatchIndex(fs.src, -1) {
			var classes []string
			for _, s := range jsStrings(fs.src[m[4]:m[5]]) {
				if strings.HasSuffix(s, "-") && !strings.Contains(s, " ") {
					classes = append(classes, strings.TrimSpace(s))
					continue
				}
				for _, f := range strings.Fields(s) {
					classes = append(classes, f)
				}
				if strings.HasSuffix(s, "-") {
					// "thumb thumb-" + state: the last field is a prefix.
				}
			}
			for _, n := range resolve(fs, fs.src[m[2]:m[3]], m[0], 0) {
				for _, c := range classes {
					if !contains(n.classes, c) {
						n.classes = append(n.classes, c)
					}
				}
			}
		}
		for _, m := range jsRuntimeRe.FindAllStringSubmatch(fs.src, -1) {
			for _, c := range strings.Fields(m[1]) {
				g.runtime[c] = true
			}
		}
		for _, m := range jsClassAddRe.FindAllStringSubmatchIndex(fs.src, -1) {
			resolved := resolve(fs, fs.src[m[2]:m[3]], m[0], 0)
			if len(resolved) == 0 {
				for _, c := range strings.Fields(fs.src[m[4]:m[5]]) {
					g.runtime[c] = true
				}
			}
			for _, n := range resolved {
				for _, c := range strings.Fields(fs.src[m[4]:m[5]]) {
					if !contains(n.classes, c) {
						n.classes = append(n.classes, c)
					}
				}
			}
		}
	}

	// Returns of a named function or method, for `.map((x) => this.f(x))`.
	returnsOf := func(fs *fileState, fn string) []*pnode {
		re := regexp.MustCompile(`(?m)(?:function\s+` + regexp.QuoteMeta(fn) + `|^\s+` + regexp.QuoteMeta(fn) + `)\s*\([^)]*\)\s*\{`)
		loc := re.FindStringIndex(fs.src)
		if loc == nil {
			return nil
		}
		body, _ := balanced(fs.src, loc[1]-1)
		var out []*pnode
		for _, r := range jsReturnRe.FindAllStringSubmatchIndex(body, -1) {
			out = append(out, resolve(fs, body[r[2]:r[3]], loc[1]+r[0], 0)...)
		}
		return out
	}
	argNodes := func(fs *fileState, arg string, pos int) []*pnode {
		arg = strings.TrimPrefix(strings.TrimSpace(arg), "...")
		if len(jsStrings(arg)) > 0 && (arg[0] == '"' || arg[0] == '\'' || arg[0] == '`') {
			return nil
		}
		if regexp.MustCompile(`^[\w$.]+$`).MatchString(arg) {
			return resolve(fs, arg, pos, 0)
		}
		// X.map((v) => { ... return node; }) or X.map((v) => this.f(v)) or f(...)
		if i := strings.Index(arg, ".map("); i >= 0 {
			cb := arg[i+5:]
			if j := strings.Index(cb, "=>"); j >= 0 {
				body := strings.TrimSpace(cb[j+2:])
				if strings.HasPrefix(body, "{") {
					var out []*pnode
					for _, r := range jsReturnRe.FindAllStringSubmatch(body, -1) {
						at := strings.Index(fs.src[pos:], r[0])
						out = append(out, resolve(fs, r[1], pos+at, 0)...)
					}
					return out
				}
				if m := regexp.MustCompile(`^(?:this\.)?(\w+)\(`).FindStringSubmatch(body); m != nil {
					return returnsOf(fs, m[1])
				}
			}
		}
		if m := regexp.MustCompile(`^(?:this\.)?(\w+)\(`).FindStringSubmatch(arg); m != nil {
			return returnsOf(fs, m[1])
		}
		return nil
	}

	// Pass 3: appends.
	for _, fs := range files {
		for _, m := range jsAppendRe.FindAllStringSubmatchIndex(fs.src, -1) {
			target, method := fs.src[m[2]:m[3]], fs.src[m[4]:m[5]]
			args, _ := balanced(fs.src, m[1]-1)
			list := topLevelSplit(args)
			if len(list) == 0 {
				continue
			}
			if method == "insertBefore" || method == "before" || method == "after" || method == "appendChild" {
				list = list[:1]
			}
			parents := resolve(fs, target, m[0], 0)
			if method == "before" || method == "after" {
				var up []*pnode
				for _, p := range parents {
					up = append(up, p.parents...)
				}
				parents = up
			}
			for _, a := range list {
				kids := argNodes(fs, a, m[0])
				if len(parents) == 0 {
					for _, k := range kids {
						g.unreadKids = append(g.unreadKids, k)
						g.unread = append(g.unread, fmt.Sprintf("%s: %s.%s(...): no node for %q, so %s has no parent there",
							fs.name, target, method, target, k.describe()))
					}
				}
				for _, k := range kids {
					for _, p := range parents {
						k.addParent(p)
					}
				}
			}
		}
		// An innerHTML written into a bound node (this.body.innerHTML = BODY).
		for _, b := range fs.bindings {
			if !strings.HasPrefix(b.name, "#innerHTML:") {
				continue
			}
			for _, p := range resolve(fs, strings.TrimPrefix(b.name, "#innerHTML:"), b.pos, 0) {
				for _, n := range g.nodes {
					for i, q := range n.parents {
						if q == b.node {
							n.parents[i] = p
						}
					}
				}
			}
		}
	}
	return g
}

func appendUnique(list []*pnode, n *pnode) []*pnode {
	for _, x := range list {
		if x == n {
			return list
		}
	}
	return append(list, n)
}

// ---------------------------------------------------------------------------
// The comparison.
// ---------------------------------------------------------------------------

// placementScaffold is template markup that is the design CARD, not the
// design: an element the card draws only so the component has somewhere to
// stand in a standalone preview. Each entry quotes the card's own words for
// it, checked to be in that .dc.html. A scaffold element is neither compared
// nor counted as a parent.
type placementScaffold struct {
	folder, class, quote string
}

var placementScaffolds = []placementScaffold{
	// RunDetailB2 wraps the detail in a one-cell table. The served page puts
	// <run-detail> in the run table's own .run-detail-cell, under the grid.
	{"rundetail-b2", "run-table", "— без него у детали нет ни своего фона, ни рельса."},
}

type templatePlacement struct {
	folder  string
	el      *domEl
	classes []string
	parent  []string // nil at a component's root
}

// templatePlacements lists every classed element each accepted template
// draws, with its nearest classed ancestor.
func templatePlacements(t *testing.T) ([]templatePlacement, map[string]bool) {
	t.Helper()
	accepted, _ := acceptedTemplates(t)
	scaffold := map[string]bool{}
	for _, s := range placementScaffolds {
		scaffold[s.folder+" "+s.class] = true
	}
	var out []templatePlacement
	drawn := map[string]bool{}
	for _, folder := range accepted {
		root := templateMarkup(t, folder)
		isScaffold := func(e *domEl) bool {
			for _, c := range e.classes {
				if scaffold[folder+" "+c] {
					return true
				}
			}
			return false
		}
		root.walk(func(e *domEl) {
			if len(e.classes) == 0 || isScaffold(e) {
				return
			}
			p := templatePlacement{folder: folder, el: e, classes: e.classes}
			for a := e.parent; a != nil; a = a.parent {
				if len(a.classes) > 0 && !isScaffold(a) {
					p.parent = a.classes
					break
				}
			}
			for _, c := range e.classes {
				drawn[c] = true
			}
			out = append(out, p)
		})
	}
	return out, drawn
}

// drawnParents walks a served node's parents to the nearest ones carrying a
// class some template draws, through every transparent node.
func drawnParents(n *pnode, drawn map[string]bool) []*pnode {
	var out []*pnode
	seen := map[*pnode]bool{}
	var up func(p *pnode)
	up = func(p *pnode) {
		for _, q := range p.parents {
			if seen[q] {
				continue
			}
			seen[q] = true
			isDrawn := false
			for c := range drawn {
				if q.hasClass(c) {
					isDrawn = true
					break
				}
			}
			if isDrawn {
				out = append(out, q)
			} else {
				up(q)
			}
		}
	}
	up(n)
	return out
}

// builtClasses is a drawn element's classes minus the ones a shared module
// adds at runtime (servedGraph.runtime): those are on the element in the
// browser, but not on any node the reader can build.
func builtClasses(classes []string, runtime map[string]bool) []string {
	var out []string
	for _, c := range classes {
		if !runtime[c] {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return classes
	}
	return out
}

func hasAll(n *pnode, classes []string) bool {
	for _, c := range classes {
		if !n.hasClass(c) {
			return false
		}
	}
	return true
}

func placementViolations(t *testing.T) (missing, misplaced, extra []string) {
	t.Helper()
	placements, drawn := templatePlacements(t)
	g := servedMarkup(t)

	// (i) every drawn element is built under its template parent.
	seen := map[string]bool{}
	for _, p := range placements {
		key := p.folder + " " + strings.Join(p.classes, ".") + " < " + strings.Join(p.parent, ".")
		if seen[key] {
			continue
		}
		seen[key] = true
		var built []*pnode
		own := builtClasses(p.classes, g.runtime)
		for _, n := range g.nodes {
			if hasAll(n, own) {
				built = append(built, n)
			}
		}
		if len(built) == 0 {
			missing = append(missing, fmt.Sprintf("%s draws .%s, and the served page builds no element "+
				"with those classes", p.folder, strings.Join(p.classes, ".")))
			continue
		}
		if p.parent == nil {
			continue
		}
		ok := false
		var where []string
		for _, n := range built {
			for _, q := range drawnParents(n, drawn) {
				if hasAll(q, p.parent) {
					ok = true
				}
				where = append(where, q.describe())
			}
		}
		if !ok {
			sort.Strings(where)
			misplaced = append(misplaced, fmt.Sprintf("%s draws .%s under .%s; the served page builds it "+
				"under %s", p.folder, strings.Join(p.classes, "."), strings.Join(p.parent, "."), uniq(where)))
		}
	}

	// (ii) every served placement of a drawn element is one a template draws.
	for _, n := range g.nodes {
		var claims []templatePlacement
		for _, p := range placements {
			if hasAll(n, builtClasses(p.classes, g.runtime)) {
				claims = append(claims, p)
			}
		}
		if len(claims) == 0 {
			continue
		}
		for _, q := range drawnParents(n, drawn) {
			ok := false
			for _, p := range claims {
				if p.parent == nil || hasAll(q, p.parent) {
					ok = true
					break
				}
			}
			if !ok {
				var drawnUnder []string
				for _, p := range claims {
					drawnUnder = append(drawnUnder, "."+strings.Join(p.parent, ".")+" ("+p.folder+")")
				}
				extra = append(extra, fmt.Sprintf("the served page builds %s under %s, where no template "+
					"draws it - the templates draw it under %s", n.describe(), q.describe(), uniq(drawnUnder)))
			}
		}
	}
	return missing, misplaced, extra
}

func uniq(list []string) string {
	sort.Strings(list)
	var out []string
	for i, s := range list {
		if i == 0 || s != list[i-1] {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

// TestEveryDrawnElementIsBuiltWhereTheTemplateDrawsIt is criterion 1.
func TestEveryDrawnElementIsBuiltWhereTheTemplateDrawsIt(t *testing.T) {
	missing, misplaced, extra := placementViolations(t)
	for _, m := range missing {
		t.Errorf("%s. The accepted template is the specification (owner, 2026-09-14): build it", m)
	}
	for _, m := range misplaced {
		t.Errorf("%s. The accepted template is the specification: build it under the parent it draws", m)
	}
	for _, m := range extra {
		t.Errorf("%s", m)
	}
}

// TestTheServedMarkupGraphResolvesEveryDrawnElement is the reader's floor: an
// append it could not resolve is a placement it cannot check, and a served
// element of a drawn class with no parent at all is one it never saw built
// anywhere - both fail here instead of passing unseen.
func TestTheServedMarkupGraphResolvesEveryDrawnElement(t *testing.T) {
	_, drawn := templatePlacements(t)
	g := servedMarkup(t)
	for i, u := range g.unread {
		k := g.unreadKids[i]
		for c := range drawn {
			if k.hasClass(c) {
				t.Errorf("the served-markup reader could not resolve %s", u)
				break
			}
		}
	}
	for _, n := range g.nodes {
		if len(n.parents) > 0 || n.tag == "html" || strings.Contains(n.tag, "-") {
			continue
		}
		for c := range drawn {
			if n.hasClass(c) {
				t.Errorf("the served-markup reader found %s built with no parent; a drawn element "+
					"it cannot place is one placement is not checking", n.describe())
				break
			}
		}
	}
	// And the two nodes this criterion was written for must be read at all.
	for _, c := range []string{"run-progress", "run-meta"} {
		found := false
		for _, n := range g.nodes {
			if n.hasClass(c) && len(n.parents) > 0 {
				found = true
			}
		}
		if !found {
			t.Errorf("the served-markup reader no longer sees .%s built anywhere", c)
		}
	}
}

// TestEveryPlacementScaffoldIsTheCardsOwnWord checks each scaffold entry's
// quote is in its card.
func TestEveryPlacementScaffoldIsTheCardsOwnWord(t *testing.T) {
	for _, s := range placementScaffolds {
		paths, _ := filepath.Glob(filepath.Join(templatesDir, s.folder, "*.dc.html"))
		ok := false
		for _, p := range paths {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.Join(strings.Fields(string(b)), " "), s.quote) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("placementScaffold %s .%s quotes %q, which its card does not say", s.folder, s.class, s.quote)
		}
	}
}
