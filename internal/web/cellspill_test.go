package web

import (
	"regexp"
	"strconv"
	"testing"
)

// TOR-267: a cell wider than its own column used to paint straight into the
// next one - "402.3 KB/s18.6 KB/s", the down and up rate cells run together,
// seen both on this rig and on runtable-a1's own rendered card ("61.8
// MB/s60.0 KB/s"). --run-tracks stays a set of BARE LENGTHS on purpose
// (TOR-214/TOR-215: only a bare length lets a drag make a column narrower
// than its own content), so the header always showed where a column's
// border was, but a DATA cell had nothing stopping its content from
// overflowing that same border - .run-cell-metric had white-space: nowrap
// (stops wrapping) and nothing else, no overflow: hidden at all.
//
// Measured on the fixture rig (docs/acceptance/FIXTUREUI.md), live, in a
// real .run-row: at the pre-fix 3.4rem default, "999.9 MB/s" - up to three
// digits before the decimal is the realistic worst case this column ever
// carries - painted 13px past its own cell's right edge into the upload
// column (scrollWidth 67px against a 54px clientWidth, computed overflow-x:
// visible). After widening the two rate tokens to 5.3rem AND adding the
// clip below, the same value measured 0px of paint-outside at the default
// width and at the drag-minimum 44px (run-table.js's COLUMN_MIN_WIDTH)
// alike - screenshots and the exact numbers are this ticket's own
// completion notes.
//
// THE OWNER'S OWN CHOICE, 2026-09-14, asked defaults wide enough vs.
// clip-with-ellipsis vs. both: "Шире + обрезать «…» (рекомендую)" - both,
// which is why this file guards two independent things rather than one:
// widened defaults (TestTheRateColumnsDefaultFitsARealisticValue) AND a
// clip that holds regardless of width, including a width no default was
// ever wide enough for in the first place, like a drag to the minimum
// (TestMetricCellsClipRatherThanSpillIntoTheNextColumn). Removing either one
// reddens its own test without touching the other - this is not one fact
// asserted twice.

// clippingSelectors is every selector this ticket put overflow: hidden;
// text-overflow: ellipsis on, and why each one needs its own: .run-cell-
// metric is the cell peers/seeds/both rates/availability/queue all share
// (run-table.js's className, "run-cell run-cell-metric run-cell-<key>"), so
// it is what stops a bare number - or a narrowed column, on any of the six -
// from bleeding into the next cell. The two -value spans
// (.run-cell-availability-value, .run-cell-queue-value) are separate block
// boxes NESTED inside a .run-cell-metric cell - a parent's text-overflow
// does not reach into a descendant's own line box, only its overflow:hidden
// clips it (hard, with no "…") - so each needs the same three declarations
// on itself to ellipsize rather than merely clip; their sibling -meta lines
// already had this (TOR-139/TOR-257), which is what made the gap on the
// -value lines visible by comparison.
var clippingSelectors = []string{
	".run-cell-metric {",
	".run-cell-availability-value {",
	".run-cell-queue-value {",
}

// TestMetricCellsClipRatherThanSpillIntoTheNextColumn is TOR-267's criterion
// 3/4 guard: every cell a live column's figure can land in must clip its own
// overflow rather than paint over its neighbour, at ANY width a drag can set
// - not just the widened defaults, which is why this checks the declarations
// rather than one measured pixel count. Removing table.css's overflow:
// hidden (or its text-overflow: ellipsis, which does nothing without it) from
// any of clippingSelectors is exactly "a cell's overflow allowed back", and
// reddens this test.
func TestMetricCellsClipRatherThanSpillIntoTheNextColumn(t *testing.T) {
	css := stylesheet(t)
	for _, sel := range clippingSelectors {
		decls := block(t, css, sel)
		if decls["white-space"] != "nowrap" {
			t.Errorf("%s white-space is %q, want \"nowrap\" - without it the content wraps to a "+
				"second line instead of overflowing on one, and text-overflow: ellipsis never "+
				"triggers at all (the CSS spec requires nowrap for it to apply)", sel, decls["white-space"])
		}
		if decls["overflow"] != "hidden" {
			t.Errorf("%s overflow is %q, want \"hidden\" - THIS is the one declaration that actually "+
				"stops content from painting past this cell's own box into its neighbour's; "+
				"text-overflow: ellipsis alone only decides what the clipped edge looks like, it does "+
				"not clip anything by itself. Removing this is TOR-267's own bug, back", sel, decls["overflow"])
		}
		if decls["text-overflow"] != "ellipsis" {
			t.Errorf("%s text-overflow is %q, want \"ellipsis\" - the owner's own choice, 2026-09-14: "+
				"\"Шире + обрезать «…» (рекомендую)\" - a narrowed column clips WITH an ellipsis, not a "+
				"hard, silent cut; the full value is still one hover away (every cell this rule dresses "+
				"already carries its own `title`, set in run-table.js: rateCellTitle, peersCellTitle, "+
				"seedsCellTitle, availabilityCellTitle, queueCellTitle)", sel, decls["text-overflow"])
		}
	}
}

