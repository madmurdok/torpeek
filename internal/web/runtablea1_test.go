package web

import (
	"regexp"
	"strings"
	"testing"
)

// TOR-231 folds in direction A1 (docs/templates/runtable-a1/): the plate
// header, the lit row separator, and heat on the live and failed rows. These
// tests are this patch's own guard, in the same spirit as
// TestTheNewTypeATokensAppearOnceAndThePatchScaffoldingIsGone (stylesheet_test.go)
// and TestTheCostStripIsDrawnFromTokensAndNoPatchScaffoldingSurvives
// (coststrip_test.go): tokens declared once, the patch's own doubled
// selectors gone, and the design decision the readme states - :has() over a
// new attribute - actually held to in the served stylesheet rather than
// merely intended.

// TestTheLiveRowIsMarkedByHasNotByAnAttribute is criterion 4's guard. The
// patch's own readme (docs/templates/runtable-a1/readme.md, "`:has()`
// instead of a new attribute") offers a data-state-on-.run-row fallback in
// case :has() is unacceptable for the browsers torpeek targets - it is
// acceptable (Chrome, Firefox, Edge and Safari have all shipped :has() since
// Firefox 121, December 2023) - so the fallback must not be carried alongside
// the real thing.
func TestTheLiveRowIsMarkedByHasNotByAnAttribute(t *testing.T) {
	css := stylesheet(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")

	for _, state := range []string{"running", "replaying", "failed"} {
		sel := `.run-badge[data-state="` + state + `"]`
		if !strings.Contains(live, sel) || !regexp.MustCompile(`\.run-row[\w:()-]*:has\(\.run-badge\[data-state="`+state+`"\]\)`).MatchString(live) {
			t.Errorf("no .run-row:has(%s) rule in the served stylesheet - the live/failed row "+
				"marking TOR-231 adds is supposed to read the badge already inside the row, not "+
				"a new attribute", sel)
		}
	}

	// THE FALLBACK ITSELF. Written on .run-row it would be
	// `.run-row[data-state="running"]` and so on - run-table.js's syncRow
	// already writes entry.rowEl.dataset.state (TOR-194, unrelated to this
	// patch and left alone), but nothing in the stylesheet may read it: :has()
	// was judged acceptable, so the fallback the readme offers is dropped
	// rather than carried alongside the real thing.
	if regexp.MustCompile(`\.run-row\[data-state=`).MatchString(live) {
		t.Error(`the served stylesheet has a .run-row[data-state=...] rule - that is the readme's ` +
			`own :has() fallback, offered only for a browser set where :has() is unacceptable. ` +
			`torpeek's targets all ship :has(), so the fallback must not be carried alongside it`)
	}
}

// TestRunTableA1TokensAppearOnceAndPatchScaffoldingIsGone is criterion 6's
// guard, and the same shape as TestTheNewTypeATokensAppearOnceAndThePatch
// ScaffoldingIsGone (stylesheet_test.go) and TestTheCostStripIsDrawnFrom
// TokensAndNoPatchScaffoldingSurvives (coststrip_test.go) applied to this
// patch: the new tokens declared exactly once, and the preview host's own
// doubled selector (.runs.runs, needed only to win the cascade in
// docs/templates/runtable-a1/'s own preview <head>) not shipped.
func TestRunTableA1TokensAppearOnceAndPatchScaffoldingIsGone(t *testing.T) {
	css := stylesheet(t)

	// --rule-lit is the handoff's own new token for this patch (--highlight
	// and --plate-ink are older, already-landed tokens this patch reuses
	// rather than redeclares - see TestTheNewTypeATokensAppearOnceAndThePatch
	// ScaffoldingIsGone for those). --ok-wash and --bad-wash are not in the
	// handoff's own token table at all - the patch file spent them as bare
	// rgba() literals, legal in a standalone patch but not once folded in
	// (TestEveryColourComesFromAToken forbids a colour literal outside :root,
	// and table.css is outside it), so they were promoted here instead.
	for _, tok := range []string{"--rule-lit", "--ok-wash", "--bad-wash"} {
		re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(tok) + `:`)
		if n := len(re.FindAllString(css, -1)); n != 1 {
			t.Errorf("%s is declared %d times in the served stylesheet, want exactly 1", tok, n)
		}
	}

	if strings.Contains(css, ".runs.runs") {
		t.Error("the served stylesheet still contains a doubled .runs.runs selector - that " +
			"exists only so docs/templates/runtable-a1/runtable-a1.css wins in the preview " +
			"host's own <head>, and inside table.css a single class is correct")
	}

	// --rule ITSELF MUST NOT MOVE. The handoff is explicit: the row separator
	// lights up as a NEW token, --rule-lit, and --rule keeps doing its quiet,
	// deliberately near-invisible job everywhere else on the page (under
	// panels, inside the detail). #1A2F38 is tokens.css's own value, unchanged
	// since before this patch landed.
	root := block(t, css, ":root {")
	if got := root["--rule"]; got != "#1A2F38" {
		t.Errorf("--rule is %q, want #1A2F38 unchanged - TOR-231 lights the ROW separator with a "+
			"new token (--rule-lit) and must not touch this one, which still separates panels "+
			"and the detail's own rows", got)
	}
}
