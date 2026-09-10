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
// SCOPED TO .html. The two React bridges (RunTable.jsx, RunDetail.jsx) carry
// the identical stale <table id="run-table" className="run-table"> today too
// - found while writing this guard, not fixed by it: TOR-234 owns the two
// .html cards the sync actually renders as pictures, and the bridges are a
// pre-existing defect of their own, left for a follow-up ticket rather than
// smuggled into this one. Widening this walk to .jsx before that ticket lands
// would fail on a defect this test was not written to catch yet.
// htmlComment matches an HTML comment, (?s) so it also spans the many
// multi-line ones these cards carry.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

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
		if filepath.Ext(path) != ".html" {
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

		// The exact defect TOR-218 recorded, all four gone from the served
		// page since TOR-215: a <table> wrapper, its <tbody>, a hand-written
		// colspan (no longer needed - the detail spans by being a block), and
		// the class the table used to carry. `class="run-table"` is checked
		// as the exact old class rather than a bare "run-table" substring,
		// which would also match .run-table-wrap - a wrapper name table.css
		// keeps on purpose (see that file's own header comment) - and the
		// <run-table> custom element tag, which is unrelated markup.
		for _, bad := range []string{"<table", "<tbody", "colspan=", `class="run-table"`} {
			if strings.Contains(page, bad) {
				t.Errorf("%s still contains %q - the served page has been a CSS grid "+
					"(.run-grid, .run-row-group, .run-row) since TOR-215, and this export "+
					"card is describing a <table> that index.html no longer ships", path, bad)
			}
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
