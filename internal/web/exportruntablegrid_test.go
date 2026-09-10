package web

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTheExportRunTableIsAGridNotATable guards TOR-218/TOR-234: RunTable.html
// and RunDetail.html under .design-sync/export still carried a <table>, a
// <tbody> and a hand-written colspan="10" long after TOR-215 turned the
// served page (index.html, run-table.js) into a CSS grid - .run-grid,
// .run-grid-head-row, .run-row-group, .run-row and a .run-detail-row/
// .run-detail-cell pair that spans by being a plain block, never by a count.
// Nothing regenerates these cards, so nothing forced them to keep up.
//
// It follows the walk coststrip_test.go's TestTheExportCarriesTheCostStrip
// and rundetailb2_test.go's TestTheExportCarriesTheRunsLedger already use:
// scan the whole export tree rather than name RunTable.html and RunDetail.html
// by hand, so a future card copied from an old one - or a new one that
// reaches for a <table> because that is what the old ones showed - is caught
// by the walk rather than by somebody remembering these two files specifically.
//
// IT COVERS THE BRIDGES TOO, and that was a deliberate widening. The walk was
// first written for .html alone, on the reasoning that TOR-234 owns the cards
// the sync renders as pictures and the .jsx bridges were a separate defect for
// a later ticket. That reasoning did not survive the next question: this sync
// UPLOADS the bridges, and a design that mounts <RunTable> through the React
// wrapper gets a <table> the grid stylesheet does not style - the same broken
// render, reached by the other door. Leaving a known-broken file in an upload
// because a ticket boundary said so would publish the defect knowingly. So the
// bridges were fixed in the same pass and the walk covers .jsx as well; the
// attribute differs (className, not class) and both spellings are checked.
//
// This is the fourth time an export .jsx has been the file nobody listed -
// TOR-227's rename missed one, TOR-229's ticket omitted RunDetail.html,
// TOR-230's walk found seven unmarked disclosures. TOR-236 exists to write
// that rule down.
// htmlComment matches an HTML comment, (?s) so it also spans the many
// multi-line ones these cards carry.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// jsComment matches a /* ... */ block, which is how a .jsx carries the same
// prose - both the file's leading banner and JSX's own {/* ... */} form, whose
// braces leave the inner block intact for this to find.
//
// Without it the walk is asymmetric in a way that would eventually get it
// deleted: a .html card may explain that it used to be a <table> and a .jsx
// bridge may not, so the first person to document the migration in a bridge
// gets a red build for writing a true sentence. Measured rather than assumed -
// adding "this used to be a <table> with a <tbody>" to RunTable.jsx's banner
// failed this test on both words before this was added.
var jsComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// tableEraTag catches the rest of the table-era markup vocabulary TOR-234's
// prose sweep found still describing the pre-TOR-215 table: <tr>, <th>,
// <thead> and <td>, none of which belongs in a page that is a CSS grid.
// Checked as a regexp with an explicit boundary (a space, `>` or `/` after
// "tr"/"th"/"td") rather than a bare substring, because a bare "<tr" would
// also match a hypothetical future "<track" tag and a bare "<th" would
// swallow "<thead" - neither collision exists in the tree today (checked by
// hand against every .html/.jsx file, post-strip), but the boundary costs
// nothing and keeps it that way. "<thead" has no such ambiguity and is
// checked as a plain substring, the same way "<tbody" already is above.
var tableEraTag = regexp.MustCompile(`<tr[ >/]|<th[ >]|<td[ >]`)

func TestTheExportRunTableIsAGridNotATable(t *testing.T) {
	const root = "../../.design-sync/export"

	scanned := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if ext := filepath.Ext(path); ext != ".html" && ext != ".jsx" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++
		// Comments stripped first: both cards discuss the old <table> at
		// length, in prose, to explain why the grid replaced it - exactly the
		// kind of history TOR-215/TOR-221's own banners in table.css keep.
		// Checking the raw bytes would flag that prose as if it were markup.
		page := htmlComment.ReplaceAllString(string(b), "")
		if filepath.Ext(path) == ".jsx" {
			page = jsComment.ReplaceAllString(page, "")
			page = regexp.MustCompile(`(?m)//[^\n]*`).ReplaceAllString(page, "")
		}

		// The exact defect TOR-218 recorded, all four gone from the served
		// page since TOR-215: a <table> wrapper, its <tbody>, a hand-written
		// colspan (no longer needed - the detail spans by being a block), and
		// the class the table used to carry. `class="run-table"` is checked
		// as the exact old class rather than a bare "run-table" substring,
		// which would also match .run-table-wrap - a wrapper name table.css
		// keeps on purpose (see that file's own header comment) - and the
		// <run-table> custom element tag, which is unrelated markup.
		for _, bad := range []string{
			"<table", "<tbody", "<thead", "colspan=", "rowspan=", "table-layout",
			`class="run-table"`, `className="run-table"`,
		} {
			if strings.Contains(page, bad) {
				t.Errorf("%s still contains %q - the served page has been a CSS grid "+
					"(.run-grid, .run-row-group, .run-row) since TOR-215, and this export "+
					"card is describing a <table> that index.html no longer ships", path, bad)
			}
		}
		if m := tableEraTag.FindString(page); m != "" {
			t.Errorf("%s still contains %q - the served page has been a CSS grid "+
				"(.run-grid, .run-row-group, .run-row) since TOR-215, and this export "+
				"card is describing a <table> that index.html no longer ships", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the design export: %v", err)
	}
	// The export ships seven .html cards today (RunTable, RunDetail, FileList,
	// FileDetail, FramePanel, CompareDialog, Accordion). A shorter count means
	// the walk broke - a wrong root, a missed extension - rather than that
	// cards moved, the same floor coststrip_test.go and rundetailb2_test.go's
	// own walks check for.
	if scanned < 7 {
		t.Fatalf("only scanned %d export .html file(s); expected at least 7 - "+
			"the walk may not be finding the cards it is meant to check", scanned)
	}
}
