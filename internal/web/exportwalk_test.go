package web

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TOR-236 pulled this walk out of four guards that had each grown it on
// their own: coststrip_test.go's TestTheExportCarriesTheCostStrip,
// exportruntablegrid_test.go's TestTheExportRunTableIsAGridNotATable,
// filedetailplate_test.go's TestTheExportDrawsAChevronOnEveryDisclosureItNames
// and rundetailb2_test.go's TestTheExportCarriesTheRunsLedger. All four need
// the same three things - every .html card and .jsx bridge under
// .design-sync/export, read with its comments stripped, and told whether its
// markup is keyed by class or className - and had begun to diverge on how
// they got them: only exportruntablegrid_test.go was stripping comments
// before this file existed, on a lesson the other three had not yet been
// taught the hard way (see jsComment's own doc below). That file's header
// already warned the asymmetry "would eventually get it deleted" - this is
// that, rather than four copies drifting until one of the other three breaks
// on a true sentence the way the fourth already did once.
//
// What did NOT move here is the assertion - each of the four still decides
// for itself what a carrier file has to contain and still fails with its own
// message naming its own path. A shared walk that also centralised the
// assertions would fail as "the export walk" rather than as "the run table
// grid" or "the runs ledger", which is a worse error to read at 2am than four
// small tests that each say what broke.
//
// Restricting the walk to .html/.jsx and adding comment-stripping to the two
// guards that previously had neither was checked to be behaviour-preserving,
// not assumed: nothing any of the four guards looks for today - picker-head,
// picker-total, run-again and its parts, disclosure-mark, the chevron parts -
// appears in attribute form (`class="..."`) inside a comment anywhere in the
// export tree, and the one prose comment that mentions a class name at all
// (Accordion.jsx's ".picker-open is a triangle-sized button...") uses the dot
// form, which none of the four guards' patterns match either way.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// jsComment matches a /* ... */ block, which is how a .jsx carries the same
// prose - both the file's leading banner and JSX's own {/* ... */} form,
// whose braces leave the inner block intact for this to find.
//
// Without stripping this, a .html card may explain that it used to be a
// <table> while a .jsx bridge may not, so the first person to document that
// history in a bridge gets a red build for writing a true sentence -
// measured, not assumed, by TOR-234 adding exactly that sentence to
// RunTable.jsx's banner and watching TestTheExportRunTableIsAGridNotATable
// fail on it before this regexp stripped it.
var jsComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// jsLineComment matches a `//` line comment, the other form a .jsx carries.
var jsLineComment = regexp.MustCompile(`(?m)//[^\n]*`)

// walkExportMarkup walks .design-sync/export for every .html card and .jsx
// bridge, and calls fn once per file with its path, the attribute name that
// file's markup uses for a class (class for .html, className for .jsx), and
// its contents with comments stripped - HTML comments always, and a .jsx's
// own two JS comment forms on top of that. fn does whatever assertion its
// caller needs and reports its own failures; this only finds the files and
// gets them into a shape every caller was already putting them in by hand.
//
// Returns how many files it walked, which is each caller's own floor check
// against a broken walk (a wrong root, a missed extension) rather than
// against markup that genuinely moved - the same reasoning
// TestTheExportRunTableIsAGridNotATable's own floor already used before this
// was extracted.
func walkExportMarkup(t *testing.T, fn func(path, attr, page string)) int {
	t.Helper()
	const root = "../../.design-sync/export"

	scanned := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := filepath.Ext(path)
		if ext != ".html" && ext != ".jsx" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++

		page := htmlComment.ReplaceAllString(string(b), "")
		attr := "class"
		if ext == ".jsx" {
			attr = "className"
			page = jsComment.ReplaceAllString(page, "")
			page = jsLineComment.ReplaceAllString(page, "")
		}
		fn(path, attr, page)
		return nil
	})
	if err != nil {
		t.Fatalf("walking the design export: %v", err)
	}
	return scanned
}
