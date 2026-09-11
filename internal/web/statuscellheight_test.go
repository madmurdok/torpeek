package web

import (
	"regexp"
	"strings"
	"testing"
)

// TOR-246: a row waiting for metadata grew taller than every other row
// (TOR-248 put a second, often-wrapped line under the STATUS badge for as
// long as either startup phase lasts), and the badge stopped sharing a line
// with the name beside it once that happened. The owner's own decision
// (this ticket's handoff) rejected every option that would have kept row
// heights equal - a variable-height row is accepted - which is why
// criterion 1 (equal row heights) is VOID for this ticket and not guarded
// here: guarding it would fail the design the owner chose. What these tests
// guard instead is criterion 5 read the way the handoff re-reads it - the
// ALIGNMENT the badge and the name must keep, at any row height - plus
// criterion 4 (the dead max-width guard) and the shape of the smoothing this
// ticket adds.

// TestBadgeAndNameNeverCenterAgainstARowTheyDoNotDefine is criterion 5's
// guard, re-read for TOR-246: the status cell and the name cell must both
// sit at the row's own top edge (align-self: start) rather than centering
// inside .run-row's align-items: center - a cell that is the tallest in its
// row cannot be centered any further inside itself, so its first line (the
// badge) pins to the row's top regardless of align-items, while a shorter
// cell keeps being centered into whatever the row's height happens to be
// and drifts away from it. Measured on a real build (this ticket's own
// handoff and completion notes carry the numbers): with the align-self rule
// in place, badge and name shared the same offset from the row's top edge
// (0px apart) at every meta length tried, from none at all to the
// pre-existing worst-case stall sentence; without it, the gap opened to
// 14.13px on the very first non-empty line and grew to 21.56px at that
// worst case.
func TestBadgeAndNameNeverCenterAgainstARowTheyDoNotDefine(t *testing.T) {
	css := stylesheet(t)

	decls := block(t, css, ".run-cell-name,\n.run-cell-status {")
	if got := decls["align-self"]; got != "start" {
		t.Errorf(".run-cell-name/.run-cell-status align-self is %q, want \"start\" - "+
			"without it, .run-row's own align-items: center (below) centers each of these "+
			"two cells independently inside whatever height the row ends up at, and only the "+
			"one that happens to define that height (the status cell, once its meta line grows "+
			"past the other cells' own content) stays pinned to the top", got)
	}

	// THE REST OF THE ROW KEEPS align-items: center, UNCHANGED - this pair is
	// the only exception, not a replacement for the rule it is excepted from.
	// A neighbouring cell (peers, a plain .run-cell-metric column with no
	// align-self override) staying centred is what makes this guard about
	// the PAIR rather than about the whole row.
	row := block(t, css, ".run-row {")
	if got := row["align-items"]; got != "center" {
		t.Errorf(".run-row align-items is %q, want \"center\" - TOR-246 excepts only "+
			".run-cell-name/.run-cell-status from this (see the rule above); every other "+
			"column - the six live figures, when, actions - still centers against the row "+
			"the way it always has", got)
	}
}

// TestDeadStatusMetaMaxWidthGuardIsGone is criterion 4's guard. The removed
// rule read `.run-cell-status .run-meta { max-width: 11rem; }` - 176px -
// against a track whose own content box (measured on this build, table.css's
// own comment carries the arithmetic) is 130.40px: 140px column less .3rem
// padding on each side. Wider than what it guards can never bind, so
// leaving it at any number under 130.4px would be the only way to make it
// bind at all - and the ticket's own decision (accepting the row's height
// growing to fit a wrapped line) leaves nothing that number would still be
// protecting against, so it was removed rather than renumbered.
func TestDeadStatusMetaMaxWidthGuardIsGone(t *testing.T) {
	css := stylesheet(t)

	if strings.Contains(css, "max-width: 11rem;") {
		t.Error("the served stylesheet still declares max-width: 11rem; somewhere - that is " +
			"the guard TOR-246 removed from .run-cell-status .run-meta because it was wider " +
			"than the 140px track it sat in and had never once bound")
	}

	// A single-line rule (block() expects a multi-line one closing at "\n}\n"),
	// so read its own declarations directly off the one line it lives on.
	i := strings.Index(css, ".run-cell-status .run-meta {")
	if i < 0 {
		t.Fatal("the served stylesheet has no \".run-cell-status .run-meta {\" rule - overflow: " +
			"hidden and min-height: 0 there are what let this cell's track collapse to 0fr " +
			"without its own content propagating a minimum")
	}
	end := strings.Index(css[i:], "}")
	line := css[i : i+end]
	if strings.Contains(line, "max-width") {
		t.Errorf(".run-cell-status .run-meta still declares a max-width in %q - TOR-246's own "+
			"decision was to remove the guard, not renumber it, since nothing this cell can "+
			"show still needs a narrower cap than its own track already provides", line)
	}
}

