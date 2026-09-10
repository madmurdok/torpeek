package web

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TOR-210's third copy of the load-order problem was styles.css's @import
// list (see TestExportStylesheetOrderMatchesThePage). .design-sync/NOTES.md
// carries a FOURTH list with the same shape: which .js modules each
// component directory needs derived beside its .jsx - the element's own
// module plus that module's transitive import closure, because the .jsx
// imports the element and the element imports its siblings. That list is
// prose, hand-written from reading the six element modules once, and nothing
// checked it against the modules' own import statements since.
//
// It had already drifted. TOR-226 gave run-table.js, run-detail.js and
// file-detail.js a new import - `import { Accordion } from "./accordion.js"`,
// for the disclosure each of them now wraps - and NOTES.md's list was never
// updated: it still named only state.js (and, for RunDetail, file-list.js
// and file-detail.js) as what those three components need derived. A design
// built from that list would be missing accordion.js under RunTable/,
// RunDetail/ and FileList/ - a class the bridge imports and cannot run
// without - and nothing in this repo would have said so, the same way
// nothing said so for styles.css before TestExportStylesheetOrderMatchesThePage.
//
// So the decision recorded here (and in NOTES.md) is: TEST it, the same way
// as the other three copies, rather than leave a fourth hand-maintained list
// to rot the same way. derivedComponentModules below is checked against the
// real import statements in internal/web/assets/*.js - the modules' own
// source, read through the embedded FS they are actually served from - and
// this test already once caught the accordion.js gap it now enforces against
// (see the commit that added it: the list below did not include accordion.js
// until this test, run against the pre-fix list, failed and named it).
var derivedComponentModules = []struct {
	// component is the export/components/.../<component> directory name.
	component string
	// entry is the element module the component's .jsx imports directly.
	entry string
	// modules is the full set this test asserts equals entry's transitive
	// import closure: entry itself, plus every relative .js import reachable
	// from it. Order does not matter - unlike the stylesheet lists, nothing
	// here is a cascade, so this is a completeness check, not an order one.
	modules []string
}{
	{"RunTable", "run-table.js", []string{"run-table.js", "state.js", "accordion.js"}},
	{"RunDetail", "run-detail.js", []string{"run-detail.js", "state.js", "file-list.js", "accordion.js", "file-detail.js"}},
	{"FileList", "file-list.js", []string{"file-list.js", "state.js", "file-detail.js", "accordion.js"}},
	{"FileDetail", "file-detail.js", []string{"file-detail.js", "accordion.js", "state.js"}},
	{"CompareDialog", "compare-dialog.js", []string{"compare-dialog.js", "state.js"}},
	{"FramePanel", "frame-panel.js", []string{"frame-panel.js"}},
}

// relativeJSImport matches a relative .js import specifier in either form
// the served modules use: the multi-line `import { ... } from "./x.js"`
// named form (this matches the trailing `from "./x.js"` line) and the bare
// side-effect `import "./x.js"` form file-list.js and run-detail.js and
// app.js all use to pull in a sibling element with no named binding.
var relativeJSImport = regexp.MustCompile(`(?:from|import)\s+"(\./[^"]+\.js)"`)

// transitiveJSImportClosure returns entry plus the name (base, no "./") of
// every module reachable from it by following relativeJSImport specifiers,
// read from the embedded assets - the same tree internal/web actually
// serves, so this cannot drift from what ships the way a second, hand-copied
// list could.
func transitiveJSImportClosure(t *testing.T, entry string) map[string]bool {
	t.Helper()
	seen := map[string]bool{entry: true}
	queue := []string{entry}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		src, err := embedded.ReadFile("assets/" + name)
		if err != nil {
			t.Fatalf("reading assets/%s (reached while walking imports from an "+
				"entry module): %v", name, err)
		}
		for _, m := range relativeJSImport.FindAllStringSubmatch(string(src), -1) {
			imported := strings.TrimPrefix(m[1], "./")
			if !seen[imported] {
				seen[imported] = true
				queue = append(queue, imported)
			}
		}
	}
	return seen
}

// TestDerivedComponentModulesMatchTheirOwnImports holds derivedComponentModules
// - NOTES.md's per-component list, copied into Go so it can be checked
// rather than trusted - to what each entry module's own import statements
// say it needs. A component whose closure gained or lost a module and whose
// documented list did not follow fails here, naming the component and the
// exact modules that differ, instead of shipping a design that is missing a
// class its own bridge imports.
func TestDerivedComponentModulesMatchTheirOwnImports(t *testing.T) {
	for _, c := range derivedComponentModules {
		t.Run(c.component, func(t *testing.T) {
			closure := transitiveJSImportClosure(t, c.entry)

			documented := make(map[string]bool, len(c.modules))
			for _, m := range c.modules {
				documented[m] = true
			}

			var missingFromDocs []string // imported for real, NOTES.md doesn't list it
			for m := range closure {
				if !documented[m] {
					missingFromDocs = append(missingFromDocs, m)
				}
			}
			var staleInDocs []string // NOTES.md lists it, nothing imports it any more
			for _, m := range c.modules {
				if !closure[m] {
					staleInDocs = append(staleInDocs, m)
				}
			}
			sort.Strings(missingFromDocs)
			sort.Strings(staleInDocs)

			if len(missingFromDocs) > 0 {
				t.Errorf("%s's entry module %s imports %v (transitively) that "+
					"derivedComponentModules/.design-sync/NOTES.md do not list for "+
					"%s; a design built from the documented list would be missing "+
					"these modules under components/.../%s/ - the exact way "+
					"accordion.js went missing after TOR-226", c.component, c.entry,
					missingFromDocs, c.component, c.component)
			}
			if len(staleInDocs) > 0 {
				t.Errorf("%s lists %v in derivedComponentModules/.design-sync/NOTES.md "+
					"but %s no longer imports them (directly or transitively); "+
					"harmless to ship but worth trimming so the list keeps describing "+
					"the real graph", c.component, staleInDocs, c.entry)
			}
		})
	}
}
