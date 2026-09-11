package web

import (
	"strings"
	"testing"
)

// TOR-247: the strip above a parked row's file list ("tick a file to start
// it", and since TOR-241 the pass's own price beside it) used to vanish
// between two painted frames the moment the first box was ticked, rather
// than collapsing upward the way a person watching for it expects. Measured
// on this build (see this ticket's own completion notes for the full
// per-frame trace, on Chrome and Firefox both): .picker-head's own height
// dropped from 56.1875px to 39.625px on the very next style recalculation
// after syncFileList ran - one frame, not a transition.
//
// THE HEIGHT CAUSE, MEASURED RATHER THAN GUESSED: of .picker-head's four
// children (.picker-total, .picker-title, .picker-all, .picker-armed, a flex
// row with align-items: flex-start), .picker-all - the "Select all" button,
// 36px tall - is the tallest one whenever it is offered, and syncSelectAll
// took it off screen with the `hidden` attribute the instant a tick's
// run_state made Select all stop being offered. `[hidden] { display: none }`
// removes the tallest child from layout on the same synchronous turn its
// condition changes, and the row's own auto height (there is no explicit
// height on .picker-head to transition FROM or TO) collapses with it in
// that one step.
//
// .picker-total is DELIBERATELY UNTOUCHED (see that rule's own comment in
// filelist.css): its own height never exceeds .picker-all's 36px in any
// state this list reaches, so its instant disappearance was never what
// moved .picker-head's height and does not need to animate for this
// criterion to hold.
//
// THE OWNER'S OWN WORDS NAMED A SECOND THING, though, once the height was
// fixed: "как только я кликаю по чекбоксу - то она исчезает" is about the
// AMBER going, not about sixteen pixels of button. .picker's border-color
// and .picker-head's background-color/border-bottom-color - the "this is
// blocking, act now" dress data-parked puts on the whole panel - snapped
// exactly the same way .picker-all's height did, and TestPickerStrip
// FadesTheAmberDressToo below is that half of this ticket.
func TestPickerStripCollapsesTheButtonNotSnapsIt(t *testing.T) {
	css := stylesheet(t)

	rest := block(t, css, ".picker-all {")
	if got := rest["height"]; got != "36px" {
		t.Errorf(".picker-all's resting height is %q, want \"36px\" - a real, already-declared "+
			"number, not an \"auto\" CSS cannot transition. This button's own label never wraps "+
			"(nothing constrains its width), so unlike table.css's .run-cell-status this needed no "+
			"wrapper or grid-template-rows to get a nameable resting size", got)
	}
	if got := rest["transition"]; got != "height .2s ease, border-width .2s ease" {
		t.Errorf(".picker-all transition is %q, want \"height .2s ease, border-width .2s ease\" - "+
			"border-width has to join height, or box-sizing: border-box's own 1px border is still "+
			"drawn at the 36px edge once height alone reaches 0, leaving a 2px --edge line standing "+
			"where the button used to be", got)
	}
	if got := rest["overflow"]; got != "hidden" {
		t.Errorf(".picker-all overflow is %q, want \"hidden\" - without it the label keeps painting "+
			"past a box that has visually shrunk out from under it", got)
	}

	collapsed := ".picker-all[data-collapsed=\"true\"] { height: 0; border-width: 0; }"
	if !strings.Contains(css, collapsed) {
		t.Errorf("the served stylesheet has no %q rule - this is the collapsed state "+
			".picker-all's resting height (above) transitions to once setSelectAllOffered "+
			"(file-list.js) stops offering Select all", collapsed)
	}

	// A class was considered and rejected FOR A REASON THIS FILE HAS PAID FOR
	// SIX TIMES ALREADY (filelist.css's own .picker-all comment): syncSelectAll
	// still takes the button fully off screen with the `hidden` attribute in
	// its settled state, and a rule that declared `display` on a class or
	// attribute selector would beat the UA's [hidden] rule for it. The
	// collapsed rule above may only ever set height and border-width.
	i := strings.Index(css, collapsed)
	if i < 0 {
		t.Fatal("cannot check the collapsed rule's own declarations - it was not found above")
	}
	if strings.Contains(css[i:i+len(collapsed)], "display") {
		t.Error(".picker-all[data-collapsed=\"true\"] declares `display` - that would beat the " +
			"UA's [hidden] rule and leave a collapsed-but-not-yet-hidden button unable to ever " +
			"be taken fully off screen, the exact trap this file's own .picker-all comment names")
	}

	// prefers-reduced-motion: a person who asked for less motion gets the
	// same instant change this button already had before this ticket - not a
	// regression, since it had no transition to skip. Verified by toggling
	// the emulated media feature (Chrome's Emulation.setEmulatedMedia and
	// Firefox's ui.prefersReducedMotion pref, both on one connection/session
	// per RECIPE-194's own correction), not by reading this query. .picker
	// and .picker-head share this one block with .picker-all - see
	// TestPickerStripFadesTheAmberDressToo below for why all three have to
	// be named in the SAME rule rather than three separate ones.
	reduced := block(t, css, "@media (prefers-reduced-motion: reduce) {\n  .picker,\n  .picker-head,\n  .picker-all {")
	if got := reduced["transition"]; got != "none" {
		t.Errorf("the reduced-motion block's transition is %q, want \"none\" - without it, a "+
			"person who asked the OS for less motion still gets .picker-head's own height animated", got)
	}

	// THE FIGURE STAYS :empty-GATED, on purpose (criterion 3's "say why the
	// others lost" read the other way round: this element never needed
	// moving off that guard in the first place). If this ever flips, the
	// comment above .picker-total in filelist.css making that argument has to
	// be re-made, not merely deleted.
	if !strings.Contains(css, ".picker-total:empty { display: none; }") {
		t.Error(".picker-total no longer collapses on :empty - if that changed on purpose, the " +
			"argument in filelist.css's own .picker-total comment (why TOR-247 left it alone) has " +
			"to be revisited, not silently dropped")
	}
}