// TestStatusCellGrowthIsAnAnimatableFrTrackNotABareOne guards the shape of
// TOR-246's smoothing: a nested grid on .run-cell-status whose middle row -
// the one .run-meta occupies - moves between minmax(0, 0fr) and
// minmax(0, 1fr) rather than a bare 0fr/1fr. The bare form is not a style
// preference: sampled every rAF frame across a .4s window against this exact
// cell (both via headless Chrome 152 and Firefox 155.0.1/geckodriver 0.37.1,
// see this ticket's own completion notes), a bare 0fr <-> 1fr transition
// never animated at all - the row's height was already at its final value on
// the very first painted frame. Wrapping each side in minmax(0, ...) is what
// actually interpolates.
func TestStatusCellGrowthIsAnAnimatableFrTrackNotABareOne(t *testing.T) {
	css := stylesheet(t)

	rest := block(t, css, ".run-cell-status {\n  display: grid;")
	if got := rest["grid-template-rows"]; got != "auto minmax(0, 0fr) auto" {
		t.Errorf(".run-cell-status's resting grid-template-rows is %q, want "+
			"\"auto minmax(0, 0fr) auto\" - a bare 0fr in the middle track measured as "+
			"non-animatable on this build (see the rule's own comment)", got)
	}
	if got := rest["transition"]; got != "grid-template-rows .2s ease" {
		t.Errorf(".run-cell-status transition is %q, want \"grid-template-rows .2s ease\"", got)
	}

	grown := ".run-cell-status:has(.run-meta.run-meta-has-text) { grid-template-rows: auto minmax(0, 1fr) auto; }"
	if !strings.Contains(css, grown) {
		t.Errorf("the served stylesheet has no %q rule - this is the grown state the resting "+
			"grid-template-rows above transitions to once metaLabel has text", grown)
	}

	// THE CLASS, NOT :empty - also measured, and the more surprising finding:
	// growing (empty -> text) animated fine keyed off :not(:empty), but
	// shrinking back (text -> empty, a real childlist-to-zero mutation) never
	// animated on the same transition, on an isolated element with no :has()
	// or :empty in its rule either - so this is not a :has()/:empty
	// interaction, it is Chrome (and Firefox, both measured) skipping the
	// transition on WHATEVER property changes in the same synchronous turn a
	// text node is cleared to nothing. run-table.js's syncRow is what keeps
	// this element from ever actually reaching zero child nodes (see
	// TestRunTableJSNeverTrulyEmptiesTheMetaElement below).
	// Comments stripped before this check - table.css's own comment on the
	// rule above NAMES :not(:empty) as the rejected form, which would
	// otherwise false-positive a live-rule check reading the raw text.
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	if strings.Contains(live, ":not(:empty)") {
		t.Error("the served stylesheet keys .run-cell-status's grown state off :not(:empty) - " +
			"measured on this build, that transitions growing but not shrinking back; the " +
			"class-based .run-meta-has-text form (run-table.js) is what has to be here instead")
	}

	// prefers-reduced-motion: a person who asked for less motion gets the
	// same instant change the row already had before this ticket - not a
	// regression, since that is what every row already did. Single-line
	// rule, same reason as the max-width check above.
	reducedLine := ".run-cell-status { transition: none; }"
	if !strings.Contains(css, "@media (prefers-reduced-motion: reduce) {") || !strings.Contains(css, reducedLine) {
		t.Errorf("no %q rule inside an @media (prefers-reduced-motion: reduce) block - "+
			"without it, a person who asked the OS for less motion still gets the row's own "+
			"height animated", reducedLine)
	}
}

// TestRunTableJSNeverTrulyEmptiesTheMetaElement guards the JS half of the
// smoothing above: syncRow must never leave .run-meta with zero child nodes,
// because clearing its last text node - independent of :has(), :empty, or
// any other selector depending on it - was measured to make this engine
// skip whatever CSS transition is in flight on that same synchronous turn
// (an isolated test element with no :has()/: empty anywhere in its own rule
// showed the identical snap). U+00A0 stands in for "nothing to say" instead,
// which keeps a real, invisible child node in place.
func TestRunTableJSNeverTrulyEmptiesTheMetaElement(t *testing.T) {
	js := runTableJS(t)

	sync := jsMethod(t, js, "syncRow")
	if !strings.Contains(sync, `if (entry.rowMeta.textContent === "") entry.rowMeta.textContent = "\u00A0";`) {
		t.Error("syncRow does not correct an emptied .run-meta to a U+00A0 placeholder - " +
			"clearing its last text node to true emptiness was measured to suppress the row's " +
			"own CSS transition on this build, regardless of what selector depends on it")
	}
	if !strings.Contains(sync, `entry.rowMeta.classList.toggle("run-meta-has-text", meta !== "");`) {
		t.Error("syncRow does not toggle run-meta-has-text off metaLabel's own emptiness - " +
			"that class, not :empty, is what table.css's .run-cell-status:has(...) rule reads")
	}

	tick := jsMethod(t, js, "refreshStallDurations")
	if !strings.Contains(tick, `entry.rowMeta.textContent = metaLabel(entry, now);`) {
		t.Error(`refreshStallDurations no longer contains "entry.rowMeta.textContent = ` +
			`metaLabel(entry, now);" - runtable_test.go's own TestTheStallTicker... test pins ` +
			`this exact line, and this loop's own guard (only reached while stalled or starting ` +
			`up) means metaLabel is never "" here, so no U+00A0 correction belongs in this copy`)
	}
	if !strings.Contains(tick, `entry.rowMeta.classList.add("run-meta-has-text");`) {
		t.Error("refreshStallDurations does not keep run-meta-has-text set while it redraws " +
			"the stall/startup duration - syncRow's own toggle only runs on a full sync, and " +
			"this loop is what keeps the row current between them")
	}
}
