package web

import "testing"

// TestTakeFramesStaysOnTheAccent is the guard TOR-251 leaves behind, and it
// exists because this control has already been swept off the accent once by a
// rule that was not measuring it.
//
// TOR-238 applied --accent's own budget to every object wearing the accent and
// demoted this one into the light-on-dark vocabulary it gave measured facts
// and actions. The owner reversed that in TOR-251 ("всё делай как по дизайну")
// after seeing both rendered. The reversal is not self-defending: nothing in
// the stylesheet says this ground was chosen rather than inherited, so the
// next budget sweep would find four accent-tinted layers on one resting
// control and the same argument would win again.
//
// What this checks is therefore the DECISION, not a colour anybody likes: the
// four declarations the owner chose, and the absence of the --highlight hover
// TOR-238 paired with its fill. The rule's own comment carries why; this is
// what makes the comment enforceable.
//
// It also holds the hover the owner chose in TOR-254. TOR-251 measured that
// this control had no perceptible hover - the shared
// button:hover:not(:disabled) sets border-color: var(--accent) on a border
// that is already --accent - and put the question to the owner rather than
// inventing one. The answer ("вариант B") fills the ground with --accent
// under --plate-ink ink, and what is checked is that exact pair: a hover that
// collapses back to the resting ground, or drifts to TOR-238's --highlight,
// is a design decision being undone without an owner's answer.
func TestTakeFramesStaysOnTheAccent(t *testing.T) {
	css := stylesheet(t)

	decls := block(t, css, `button[type="submit"] {`)
	for _, want := range []struct{ prop, value string }{
		{"background", "var(--accent-dim)"},
		{"color", "var(--accent)"},
		{"border-color", "var(--accent)"},
		{"box-shadow", "var(--glow)"},
	} {
		if got := decls[want.prop]; got != want.value {
			t.Errorf("Take frames' %s is %q, want %s - the accent treatment the owner chose in "+
				"TOR-251 over TOR-238's --ink demotion, on a control no design template covers "+
				"(see the rule's own comment for which reading of \"per the design\" that is)",
				want.prop, got, want.value)
		}
	}

	// TOR-254: the hover the owner chose. It must fill, and it must not be
	// the resting ground - identical-to-rest is the eleven-release state
	// TOR-251 measured, and --highlight is the candidate that lost.
	hover := block(t, css, `button[type="submit"]:hover:not(:disabled) {`)
	for _, want := range []struct{ prop, value string }{
		{"background", "var(--accent)"},
		{"color", "var(--plate-ink)"},
	} {
		if got := hover[want.prop]; got != want.value {
			t.Errorf("Take frames' hovered %s is %q, want %s - the fill the owner chose in TOR-254 "+
				"(\"вариант B\") over a --highlight fill and over no hover at all",
				want.prop, got, want.value)
		}
	}
	if hover["background"] == decls["background"] && hover["color"] == decls["color"] {
		t.Error("Take frames' hover paints the same ground and ink as its rest, so the page's one " +
			"primary control no longer answers the pointer - the state TOR-251 measured and TOR-254 fixed")
	}
}
