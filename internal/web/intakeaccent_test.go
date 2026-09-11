package web

import (
	"strings"
	"testing"
)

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
// It does NOT check that a hover exists. TOR-251 measured that this control
// has no perceptible hover at all - the shared button:hover:not(:disabled)
// sets border-color: var(--accent) on a border that is already --accent - and
// deliberately did not invent one, because inventing design is the thing that
// cost this project a release. If a hover is ever chosen for it, that is a
// ticket with an owner's answer in it, and this guard is where it gets stated.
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

	// TOR-238's own hover went with its fill. A --highlight hover on an
	// --accent-dim ground is not the pair the owner chose, and its presence
	// would mean half the demotion had survived the reversal.
	if strings.Contains(css, `button[type="submit"]:hover`) {
		t.Error(`a button[type="submit"]:hover rule is back. TOR-238 added one to pair with its ` +
			`--ink fill and TOR-251 removed it with that fill; this control's hover is the shared ` +
			`button:hover:not(:disabled) and nothing else. Adding one is a design decision and ` +
			`needs an owner's answer, not a rule`)
	}
}