// TestPickerStripFadesTheAmberDressToo is the coordinator's own correction:
// the owner's report named the AMBER going ("как только я кликаю по
// чекбоксу - то она исчезает"), not the button's sixteen pixels, and a fix
// that only smoothed .picker-all's height left .picker's border and
// .picker-head's ground snapping between the same two frames this whole
// ticket exists to fix one level down.
//
// COLOUR NEEDED NONE OF .picker-all's OWN ARGUMENT: a colour is already a
// real value on both ends of the change, never "auto", so there is no
// wrapper/grid-template-rows/measured-height choice to make here at all - a
// bare `transition` on the colour property is the whole of the technique.
//
// ONE DURATION FOR ALL THREE, checked as one @media block rather than three,
// is what makes the frame, the head's ground and the button read as one
// movement instead of three separately-timed ones that happen to start
// together - see this ticket's own completion notes for the per-frame
// colour trace (Chrome 152 and Firefox 155.0.1/geckodriver 0.37.1) that
// confirms they actually do land together rather than merely being
// authored to.
func TestPickerStripFadesTheAmberDressToo(t *testing.T) {
	css := stylesheet(t)

	picker := block(t, css, ".picker {")
	if got := picker["transition"]; got != "border-color .2s ease" {
		t.Errorf(".picker's transition is %q, want \"border-color .2s ease\" - without it, "+
			"the panel's whole amber frame (data-parked's border-color override, below) still "+
			"snaps between --warn and --rule on the same frame the tick lands", got)
	}

	head := block(t, css, ".picker-head {")
	if got := head["transition"]; got != "background-color .2s ease, border-bottom-color .2s ease" {
		t.Errorf(".picker-head's transition is %q, want \"background-color .2s ease, "+
			"border-bottom-color .2s ease\" - without it, the head band's --warn-dim ground and "+
			"its own bottom rule still snap to --s2/--rule on the same frame the button collapses", got)
	}

	// THE OVERRIDE ITSELF STAYS EXACTLY WHAT syncFileList's data-parked WRITE
	// TRIGGERS - this ticket adds a transition FROM the base rule's colour TO
	// this one, not a new mechanism for reaching it.
	if !strings.Contains(css, ".picker[data-parked=\"true\"] { border-color: var(--warn); }") {
		t.Error("the served stylesheet no longer overrides .picker's border-color on " +
			"data-parked=\"true\" - the transition above has nothing left to interpolate toward")
	}
	if !strings.Contains(css, ".picker[data-parked=\"true\"] .picker-head {\n  background: var(--warn-dim);\n  border-bottom-color: var(--warn);\n}") {
		t.Error("the served stylesheet no longer overrides .picker-head's background/" +
			"border-bottom-color on data-parked=\"true\" - the transition above has nothing left " +
			"to interpolate toward")
	}
}