// remToken reads a bare "N.NNrem" custom-property value declared on :root
// and returns N.NN. Not theme_test.go's block()+declRe here on purpose:
// declRe's property pattern is `[a-z-]+(?:-[a-z0-9-]+)*`, which has no `_` in
// either character class, so it never matches a property name that contains
// one - and two of the tokens this test reads do (--col-w-download_bps,
// --col-w-upload_bps, named after the API fields they carry). block() itself
// still found the :root rule's TEXT correctly; it was the per-declaration
// regex inside it silently dropping these two rather than the rule lookup
// failing, confirmed by running this test unfixed: it failed with "declares
// no --col-w-download_bps" even though the token is right there in
// tokens.css. A dedicated regex anchored on the literal token name sidesteps
// that gap rather than widening a shared one two tests down this file use for
// plenty of properties that never have this character in them.
func remToken(t *testing.T, css, name string) float64 {
	t.Helper()
	re := regexp.MustCompile(regexp.QuoteMeta(name) + `:\s*([0-9.]+)rem;`)
	m := re.FindStringSubmatch(css)
	if m == nil {
		t.Fatalf("no %q declaration found (as a bare rem length) anywhere in the served stylesheet - "+
			"TOR-214/TOR-215: --col-w-* must stay a bare length, never minmax/auto/min-content, or a "+
			"drag can no longer make the column narrower than its own content", name)
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatalf("%s: %q not parseable as a rem number: %v", name, m[1], err)
	}
	return n
}

// TestTheRateColumnsDefaultFitsARealisticValue is TOR-267's criterion 1/2
// guard on the OTHER half of the owner's choice: the default width itself,
// independent of the clip above. 4.49rem is the measured floor - a Range
// over the text node of "999.9 MB/s" in a real .run-cell-down on the fixture
// rig (Torpeek Tech Mono, .72rem, confirmed loaded via document.fonts) is
// 62.21875px; table.css's own .3rem/.3rem horizontal cell padding
// (box-sizing: border-box) adds 4.8px a side, so 71.81875px (4.4886...rem)
// is the least this column can be and still show that value with no
// clipping AT ALL. Below that floor, the widened-defaults half of the
// owner's "both" is gone even though the clip above still holds - a real
// regression this test catches that the clip test above cannot, since a
// clipped "999.9 M…" is not the same as painting the whole value.
//
// "999.9 MB/s" IS THE OWNER'S OWN WORST CASE, not this ticket's pick -
// quoted in this ticket's own brief as what the rig measured. state.js's
// bytesLabel can, by construction, round a value just under a unit's 1024
// threshold up to a fourth integer digit ("1024.0 MB/s" via toFixed(1)
// rounding 1023.95+) - a real but separate rounding question this test does
// not chase, since the owner's brief fixed the target value this default is
// measured against rather than leaving it for this test to redecide.
func TestTheRateColumnsDefaultFitsARealisticValue(t *testing.T) {
	css := stylesheet(t)
	const floor = 4.4886 // rem; see the doc comment above for the measurement
	for _, name := range []string{"--col-w-download_bps", "--col-w-upload_bps"} {
		got := remToken(t, css, name)
		if got < floor {
			t.Errorf("%s is %vrem, want at least %vrem - below that, \"999.9 MB/s\" (the owner's own "+
				"worst case, this ticket's brief) no longer fits this column at its default width at "+
				"all, which is half of the owner's own choice, 2026-09-14: \"Шире + обрезать «…» "+
				"(рекомендую)\" - wide enough for the real value, AND a narrower drag clips", name, got, floor)
		}
	}
}