// TestSetSelectAllOfferedDefersHiddenPastTheTransition is the JS half:
// removing .picker-all from the DOM/accessibility tree on the SAME frame the
// collapse starts would reproduce this ticket's own bug one level down (a
// transition never runs FROM display: none, and never fires transitionend on
// one either) - so `hidden` has to wait for the transition to actually
// finish, which criterion 6 (re-parking must not leave it stuck) requires be
// cancellable and criterion 4 (reduced motion) requires be synchronous when
// there is nothing to wait for.
func TestSetSelectAllOfferedDefersHiddenPastTheTransition(t *testing.T) {
	js := fileListJS(t)
	fn := jsMethod(t, js, "setSelectAllOffered")

	if !strings.Contains(fn, `this.pickerAll.setAttribute("data-collapsed", "true");`) {
		t.Error(`setSelectAllOffered does not set data-collapsed="true" on .picker-all when not ` +
			"offered - that attribute is what filelist.css's own collapsed rule reads")
	}
	if !strings.Contains(fn, `this.pickerAll.removeAttribute("data-collapsed");`) {
		t.Error("setSelectAllOffered does not remove data-collapsed when offered again - a row " +
			"re-parked after a tick (criterion 6) would stay collapsed forever otherwise")
	}

	// READ, NOT GUESSED, AND GUARDED: getComputedStyle is what makes the
	// fallback timer track filelist.css's own duration instead of a second
	// number copied out of it by hand - and it is guarded with `typeof`
	// because this same method also runs inside coststrip_test.go's own Node
	// DOM shim, which declares no such global at all.
	if !strings.Contains(fn, `typeof getComputedStyle === "function"`) {
		t.Error("setSelectAllOffered calls getComputedStyle without a typeof guard - " +
			"coststrip_test.go's own Node driver mounts this element over a DOM shim with no " +
			"such global, and an unguarded reference throws there rather than returning undefined")
	}
	if !strings.Contains(fn, "getComputedStyle(this.pickerAll).transitionDuration") {
		t.Error("setSelectAllOffered does not read .picker-all's own live transition-duration - " +
			"a hardcoded number here would drift from filelist.css's own the moment either changes " +
			"without the other")
	}

	if !strings.Contains(fn, "this.pickerAll.hidden = true;") {
		t.Error("setSelectAllOffered never sets pickerAll.hidden = true - the button would stay " +
			"in the tab order and the accessibility tree forever once collapsed, checked on a real " +
			"render: neither engine exempts a zero-area element from focus order on its own")
	}
	if !strings.Contains(fn, "setTimeout(") || !strings.Contains(fn, "clearTimeout(this.pickerAllCollapseTimer)") {
		t.Error("setSelectAllOffered does not schedule and cancel a fallback timer on " +
			"pickerAllCollapseTimer - without cancelling a stale one first, a rapid tick then " +
			"re-park could still hide a button that has since been told to grow back")
	}

	// GROWING REMOVES `hidden` BEFORE THE ATTRIBUTE COMES OFF, not after -
	// two style changes coalesced into one recalculation (removing `hidden`
	// and removing data-collapsed in the same turn) have nothing to
	// transition from, the same reason collapsing cannot set `hidden` and
	// data-collapsed together either.
	hiddenIdx := strings.Index(fn, "this.pickerAll.hidden = false;")
	collapsedOffIdx := strings.Index(fn, `this.pickerAll.removeAttribute("data-collapsed");`)
	if hiddenIdx < 0 || collapsedOffIdx < 0 || hiddenIdx > collapsedOffIdx {
		t.Error("setSelectAllOffered does not remove `hidden` before removing data-collapsed on " +
			"the growing path - a real browser needs the flush between them to see two ends of a " +
			"transition rather than one already-collapsed style recalculation")
	}
}

// TestFileListDisconnectedCallbackOnlyClearsTheCollapseTimer is
// TestTheDetailElementsSurviveTheTablesResort's own exception (detailtree_
// test.go), checked here for the one thing that test does not: that the
// timer this callback clears is actually the SAME FIELD setSelectAllOffered
// schedules on, so the two halves of this mechanism cannot drift apart
// silently (a rename on one side that is not mirrored on the other would
// leave a timer nothing ever cancels).
func TestFileListDisconnectedCallbackOnlyClearsTheCollapseTimer(t *testing.T) {
	js := fileListJS(t)
	offered := jsMethod(t, js, "setSelectAllOffered")
	teardown := jsMethod(t, js, "disconnectedCallback")

	if !strings.Contains(offered, "this.pickerAllCollapseTimer = setTimeout(") {
		t.Fatal(`setSelectAllOffered does not assign to this.pickerAllCollapseTimer - the field ` +
			"disconnectedCallback below is checked against")
	}
	if !strings.Contains(teardown, "clearTimeout(this.pickerAllCollapseTimer);") {
		t.Error("disconnectedCallback does not clear this.pickerAllCollapseTimer - the field " +
			"setSelectAllOffered's own fallback timer is assigned to, above")
	}
}
