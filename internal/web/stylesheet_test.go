package web

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TOR-145: a dangling comment silently ate .run-row[data-expanded="true"] and
// every Go test stayed green, because theme_test.go and font_test.go all read
// the stylesheet with regexes that assume it is well formed and never check.
// The two tests below are that check, in two levels, because one level is not
// enough:
//
//   - TestTheStylesheetIsWellFormed catches a file that is actually broken:
//     an unterminated comment, a stray terminator, unbalanced braces.
//   - TestTheLoadBearingSelectorsSurvive catches TOR-145's own defect, which
//     the first test structurally cannot: a comment whose open and close both
//     exist and belong to each other, but which spans further than its author
//     meant, is syntactically perfect - one /*, one matching */, and every
//     brace inside it still balances because the swallowed rule is itself
//     valid CSS. It fails by ABSENCE, not by syntax, so only a test that looks
//     for specific rules and doesn't find them can catch it.
//
// Neither reaches for a CSS parser: the failures here are a comment and a
// brace, and a hand-written scanner that names the line it gave up on is more
// use than a dependency, for a project that ships no third-party Go code it
// doesn't need.

// TestTheStylesheetIsWellFormed is a hand-written balance check. It walks the
// raw stylesheet text once, tracking whether it is inside a /* */ comment or
// a quoted string (so a stray brace or comment marker inside "..." or '...'
// - none exist in app.css today, but nothing here should break the day one
// does - is not mistaken for real structure), and fails on the first place
// the file stops being balanced.
//
// TOR-237: every failure below is reported through stylesheetLocation, which
// maps the byte offset this scanner naturally has back to the source file and
// line inside stylesheet()'s eight-file concatenation it actually came from -
// not the offset itself. A stray */ once traced back to "the stylesheet:2487"
// cost real time to place by hand; this is that mapping done once, here,
// instead of by whoever hits the failure next.
func TestTheStylesheetIsWellFormed(t *testing.T) {
	css := stylesheet(t)

	depth := 0
	var openBracePos []int
	inComment := false
	commentOpenedAt := -1
	var quote byte

	for i := 0; i < len(css); i++ {
		c := css[i]

		if quote != 0 {
			switch c {
			case '\\':
				i++ // an escaped character inside a string can't end it
			case quote:
				quote = 0
			}
			continue
		}
		if inComment {
			if c == '*' && i+1 < len(css) && css[i+1] == '/' {
				inComment = false
				i++
			}
			continue
		}

		switch c {
		case '"', '\'':
			quote = c
		case '/':
			if i+1 < len(css) && css[i+1] == '*' {
				inComment = true
				commentOpenedAt = i
				i++
			}
		case '*':
			if i+1 < len(css) && css[i+1] == '/' {
				file, line := stylesheetLocation(t, i)
				t.Fatalf("%s:%d: stray */ with no /* open to close - a comment "+
					"terminator with nothing before it to terminate", file, line)
			}
		case '{':
			depth++
			openBracePos = append(openBracePos, i)
		case '}':
			if depth == 0 {
				file, line := stylesheetLocation(t, i)
				t.Fatalf("%s:%d: unmatched } - a closing brace with no { open to "+
					"close it", file, line)
			}
			depth--
			openBracePos = openBracePos[:len(openBracePos)-1]
		}
	}

	if inComment {
		file, line := stylesheetLocation(t, commentOpenedAt)
		t.Fatalf("%s:%d: /* opened here is never closed - everything after it, to "+
			"the end of the file, is silently commented out", file, line)
	}
	if depth != 0 {
		file, line := stylesheetLocation(t, openBracePos[0])
		t.Fatalf("%s:%d: { opened here is never closed (%d brace(s) still open at "+
			"end of file)", file, line, depth)
	}
}

// TestTheLoadBearingSelectorsSurvive is the check that would have caught
// TOR-145's own defect. It strips comments the same way TestEveryColourComesFromAToken
// does, then asserts a handful of selectors are still there in what's left.
//
// The selectors are picked to spread across the file rather than cluster in
// one rule, each guarded by its own earlier ticket, so that a comment
// swallowing anything from here on has a good chance of eating one of them
// before it reaches the */ that stops it:
//
//   - .intake                              the pinned upload bar (TOR-137)
//   - .run-progress, .run-progress-seg     the run's progress bar (TOR-123)
//   - .reach-block                         the piece-strip blocks (TOR-111)
//   - .reach-strip, .avail-swarm-dot       the piece strip's own extent and
//     the swarm chip TOR-142 added and
//     TOR-153 moved onto this row - two
//     selectors because the whole point
//     of the merge is that the strip and
//     the chip stay separate elements
//     even sharing one row
//   - .run-again                           the top-up / retry block (TOR-152),
//     added to this list deliberately: it
//     occurs exactly once as a bare
//     selector (.run-again-line and its
//     siblings fail the identifier-boundary
//     check below), so the check is exact
//     for it, and it is the one block whose
//     absence would silently remove a
//     control rather than a decoration
//   - .thumb-pending, .thumb-failed        the thumbnail cell states (TOR-110)
//   - .lightbox-view                        the full-size panel's clipped
//     window (TOR-172), added here because
//     it is the one selector in that block
//     whose absence is not cosmetic: it is
//     what clips the picture to the panel
//     (rule 4) and what app.js measures to
//     decide the fit, so losing it loses
//     both halves at once
//
// .run-detail::before WAS ON THIS LIST AND CAME OFF WITH THE RULE (TOR-232).
// The detail's two corner brackets are gone - HUD direction B2 takes them off
// because the top-left one sat a few pixels from the detail cell's accent rail
// and at any weight that got it off the accent the two read as one bent shape
// rather than as a corner and an edge (detail.css carries the full reasoning).
// A name left on this list after its rule is deliberately deleted fails on the
// decision rather than on a mistake, which is the worst way to find out about
// one; TestTheDetailHasNoCornerBracketsLeft (rundetailb2_test.go) is what
// guards the removal from the other side, so re-adding the rule is caught too.
//
// This is a presence check, not a rule-by-rule one: .thumb-pending and
// .thumb-failed each appear in more than one selector list in app.css, so for
// those this only notices if every one of a class's occurrences is gone, not a
// single swallowed rule that leaves the name intact elsewhere. .intake, .run-progress, .run-progress-seg and
// .reach-block each occur exactly once, so for those the check is exact -
// which is why .intake, extending the comment already sitting right above it
// over the whole rule, is the shape used below to verify this test can fail
// at all: TOR-145's original defect, reproduced without touching balance.
func TestTheLoadBearingSelectorsSurvive(t *testing.T) {
	css := stylesheet(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")

	for _, sel := range []string{
		".intake",
		".run-progress",
		".run-progress-seg",
		".reach-block",
		".reach-strip",
		".avail-swarm-dot",
		".run-again",
		".thumb-pending",
		".thumb-failed",
		".lightbox-view",
	} {
		if !hasSelector(live, sel) {
			t.Errorf("app.css has no %q rule outside a comment - it was "+
				"either deleted, or a comment now swallows it whole", sel)
		}
	}
}

// hasSelector reports whether sel occurs in css as a whole selector token,
// rather than as a substring of a longer one (".run-progress" must not match
// inside ".run-progress-seg"). It's a plain substring search with an
// identifier-boundary check on both sides, deliberately no more than that:
// every selector this checks is a simple class or pseudo-element, never
// compounded with another class with nothing between them.
func hasSelector(css, sel string) bool {
	for from := 0; ; {
		i := strings.Index(css[from:], sel)
		if i < 0 {
			return false
		}
		pos := from + i
		before, after := byte(0), byte(0)
		if pos > 0 {
			before = css[pos-1]
		}
		if end := pos + len(sel); end < len(css) {
			after = css[end]
		}
		if !isIdentByte(before) && !isIdentByte(after) {
			return true
		}
		from = pos + 1
	}
}

func isIdentByte(b byte) bool {
	return b == '-' || b == '_' ||
		(b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// TestLeftPanelArtifactsAreFullyRemoved is TOR-168's own guard against the
// thing its acceptance criteria explicitly warns about: dead CSS and a dead
// localStorage key left behind after the feature they served is gone. The
// ticket's own description records the panel in enough detail to rebuild it,
// so nothing here needs to guess what "gone" means - it checks each artefact
// the description names by name: the --panel-width token, the .runs-panel
// and .panel-header rules, the .resizer divider (not .col-resizer, the
// unrelated per-column handle TOR-157 added, which must survive), and every
// one of app.js's panel functions and element lookups, plus the
// torpeek.panelWidth localStorage key and the markup that held them.
func TestLeftPanelArtifactsAreFullyRemoved(t *testing.T) {
	css := stylesheet(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")

	for _, sel := range []string{".runs-panel", ".panel-header", ".resizer"} {
		if hasSelector(live, sel) {
			t.Errorf("app.css still has a %q rule - TOR-168 removed the left panel "+
				"and its divider; leaving dead CSS behind is worse than either keeping "+
				"or removing the feature", sel)
		}
	}
	if !hasSelector(live, ".col-resizer") {
		t.Errorf("app.css has lost .col-resizer along the way - that is TOR-157's " +
			"per-column drag handle, unrelated to the left panel's own .resizer, and " +
			"must survive this ticket")
	}
	if strings.Contains(live, "--panel-width") {
		t.Errorf("app.css still declares or reads --panel-width - the panel it sized " +
			"is gone (TOR-168)")
	}

	js, err := embedded.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("reading the embedded app.js: %v", err)
	}
	jsLive := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(js), "")
	jsLive = regexp.MustCompile(`(?m)//[^\n]*`).ReplaceAllString(jsLive, "")

	for _, name := range []string{
		"runsPanel", "PANEL_WIDTH_KEY", "PANEL_MIN_WIDTH", "PANEL_MAX_WIDTH",
		"PANEL_RIGHT_MARGIN", "clampPanelWidth", "loadPanelWidth", "savePanelWidth",
		"applyPanelWidth", "endPanelDrag", "torpeek.panelWidth",
		`"runs-panel"`, `"resizer"`,
	} {
		if strings.Contains(jsLive, name) {
			t.Errorf("app.js still references %q - every panel function and element "+
				"lookup was meant to go with the panel (TOR-168)", name)
		}
	}

	html, err := embedded.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("reading the embedded index.html: %v", err)
	}
	page := string(html)
	for _, needle := range []string{
		`id="runs-panel"`, `class="runs-panel"`, `class="panel-header"`, `id="resizer"`,
	} {
		if strings.Contains(page, needle) {
			t.Errorf("index.html still has %q - the left panel and its divider "+
				"should be gone (TOR-168)", needle)
		}
	}

	// What replaced them: the title and the status element move INTO the
	// intake, ahead of the input row (the project owner's call, TOR-168's own
	// handoff note) - #status keeps its id, since app.js still reaches it by
	// id as the page's only live-connection indicator.
	intakeIdx := strings.Index(page, `id="intake"`)
	h1Idx := strings.Index(page, "<h1>torpeek</h1>")
	statusIdx := strings.Index(page, `id="status"`)
	formIdx := strings.Index(page, `id="start"`)
	if intakeIdx < 0 || h1Idx < 0 || statusIdx < 0 || formIdx < 0 {
		t.Fatalf("index.html is missing one of #intake, <h1>, #status or #start "+
			"entirely (intake=%d h1=%d status=%d form=%d)", intakeIdx, h1Idx, statusIdx, formIdx)
	}
	if !(intakeIdx < h1Idx && h1Idx < formIdx) {
		t.Errorf("<h1>torpeek</h1> is not between #intake and the #start form - "+
			"it belongs inside the intake, before the input row (intake=%d h1=%d form=%d)",
			intakeIdx, h1Idx, formIdx)
	}
	if !(intakeIdx < statusIdx && statusIdx < formIdx) {
		t.Errorf("#status is not between #intake and the #start form - it belongs "+
			"inside the intake, before the input row, and still reachable by id "+
			"(intake=%d status=%d form=%d)", intakeIdx, statusIdx, formIdx)
	}
}

// TestDropzoneFrameIsHardCorneredAndUsesEdge is TOR-173's guard. .dropzone
// used to be `border: 1px dashed var(--rule)` (1.36 against --s1, no edge at
// all by the 3.0 floor --edge's own comment sets) with rounded corners - the
// opposite of both decisions that ticket makes: the dash implied a narrower
// drop target than the truth (the handler is on `document`, with a
// page-wide #drop-overlay doing that job instead), and the reference sheet's
// corners are hard, with brackets set just inside them, reusing
// .run-detail::before's own corner-bracket technique rather than a
// rectangle. Neither may spend --accent: app.css reserves that for "this is
// live or this is where you are", and a permanently accented resting frame
// would be exactly the furniture-spending that rule exists to prevent.
func TestDropzoneFrameIsHardCorneredAndUsesEdge(t *testing.T) {
	css := stylesheet(t)

	dz := block(t, css, ".dropzone {")
	if v, ok := dz["border-radius"]; ok && v != "0" {
		t.Errorf(".dropzone declares border-radius: %q - TOR-173 wants hard corners, "+
			"matching the reference sheet's vocabulary, not the old rounded box", v)
	}
	if v, ok := dz["border"]; ok {
		t.Errorf(".dropzone still declares its own border (%q) - TOR-173 replaces the "+
			"dashed --rule box with corner brackets drawn by ::before/::after, not a "+
			"rectangle border", v)
	}

	// Both selectors are searched with a leading "\n": .dropzone::after {" is
	// also, verbatim, the tail of the combined ".dropzone::before,
	// .dropzone::after {" rule just above (the one that only sets content/
	// position/width/height), so a bare substring search finds that one
	// first and silently reads the wrong block. Anchoring on the newline
	// that starts the dedicated single-selector rule's own line is what
	// finds the one that actually declares the border colours.
	for _, rawSel := range []string{"\n.dropzone::before {", "\n.dropzone::after {"} {
		sel := strings.TrimSpace(rawSel)
		b := block(t, css, rawSel)
		sawEdge := false
		for prop, val := range b {
			if !strings.Contains(prop, "border") {
				continue
			}
			if strings.Contains(val, "var(--edge)") {
				sawEdge = true
			}
			if strings.Contains(val, "var(--accent") {
				t.Errorf("%s %s is %q - a resting frame must not spend --accent; focus "+
					"is where TOR-159 already put it", sel, prop, val)
			}
		}
		if !sawEdge {
			t.Errorf("%s draws no var(--edge) border - TOR-173 takes --edge, the token "+
				"TOR-159 measured for exactly this job", sel)
		}
		if _, ok := b["filter"]; ok {
			t.Errorf("%s declares filter (a glow) - that glow is accent-tinted "+
				"(--stroke-glow) and this is a resting frame, not a live one", sel)
		}
		if _, ok := b["box-shadow"]; ok {
			t.Errorf("%s declares box-shadow - box-shadow paints a glowing rectangle "+
				"over a stroke-drawn shape (see .run-detail::before's own comment); this "+
				"frame is stroke-drawn corners, not a box", sel)
		}
	}

	// The contrast claim itself, computed rather than trusted: .dropzone has
	// no background of its own, so its real ground is --bg, painted by the
	// sticky .intake it sits inside.
	root := block(t, css, ":root {")
	edge := hexToken(t, root, "--edge")
	bg := hexToken(t, root, "--bg")
	if ratio := contrastRatio(edge, bg); ratio < 3.0 {
		t.Errorf("--edge (%s) against --bg (%s), .dropzone's own ground, is %.2f:1, "+
			"want >= 3.0 (the floor for a UI part to be distinguishable at all)",
			edge, bg, ratio)
	}
}

// ---- TOR-172: the frame's full-size panel, its chrome, and its clamp. ----
//
// Everything below belongs to one ticket and would sit better in a
// lightbox_test.go of its own; it is here because this file is the only test
// file that ticket owns, and splitting a ticket's guards across a file it was
// not given would be worse than the misfiled name.
//
// What these can and cannot do. The CSS half is real: it reads the rules that
// ship and computes the contrast claims rather than restating them. The
// app.js half reads the SERVED SCRIPT AS TEXT, because this repository has no
// JS runner (see columns_test.go's own note on that precedent) - so it can
// catch a rule deleted, a function renamed and an accent spent where it was
// forbidden, and it cannot catch a wrong answer. Nothing here proves the
// clamp holds at an edge; only a browser can, and TOR-172's own report says
// what a browser showed.

// jsFunc returns the source of the named top-level function, up to its
// closing brace at column zero - the same shape block() uses for a CSS rule,
// and it relies on the same convention: nothing in app.js is indented at
// column zero inside a function body.
func jsFunc(t *testing.T, js, name string) string {
	t.Helper()
	head := "function " + name + "("
	i := strings.Index(js, head)
	if i < 0 {
		t.Fatalf("app.js has no %s function", head+")")
	}
	end := strings.Index(js[i:], "\n}\n")
	if end < 0 {
		t.Fatalf("app.js's %s is never closed", name)
	}
	return js[i : i+end]
}

// jsListener returns the source of the first listener registered with the
// given prefix, up to the "});" that closes the call.
func jsListener(t *testing.T, js, prefix string) string {
	t.Helper()
	i := strings.Index(js, prefix)
	if i < 0 {
		t.Fatalf("app.js registers no listener matching %q", prefix)
	}
	end := strings.Index(js[i:], "\n});")
	if end < 0 {
		t.Fatalf("app.js's %q listener is never closed", prefix)
	}
	return js[i : i+end]
}

// framePanelJS returns the embedded frame-panel.js source. TOR-192 moved the
// panel's behaviour out of app.js into its own custom element, so the guards
// below read that module - and read it from the embedded FS, because that is
// the copy that ships.
func framePanelJS(t *testing.T) string {
	t.Helper()
	b, err := embedded.ReadFile("assets/frame-panel.js")
	if err != nil {
		t.Fatalf("reading the embedded frame-panel.js: %v", err)
	}
	return string(b)
}

// jsMethod is jsFunc for a CLASS METHOD, which is what the panel's functions
// became when it turned into an element: `layout() {` rather than
// `function layoutLightbox() {`, closing at two spaces of indent instead of
// column zero. Same convention as jsFunc and block(), one level in - nothing
// inside a method body is indented at exactly two spaces.
//
// It exists rather than a looser regex because the alternative was keeping the
// panel's functions module-level so jsFunc would still match them, which would
// have shaped the element around its test instead of the other way round.
func jsMethod(t *testing.T, js, name string) string {
	t.Helper()
	// Both spellings, because a method that awaits carries `async` in front of
	// its name and the first version of this helper matched only the bare one
	// - so it reported "no open() method" for a module whose open() is right
	// there, one keyword away. A helper that cannot find what it is pointed at
	// fails the test for the wrong reason, which is worse than not finding it.
	i := strings.Index(js, "\n  "+name+"(")
	if i < 0 {
		i = strings.Index(js, "\n  async "+name+"(")
	}
	if i < 0 {
		t.Fatalf("no %s() method in the module under test", name)
	}
	end := strings.Index(js[i+1:], "\n  }\n")
	if end < 0 {
		t.Fatalf("%s() is never closed", name)
	}
	return js[i : i+1+end]
}

// rgbaOverWhite composites an rgba() token over pure white and returns the
// result as a hex literal contrastRatio can score. White is the worst ground
// a video frame can hand a control: TOR-122's near-invisible close button was
// on the bright top edge of a snow shot.
func rgbaOverWhite(t *testing.T, root map[string]string, name string) string {
	t.Helper()
	v, ok := root[name]
	if !ok {
		t.Fatalf(":root declares no %s", name)
	}
	m := regexp.MustCompile(`^rgba\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*,\s*(\.?\d+(?:\.\d+)?)\s*\)$`).
		FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		t.Fatalf("%s is %q, want an rgba(r, g, b, a) literal so the composite can be computed", name, v)
	}
	alpha, err := strconv.ParseFloat("0"+strings.TrimPrefix(m[4], "0"), 64)
	if err != nil {
		t.Fatalf("%s has an alpha this cannot read (%q): %v", name, m[4], err)
	}
	out := "#"
	for _, ch := range m[1:4] {
		c, _ := strconv.ParseFloat(ch, 64)
		over := alpha*c + (1-alpha)*255
		out += fmt.Sprintf("%02X", int(math.Round(over)))
	}
	return out
}

// TestLightboxChromeIsHudTypeAWithTheGradientEdgeAndThePlate is TOR-227's
// replacement for TOR-176's own guard (TestLightboxChromeIsHudWith
// AccentBracketsChipAndHint, before this ticket): the three loud corner
// brackets and the chamfer stroke that test held to var(--accent) are gone
// outright, not recoloured - type A's edge IS the frame, so a bracket drawn
// over the gradient hairline would read as a second frame around the first.
//
// What replaces them: the dialog itself carrying the gradient hairline as
// its own background, clipped to a two-corner chamfer; .lightbox-plate (the
// renamed .lightbox-marks) as the solid panel 2px inside it; the label tab
// and the key-hint line both moved onto --accent/--ink-2 against the plate's
// own dark ground rather than --s1; and the zoom-state chip's fill swapping
// from --ink-2 text to --plate-ink, the reference's filled-label-with-
// dark-text motif, still the only chrome keyed on data-zoom.
func TestLightboxChromeIsHudTypeAWithTheGradientEdgeAndThePlate(t *testing.T) {
	css := stylesheet(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")

	panel := block(t, css, ".lightbox {")
	if v, ok := panel["border-radius"]; !ok || v != "0" {
		t.Errorf(".lightbox border-radius is %q (present: %v) - the reference sheet has no radii "+
			"anywhere", v, ok)
	}
	if v, ok := panel["clip-path"]; !ok || !strings.Contains(v, "polygon(") || !strings.Contains(v, "var(--cut)") {
		t.Errorf(".lightbox clip-path is %q (present: %v) - type A's own two-corner chamfer, "+
			"cut from var(--cut)", v, ok)
	}
	if v, ok := panel["background"]; !ok || !strings.Contains(v, "var(--edge-gradient)") {
		t.Errorf(".lightbox background is %q (present: %v), want var(--edge-gradient) - the "+
			"dialog IS the gradient layer now, since <dialog> has no spare wrapper for one", v, ok)
	}
	if v, ok := panel["filter"]; !ok || !strings.Contains(v, "var(--frame-glow)") {
		t.Errorf(".lightbox filter is %q (present: %v), want var(--frame-glow) - a drop-shadow, "+
			"not box-shadow, because clip-path clips a box-shadow away", v, ok)
	}
	if v, ok := panel["isolation"]; !ok || v != "isolate" {
		t.Errorf(".lightbox isolation is %q (present: %v), want isolate - .lightbox-plate's own "+
			"z-index: 0 has to stay contained to this panel", v, ok)
	}

	// The brackets are GONE, not merely recoloured - a leftover ::before or
	// ::after here would draw a second frame over the gradient hairline.
	for _, sel := range []string{"\n.lightbox::before {", "\n.lightbox::after {"} {
		if strings.Contains(live, strings.TrimSpace(sel)) {
			t.Errorf("app.css still declares %s - type A's edge is the frame, and TOR-227 "+
				"removes the bracket pseudo-elements rather than recolouring them", strings.TrimSpace(sel))
		}
	}

	// THE PLATE: the solid panel, 2px inside the hairline, behind everything
	// else (see .lightbox's own isolation above).
	plate := block(t, css, ".lightbox-plate {")
	if v := plate["inset"]; v != "2px" {
		t.Errorf(".lightbox-plate inset is %q, want 2px - the hairline's own width", v)
	}
	if v := plate["background-color"]; !strings.Contains(v, "var(--plate-ground)") {
		t.Errorf(".lightbox-plate background-color is %q, want var(--plate-ground)", v)
	}
	if v := plate["background-image"]; !strings.Contains(v, "var(--scanlines)") {
		t.Errorf(".lightbox-plate background-image is %q, want var(--scanlines)", v)
	}
	if v, ok := plate["clip-path"]; !ok || !strings.Contains(v, "var(--cut-in)") {
		t.Errorf(".lightbox-plate clip-path is %q (present: %v), want the tighter var(--cut-in) "+
			"polygon, so the hairline keeps an even width around the corner", v, ok)
	}
	if v := plate["pointer-events"]; v != "none" {
		t.Errorf(".lightbox-plate pointer-events is %q, want none - it sits over nothing that "+
			"should ever receive a click", v)
	}

	// THE LABEL TAB: bare now, no border or background of its own (that read
	// as a second frame inside the gradient hairline), and on --accent
	// instead of --ink-2.
	tab := block(t, css, ".lightbox-tab {")
	if v := tab["color"]; v != "var(--accent)" {
		t.Errorf(".lightbox-tab color is %q, want var(--accent)", v)
	}
	if v := tab["background"]; v != "none" {
		t.Errorf(".lightbox-tab background is %q, want none - TOR-172's own bordered strip is "+
			"gone, same reasoning as the brackets", v)
	}
	if v := tab["border"]; v != "0" {
		t.Errorf(".lightbox-tab border is %q, want 0", v)
	}

	// THE CHEVRON becomes a DOT: HUD's own "this panel is current" signal,
	// not TOR-172's marker glyph.
	chev := block(t, css, ".lightbox-chev {")
	for _, dim := range []string{"width", "height"} {
		if v := chev[dim]; v != "6px" {
			t.Errorf(".lightbox-chev %s is %q, want 6px", dim, v)
		}
	}
	if v := chev["background"]; v != "var(--accent)" {
		t.Errorf(".lightbox-chev background is %q, want var(--accent) - the dot's own fill", v)
	}
	if v := chev["color"]; v != "transparent" {
		t.Errorf(".lightbox-chev color is %q, want transparent - the markup's own glyph text "+
			"must not show through the dot", v)
	}

	// THE ZOOM-STATE CHIP: still the only chrome keyed on data-zoom, now
	// filled with --plate-ink text rather than --bg, and with no glow of its
	// own (the panel's own filter already carries one).
	lit := regexp.MustCompile(`\.lightbox\[data-zoom="full"\][^{]*\{[^}]*\}`)
	states := lit.FindAllString(live, -1)
	if len(states) == 0 {
		t.Fatal(`app.css has no .lightbox[data-zoom="full"] rule - the state pill has nowhere ` +
			"to spend its accent, and the panel cannot look different at 100% than at fit")
	}
	all := strings.Join(states, "\n")
	for _, want := range []string{"var(--accent)", "var(--plate-ink)"} {
		if !strings.Contains(all, want) {
			t.Errorf(`no .lightbox[data-zoom="full"] rule reaches for %s`, want)
		}
	}
	if strings.Contains(all, "::before") || strings.Contains(all, "::after") {
		t.Error(`a .lightbox[data-zoom="full"] rule still targets a bracket pseudo-element - ` +
			"TOR-227 removed the brackets outright, so nothing should key a pseudo-element's " +
			"colour off the zoom state any more")
	}

	// THE KEY-HINT LINE moves off TOR-176's full-strength --accent (three
	// accent surfaces - the tab, the pill, the hint line - read as one loud
	// surface too many next to the HUD reference) onto --ink-2, still full
	// strength: no opacity multiplying against the token, same trap
	// TestLightboxControlsOverThePictureCarryTheirOwnGround guards on the
	// close control and the caption.
	keys := block(t, css, ".lightbox-keys {")
	if v := keys["color"]; v != "var(--ink-2)" {
		t.Errorf(".lightbox-keys color is %q, want var(--ink-2)", v)
	}
	if v, ok := keys["opacity"]; ok {
		t.Errorf(".lightbox-keys declares opacity: %q - full-strength ink-2 needs no "+
			"weakening, and this is the exact opacity-over-a-token shape TOR-158 removed "+
			"from this file", v)
	}
	root := block(t, css, ":root {")
	ink2 := hexToken(t, root, "--ink-2")
	plateGround := hexToken(t, root, "--plate-ground")
	if ratio := contrastRatio(ink2, plateGround); ratio < 4.5 {
		t.Errorf("--ink-2 (%s) over --plate-ground (%s), .lightbox-keys' own ground now that "+
			"it sits on the plate rather than --s1, is %.2f:1, want >= 4.5", ink2, plateGround, ratio)
	}
	accent := hexToken(t, root, "--accent")
	if ratio := contrastRatio(accent, plateGround); ratio < 4.5 {
		t.Errorf("--accent (%s) over --plate-ground (%s), .lightbox-tab's own ground, is "+
			"%.2f:1, want >= 4.5 - the label is real text, not decoration", accent, plateGround, ratio)
	}

	// The cursor is the zoom state's other half, and all three states need
	// one: zoom-in at fit, zoom-out at 100%, and neither on a picture that
	// already fits, where a click has nothing to do. Untouched by this
	// ticket, still required.
	for _, want := range []string{`[data-zoom="fit"]`, `[data-zoom="full"]`, `[data-zoom="none"]`} {
		re := regexp.MustCompile(`\.lightbox` + regexp.QuoteMeta(want) + ` \.lightbox-view \{[^}]*cursor:`)
		if !re.MatchString(live) {
			t.Errorf("no cursor declared for .lightbox%s .lightbox-view - the zoom state has to "+
				"be legible from the cursor, in every state it can be in", want)
		}
	}
}

// TestTheNewTypeATokensAppearOnceAndThePatchScaffoldingIsGone is criterion
// 4's guard: the new tokens declared once, the doubled selectors folded
// away, and the webfont @import that made the standalone patch judgeable on
// its own gone rather than kept "just as a fallback" (both flagged in the
// patch's own header, docs/templates/readme.md's "Three edits" section).
func TestTheNewTypeATokensAppearOnceAndThePatchScaffoldingIsGone(t *testing.T) {
	css := stylesheet(t)

	// The six tokens framepanel-hud-a.css's own :root declares, plus the
	// three this fold-in adds beyond them (see tokens.css's own comment):
	// raw literals the patch judged itself standalone with, promoted to
	// tokens because TestEveryColourComesFromAToken forbids a colour literal
	// anywhere outside :root, and framepanel.css is outside it. Each must
	// appear exactly once - the master handoff's own words, since patch 3
	// shares several of the first six and must reuse rather than redeclare.
	for _, tok := range []string{
		"--highlight", "--edge-gradient", "--cut", "--cut-in", "--frame-glow", "--scanlines",
		"--plate-ink", "--plate-ground", "--caption-ground", "--caption-fade",
	} {
		re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(tok) + `:`)
		if n := len(re.FindAllString(css, -1)); n != 1 {
			t.Errorf("%s is declared %d times in the served stylesheet, want exactly 1", tok, n)
		}
	}

	// --lb-pad is NOT one of the new tokens: it is a local layout variable
	// scoped to .lightbox, the same kind of thing TOR-206 already found a
	// false positive for --lb-view-w/--lb-view-h. tokens.css's :root must
	// not have picked it up, and .lightbox must still declare it, now at
	// 1.15rem rather than .65rem.
	root := block(t, css, ":root {")
	if _, ok := root["--lb-pad"]; ok {
		t.Error(":root declares --lb-pad - it is a local layout variable, not a design-system " +
			"token, and promoting it would undo TOR-206's own false-positive finding")
	}
	panel := block(t, css, ".lightbox {")
	if v, ok := panel["--lb-pad"]; !ok || v != "1.15rem" {
		t.Errorf(".lightbox --lb-pad is %q (present: %v), want 1.15rem - the chamfers eat into "+
			"the label strips, so the ring around the picture has to widen with them", v, ok)
	}

	// THE DOUBLED SELECTORS. The design system's preview host injects the
	// patch after framepanel.css, so every selector in the patch file is
	// doubled (.lightbox.lightbox) to win at equal specificity there - that
	// is scaffolding for the preview, not part of the design, and folding it
	// in without dropping it would ship dead, confusing specificity.
	if strings.Contains(css, ".lightbox.lightbox") {
		t.Error("app.css still contains a doubled .lightbox.lightbox selector - that exists " +
			"only so the patch wins in the preview host's own <head>, and inside framepanel.css " +
			"a single class is correct")
	}
	// TOR-228's own doubled selector, same scaffolding and same reason: the
	// preview host injects compare-hud-a.css after compare.css, so every
	// selector in that patch is doubled (.compare.compare) to win there.
	if strings.Contains(css, ".compare.compare") {
		t.Error("the served stylesheet still contains a doubled .compare.compare selector - " +
			"that exists only so the patch wins in the preview host's own <head>, and inside " +
			"compare.css a single class is correct")
	}

	// THE WEBFONT @IMPORT. Both families ship as local woff2 subsets
	// (TOR-225), so the patch needs no font machinery, and tokens.css's own
	// comment records why torpeek fetches no font over the network at all -
	// headless on a seedbox behind somebody's proxy. Checked live (comments
	// stripped): tokens.css and base.css both name fonts.googleapis.com in
	// prose, on purpose, to say it is NOT used - TestNoFontIsFetchedFromThe
	// Network (font_test.go) already holds every served asset to that same
	// live/comment distinction, across the page rather than one file, so
	// this narrows to what TOR-227 specifically could have reintroduced: an
	// actual @import statement anywhere in the stylesheet.
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	if strings.Contains(live, "@import") {
		t.Error("the served stylesheet contains an @import outside a comment - TOR-225 already " +
			"embeds both faces as local woff2 subsets, so the patch's own @import is scaffolding, " +
			"not part of the design, and must be dropped rather than kept as a fallback")
	}
}

// TestLightboxControlsOverThePictureCarryTheirOwnGround computes TOR-122's
// finding rather than restating it. That ticket measured that no single
// colour is legible against every frame - the close button sat near-invisible
// on the bright top edge of a snow shot - and the answer was a ground under
// the control. TOR-227 splits the two controls apart rather than treating
// them alike: the close control moves onto an OPAQUE fill (--accent, the same
// filled-label-with-dark-text motif the zoom pill wears at 100%), which
// blocks whatever picture is under it outright rather than compositing with
// it, so there is no "worst case picture" left to test against - the pair is
// checked directly. The caption stays translucent, still over arbitrary
// footage, so it still needs the worst-case check: composited on the
// brightest ground a frame can be, pure white.
func TestLightboxControlsOverThePictureCarryTheirOwnGround(t *testing.T) {
	css := stylesheet(t)
	root := block(t, css, ":root {")

	closeBtn := block(t, css, ".lightbox-close {")
	if got := closeBtn["background"]; !strings.Contains(got, "var(--accent)") {
		t.Errorf(".lightbox-close background is %q, want var(--accent) - the opaque filled "+
			"control TOR-227 gives it, over the picture but no longer through it", got)
	}
	if got := closeBtn["color"]; !strings.Contains(got, "var(--plate-ink)") {
		t.Errorf(".lightbox-close color is %q, want var(--plate-ink) - dark ink on a filled "+
			"accent control, the zoom pill's own motif at 100%%", got)
	}
	if v, ok := closeBtn["opacity"]; ok {
		t.Errorf(".lightbox-close declares opacity: %q on top of its own fill - opacity "+
			"multiplies against whatever the token already measures (TOR-158)", v)
	}
	accent := hexToken(t, root, "--accent")
	plateInk := hexToken(t, root, "--plate-ink")
	if ratio := contrastRatio(plateInk, accent); ratio < 3.0 {
		t.Errorf("--plate-ink (%s) over --accent (%s), .lightbox-close's own opaque fill, is "+
			"%.2f:1, want >= 3.0 - a filled UI control's floor", plateInk, accent, ratio)
	}

	caption := block(t, css, ".lightbox-caption {")
	if got := caption["background"]; !strings.Contains(got, "var(--caption-fade)") {
		t.Errorf(".lightbox-caption background is %q, want var(--caption-fade) - the gradient "+
			"wash that lets the picture show through above the text and holds a ground under "+
			"it, TOR-122's own finding still applying here", got)
	}
	if v, ok := caption["opacity"]; ok {
		t.Errorf(".lightbox-caption declares opacity: %q on top of its own gradient - opacity "+
			"multiplies against whatever the token already measures, and the pair reads dimmer "+
			"than either (.compare-keys' own comment, TOR-158)", v)
	}
	ink := hexToken(t, root, "--ink")
	ground := rgbaOverWhite(t, root, "--caption-ground")
	if ratio := contrastRatio(ink, ground); ratio < 4.5 {
		t.Errorf("--ink (%s) over --caption-ground composited on a blown-out white frame (%s) "+
			"is %.2f:1, want >= 4.5 - the opaque part of the caption's own fade, which is what "+
			"the text actually sits on", ink, ground, ratio)
	}
}

// TestLightboxViewIsTheClippedWindowBoundedByThePanelsOwnTokens is rule 4's
// structural half and the one place the panel's arithmetic lives.
//
// overflow: hidden is what makes "the picture must never spill outside the
// popup" true whatever app.js computes - it cannot be got wrong by a bad
// clamp, only by deleting this declaration. And the maximum the picture may
// be drawn at is stated here, in terms of the panel's own padding, strips and
// gaps, because app.js reads the resolved number back off the element: a
// maximum written as a bare 88vw (which is what .lightbox img carried before
// this ticket) would drift out of step with the panel around it the first
// time the padding changed.
func TestLightboxViewIsTheClippedWindowBoundedByThePanelsOwnTokens(t *testing.T) {
	css := stylesheet(t)

	view := block(t, css, ".lightbox-view {")
	if got := view["overflow"]; got != "hidden" {
		t.Errorf(".lightbox-view overflow is %q, want hidden - it is what makes rule 4 "+
			"structural rather than a promise about app.js's arithmetic", got)
	}
	panel := block(t, css, ".lightbox {")
	for _, axis := range []struct{ prop, viewport string }{
		{"max-width", "92vw"},
		{"max-height", "92vh"},
	} {
		got, ok := view[axis.prop]
		if !ok {
			t.Errorf(".lightbox-view declares no %s - app.js measures this to decide the fit, "+
				"so with no ceiling the panel would size itself to the picture's own pixels",
				axis.prop)
			continue
		}
		if !strings.Contains(got, axis.viewport) {
			t.Errorf(".lightbox-view %s is %q, want it bounded by %s like the panel itself",
				axis.prop, got, axis.viewport)
		}
		// Every token the panel declares for its own chrome on this axis has
		// to be subtracted here, or the panel overflows its own max and
		// drops a label strip onto the backdrop.
		for _, tok := range []string{"--lb-pad", "--lb-bar", "--lb-keys", "--lb-gap"} {
			if _, declared := panel[tok]; !declared {
				t.Errorf(".lightbox declares no %s - .lightbox-view's %s subtracts it, and "+
					"app.js reads the result off the element", tok, axis.prop)
				continue
			}
			if axis.prop == "max-width" && tok != "--lb-pad" {
				continue // only the ring costs width; the strips are full-width rows
			}
			if !strings.Contains(got, "var("+tok+")") {
				t.Errorf(".lightbox-view %s is %q and never subtracts var(%s) - the panel's "+
					"own arithmetic and this ceiling have to be the same arithmetic",
					axis.prop, got, tok)
			}
		}
	}
	// The old ceiling, gone: it capped the picture at 88vw/80vh, which at
	// 100% would silently crop a 2048-wide frame down to something else.
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	if regexp.MustCompile(`\.lightbox img \{[^}]*max-width:\s*88vw`).MatchString(live) {
		t.Error(".lightbox img still carries max-width: 88vw - the picture's drawn size is " +
			"computed now (app.js), and a leftover viewport cap would quietly override the " +
			"100% state")
	}
}

// TestLightboxPanelClipsItsOwnOverflow is TOR-177's guard: a <dialog>
// defaults to overflow: auto, TOR-172 only ever put overflow: hidden on
// .lightbox-view (the picture's window, one level in), and nobody had put
// anything on the PANEL itself - so the dialog quietly fell back to its own
// default, and a 1px/13px non-real overflow (from a chamfer-stroke
// pseudo-element TOR-227 later removed along with the rest of TOR-172's
// brackets; framepanel.css's own history has the arithmetic) was enough to
// summon scrollbars that then never went away, because each one ate space
// and made the same content
// overflow more. A browser check alone would not catch this coming back -
// only a real render shows a scrollbar - so this reads the declaration that
// makes it structurally impossible instead.
func TestLightboxPanelClipsItsOwnOverflow(t *testing.T) {
	css := stylesheet(t)

	panel := block(t, css, ".lightbox {")
	got, ok := panel["overflow"]
	if !ok {
		t.Fatal(".lightbox declares no overflow - a <dialog> defaults to overflow: auto, so " +
			"with nothing here the panel can scroll itself the moment its content measures a " +
			"pixel wider or taller than its own client box, which is exactly TOR-177's bug")
	}
	if got != "hidden" && got != "clip" {
		t.Errorf(".lightbox overflow is %q, want hidden or clip - anything else (starting with "+
			"the dialog's own default, auto) lets the panel grow scrollbars of its own, which "+
			"TOR-172's rule 4 (nothing may leave the panel) treats as the rule failing out loud",
			got)
	}

	// The comment recording WHY this declaration exists, not just that it
	// does - TOR-177 asked specifically for this, so the next person does not
	// re-discover that a dialog defaults to auto by reintroducing the bug.
	// Read from the raw (comment-bearing) text, right where the declaration
	// sits, rather than from the stripped `live` text the other tests here
	// use to check selectors survive - this one is checking the comment
	// itself is still there.
	i := strings.Index(css, ".lightbox {")
	if i < 0 {
		t.Fatal("app.css has no \".lightbox {\" rule")
	}
	end := strings.Index(css[i:], "\n}\n")
	if end < 0 {
		t.Fatal("the \".lightbox {\" rule is never closed")
	}
	ruleText := css[i : i+end]
	if !strings.Contains(ruleText, "overflow: auto") && !strings.Contains(ruleText, "defaults to auto") {
		t.Error(".lightbox's overflow: hidden carries no comment saying a dialog defaults to " +
			"auto - that is the whole reason this bug shipped unnoticed once, and TOR-177 asked " +
			"for the comment specifically so the next person does not rediscover it")
	}

	// TOR-172's own clip, one level in, untouched: the panel's overflow:
	// hidden is a second, structural guard, not a replacement for the
	// picture's own window clipping itself.
	view := block(t, css, ".lightbox-view {")
	if got := view["overflow"]; got != "hidden" {
		t.Errorf(".lightbox-view overflow is %q, want hidden - TOR-177 must not have loosened "+
			"TOR-172's own clamp while fixing the panel's", got)
	}
}

// TestLightboxScalingAndPanAreWiredInTheServedScript reads frame-panel.js as
// served text - TOR-192 moved the panel's behaviour into its own custom
// element, so this is where the four rules now live - and what it guards is
// that each rule still has code answering for it, plus the two things easiest
// to lose in an edit: the clamp's far bound, and the arrow keys'
// preventDefault.
//
// It cannot tell whether the clamp is CORRECT. Only a browser can, by panning
// to each edge and looking for a gutter, which is what TOR-172's and TOR-192's
// own reports record.
func TestLightboxScalingAndPanAreWiredInTheServedScript(t *testing.T) {
	js := framePanelJS(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(js, "")
	live = regexp.MustCompile(`(?m)//[^\n]*`).ReplaceAllString(live, "")

	// Comments are stripped above for a reason worth stating: the module's
	// header explains rule 4 by NAMING `window.innerWidth` as the thing not to
	// write, and mentions Escape while explaining why Escape is absent from the
	// arrow table. Both would satisfy a substring check that ran over the raw
	// text, so both checks below would pass on prose alone.

	// RULES 1 AND 2: one expression, and the 1 is the whole of "never
	// upscale". Without it a 320-wide frame is blown up to fill the panel.
	layout := jsMethod(t, live, "layout")
	if !strings.Contains(layout, "Math.min(1, avail.w / this.natW, avail.h / this.natH)") {
		t.Error("layout() no longer caps the fit factor at 1 alongside the two axis " +
			"ratios - the cap is rule 1 (a picture that fits is drawn at 100%, and a small " +
			"frame is never upscaled) and the ratios are rule 2")
	}
	if !strings.Contains(layout, "this.clampPan();") {
		t.Error("layout() does not re-clamp the pan - a window resize changes the " +
			"window's size, and an offset that was legal at the old size shows a gutter at " +
			"the new one")
	}

	// RULE 4's second half. Both bounds, on both axes, or an edge leaks.
	clamp := jsMethod(t, live, "clampPan")
	for _, want := range []string{
		"Math.min(0, this.boxW - this.drawW)",
		"Math.min(0, this.boxH - this.drawH)",
		"this.x = Math.min(0, Math.max(minX, this.x));",
		"this.y = Math.min(0, Math.max(minY, this.y));",
	} {
		if !strings.Contains(clamp, want) {
			t.Errorf("clampPan does not contain %q - the pan offset has to be held to "+
				"[box - drawn, 0] on BOTH axes, and the Math.min(0, ...) on the far bound is "+
				"what stops a picture drawn narrower than the window from panning positive "+
				"and opening a gutter down the left edge", want)
		}
	}

	// Nothing may move the picture without coming through the clamp.
	for _, fn := range []string{"panFromPointer", "panBySteps", "toggleZoom"} {
		body := jsMethod(t, live, fn)
		if !strings.Contains(body, "this.clampPan()") && !strings.Contains(body, "this.layout()") {
			t.Errorf("%s writes the pan without going through clampPan() - rule 4 has one "+
				"enforcement point on purpose", fn)
		}
	}

	// RULE 3, both halves: the mouse's position maps to the offset, and the
	// arrow keys step it. The listeners are registered in wire() (TOR-205
	// moved this out of connectedCallback, which now only calls it - see
	// framepaneldom_test.go for that move itself) against instance-bound
	// handlers, which is what lets disconnectedCallback take them off again -
	// so the assertion names the bound field rather than the method, because
	// that is what is actually handed to addEventListener.
	wiring := jsMethod(t, live, "wire")
	if !strings.Contains(wiring, `this.view.addEventListener("pointermove", this.onPointerMove)`) {
		t.Error(`wire() does not map pointermove to the pan - "moving the mouse" ` +
			"pans the picture, with no button held, which is what the rules asked for")
	}
	if !strings.Contains(wiring, `this.img.addEventListener("click", this.onImgClick)`) {
		t.Error("wire() does not zoom on a click on the picture - and it has to " +
			"be the picture, not the panel: the close button and the caption sit over it, " +
			"and a handler on the panel would turn a click aimed at either into a zoom")
	}
	// Every listener added must be removed, or a resize handler holding a
	// reference to a detached element keeps it alive and keeps measuring it.
	// window is the one that genuinely leaks; the rest are checked as a pair
	// so the two lists cannot drift.
	teardown := jsMethod(t, live, "disconnectedCallback")
	if !strings.Contains(teardown, `window.removeEventListener("resize", this.onResize)`) {
		t.Error("disconnectedCallback does not take the resize listener off window - it is " +
			"the one listener that outlives the element's own DOM, so it is the one that " +
			"keeps a detached panel alive and being measured")
	}
	for _, h := range []string{
		"onImgLoad", "onClose", "onImgClick", "onPointerMove",
		"onViewKeydown", "onCloseClick", "onBackdropClick", "onDialogKeydown", "onResize",
	} {
		if !strings.Contains(wiring, "this."+h) {
			t.Errorf("wire() never uses this.%s - a bound handler nothing "+
				"registers is either dead weight or a listener that silently stopped "+
				"being attached", h)
		}
		if !strings.Contains(teardown, "this."+h) {
			t.Errorf("disconnectedCallback never removes this.%s - it was added in "+
				"wire(), so an element moved in the DOM would accumulate a "+
				"second copy of this listener", h)
		}
	}

	keys := jsMethod(t, live, "dialogKeydown")
	if !strings.Contains(keys, "ARROWS[event.key]") {
		t.Error("the panel's keydown handler no longer reads ARROWS - the arrow " +
			"keys are how this pans without a mouse")
	}
	if !strings.Contains(keys, "event.preventDefault();") {
		t.Error("the panel's keydown handler does not preventDefault - a modal <dialog> " +
			"does NOT stop the document behind it from scrolling, so an arrow key it " +
			"declines scrolls the page under the backdrop")
	}
	if strings.Contains(keys, "Escape") {
		t.Error("the panel's keydown handler mentions Escape - the dialog closes itself " +
			"on Escape for free, and a handler that touches it is how that gets lost")
	}
	if !strings.Contains(live, "this.zoomReadout.textContent") {
		t.Error("frame-panel.js never writes this.zoomReadout.textContent - the readout is " +
			"where the zoom state is said in words, next to the cursor that says it in shape")
	}
	if !strings.Contains(live, "dataset.zoom") {
		t.Error("frame-panel.js never sets the panel's dataset.zoom - every chrome rule " +
			"that changes with the zoom is keyed on that attribute")
	}

	// open() is the element's whole API, and the one thing app.js is allowed
	// to call. A panel that never showModal()s is a panel that cannot appear.
	open := jsMethod(t, live, "open")
	for _, want := range []string{"this.dialog.showModal();", "this.layout();"} {
		if !strings.Contains(open, want) {
			t.Errorf("open() does not contain %q - it is the only entry point the page has "+
				"into this panel, and layout() after showModal is what covers a picture "+
				"already decoded in the cache, which is the usual case here", want)
		}
	}

	// The panel's arithmetic has ONE home, and it is framepanel.css:
	// availableBox asks the browser what the stylesheet's own maximum came to
	// rather than keeping a second copy of the numbers here.
	avail := jsMethod(t, live, "availableBox")
	if !strings.Contains(avail, "getBoundingClientRect()") {
		t.Error("availableBox no longer measures the element - it exists so the panel's " +
			"padding and strips are stated once, in framepanel.css, instead of twice")
	}
	if strings.Contains(live, "innerWidth") || strings.Contains(live, "innerHeight") {
		t.Error("frame-panel.js computes the viewport itself - that is the copy of " +
			"framepanel.css's arithmetic availableBox exists to avoid, and the two drift " +
			"apart silently")
	}

	// The element has to be REGISTERED, natively and with no bundler, or the
	// <frame-panel> in the page is an unknown tag and every method above is
	// unreachable code.
	if !strings.Contains(live, `customElements.define("frame-panel", FramePanel)`) {
		t.Error("frame-panel.js never calls customElements.define(\"frame-panel\", ...) - " +
			"without it the tag in index.html is inert, connectedCallback never runs, and " +
			"clicking a frame throws on a null panel")
	}
}

// TestLightboxMarkupHoldsTheWindowAndItsChrome guards the shape framepanel.css
// and frame-panel.js both assume: the clipped window exists, the picture and
// both controls laid over it are INSIDE it (so the controls stay put while the
// picture pans beneath them, and the clip catches everything), and the label
// tab with its zoom readout is above it in the panel's own strip.
//
// Since TOR-192 it also guards the WRAPPER, which is the most breakable thing
// on this page and the least visible. frame-panel.js finds every part above
// with this.querySelector, so the markup has to be INSIDE the <frame-panel>
// element - and app.js reaches the panel as document.querySelector(
// "frame-panel"). Delete the wrapper and the tag is gone, the element never
// upgrades, connectedCallback never runs, el.framePanel is null, and the first
// click on a frame throws. Every other test in this file would stay green,
// because the dialog and all its ids would still be exactly where they were.
func TestLightboxMarkupHoldsTheWindowAndItsChrome(t *testing.T) {
	html, err := embedded.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("reading the embedded index.html: %v", err)
	}
	page := string(html)

	for _, needle := range []string{
		`id="lightbox-view"`,
		`class="lightbox-view"`,
		`id="lightbox-zoom"`,
		`class="lightbox-tab"`,
		`class="lightbox-plate"`,
		`class="lightbox-keys"`,
	} {
		if !strings.Contains(page, needle) {
			t.Errorf("index.html has no %s - framepanel.css styles it and frame-panel.js "+
				"reaches for it", needle)
		}
	}

	// THE WRAPPER, AND THE DIALOG BEING INSIDE IT. Both, because either alone
	// passes while the panel is dead: a <frame-panel> with the dialog outside
	// it upgrades fine, and since TOR-205 that no longer throws on the spot -
	// wire() bails quietly and waits, because a part missing there COULD be a
	// subtree still arriving. This one never will (the dialog is not coming),
	// so it fails loudly SETTLE_TIMEOUT_MS later with "no dialog inside the
	// element" instead - still loud, just not synchronous. And a dialog with
	// no wrapper leaves app.js holding
	// null.
	wrap := strings.Index(page, "<frame-panel>")
	wrapEnd := strings.Index(page, "</frame-panel>")
	if wrap < 0 || wrapEnd < 0 {
		t.Fatalf("index.html has no <frame-panel> element (open=%d close=%d) - the panel's "+
			"behaviour is a custom element now, so without the tag nothing registers it "+
			"against any markup and clicking a frame throws on a null panel", wrap, wrapEnd)
	}
	if dialog := strings.Index(page, `<dialog id="lightbox"`); dialog < wrap || dialog > wrapEnd {
		t.Errorf("the lightbox <dialog> is at %d, outside <frame-panel> (%d..%d) - "+
			"frame-panel.js finds every part with this.querySelector, so markup outside "+
			"the element is markup it cannot see", dialog, wrap, wrapEnd)
	}

	view := strings.Index(page, `id="lightbox-view"`)
	if view < 0 {
		t.Fatal("index.html has no #lightbox-view to check the order of")
	}
	end := strings.Index(page[view:], "</div>")
	if end < 0 {
		t.Fatal("#lightbox-view is never closed")
	}
	inside := page[view : view+end]
	for _, needle := range []string{`id="lightbox-img"`, `id="lightbox-close"`, `id="lightbox-caption"`} {
		if !strings.Contains(inside, needle) {
			t.Errorf("%s is not inside #lightbox-view - the window is what clips the picture "+
				"and what the controls laid over it are positioned against; outside it they "+
				"drift as the panel resizes", needle)
		}
	}
	// The tab rides the panel's top strip, above the window - on the panel's
	// own ground, where its contrast is a number app.css can be held to,
	// rather than over footage where nothing can be.
	if tab := strings.Index(page, `class="lightbox-tab"`); tab < 0 || tab > view {
		t.Errorf("the label tab is not above #lightbox-view in the markup (tab=%d view=%d) - "+
			"it belongs in the panel's top strip, off the picture", tab, view)
	}
}

// TestFramePanelPartLookupMatchesMarkup is TOR-227 criterion 2's guard for
// the .lightbox-marks -> .lightbox-plate rename: not a grep for the old name
// in the served assets (which is satisfied the moment the CSS selector is
// gone, whether or not the JS side was ever touched to match), but one that
// ties frame-panel.js's own this.querySelector calls in wire() to the
// classes and ids index.html actually carries inside <frame-panel>. A rename
// done on one side and missed on the other leaves wire() looking for a
// selector the markup does not have - since TOR-205 that does not throw on
// the spot, it bails quietly into awaitParts() and only fails loudly
// SETTLE_TIMEOUT_MS later, which is exactly the failure mode this ticket's
// own description warns does not announce itself the ordinary way.
func TestFramePanelPartLookupMatchesMarkup(t *testing.T) {
	js := framePanelJS(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(js, "")
	live = regexp.MustCompile(`(?m)//[^\n]*`).ReplaceAllString(live, "")
	wiring := jsMethod(t, live, "wire")

	selRe := regexp.MustCompile(`this\.querySelector\("([^"]+)"\)`)
	selectors := selRe.FindAllStringSubmatch(wiring, -1)
	if len(selectors) == 0 {
		t.Fatal("wire() calls this.querySelector nowhere this regex can find - the scan is " +
			"broken, not the JS")
	}

	html, err := embedded.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("reading the embedded index.html: %v", err)
	}
	page := string(html)
	wrap := strings.Index(page, "<frame-panel>")
	wrapEnd := strings.Index(page, "</frame-panel>")
	if wrap < 0 || wrapEnd < 0 {
		t.Fatal("index.html has no <frame-panel> element to look for wire()'s parts inside")
	}
	inside := page[wrap:wrapEnd]

	for _, m := range selectors {
		sel := m[1]
		var needle string
		switch {
		case strings.HasPrefix(sel, "#"):
			needle = `id="` + sel[1:] + `"`
		case strings.HasPrefix(sel, "."):
			needle = `class="` + sel[1:] + `"`
		default:
			t.Fatalf("wire() queries %q, which this test does not know how to look for in "+
				"markup - extend the switch above rather than skip a selector it cannot check", sel)
		}
		if !strings.Contains(inside, needle) {
			t.Errorf("wire() calls this.querySelector(%q), but <frame-panel> in index.html has "+
				"no %s - a rename done on one side and missed on the other wires nothing: "+
				"wire() bails quietly (TOR-205) and only fails loudly ten seconds later", sel, needle)
		}
	}

	// The reverse direction, so a part renamed only in the markup (JS left
	// pointing at the old name) is caught here too, not just the other way
	// round: every part wire() actually wires must be one of the selectors
	// just checked - nothing else in the switch above would have a chance to
	// run against a class this loop never saw.
	if !strings.Contains(wiring, `this.plate = this.querySelector(".lightbox-plate")`) {
		t.Error(`wire() no longer reads this.plate from this.querySelector(".lightbox-plate") - ` +
			"TOR-227 makes the plate a required part, tied to the markup the same way the other " +
			"six already are, so a rename missed in either place fails through this same mechanism")
	}
}

// TestTheExportCarriesTheRenamedPlate covers the two files under
// .design-sync/export/ that carry the panel's markup without running
// frame-panel.js, so no part lookup can tie them to the served page.
//
// The handoff named three call sites - index.html, the part lookup in
// frame-panel.js, FramePanel.html - and that list was wrong twice. The part
// lookup did not exist (TOR-227 created it, which is what makes the plate a
// required part), and FramePanel.jsx, the React bridge the export mounts, was
// missing from it entirely and shipped the old name. Criterion 2 asks for a
// guard that fails "if any one of them is left behind", so this one is keyed
// off the FILES that carry the markup rather than off that list: a third
// export file with a .lightbox-* element joins the table and is covered.
//
// Why it matters beyond tidiness: the plate is a required part now, so a
// bridge still naming .lightbox-marks renders a panel wire() cannot complete.
// TOR-205 made that failure quiet and late - awaitParts() bails, observes, and
// throws only at SETTLE_TIMEOUT_MS - which is exactly the kind of breakage a
// cheap file check should catch instead.
func TestTheExportCarriesTheRenamedPlate(t *testing.T) {
	const dir = "../../.design-sync/export/components/panels/FramePanel/"
	for _, f := range []struct{ name, attr string }{
		{"FramePanel.html", "class"},    // the static card humans pick from
		{"FramePanel.jsx", "className"}, // the bridge a design actually mounts
	} {
		b, err := os.ReadFile(dir + f.name)
		if err != nil {
			t.Fatalf("reading %s%s: %v - one of the two export files that carry the "+
				"panel's markup", dir, f.name, err)
		}
		page := string(b)
		if want := f.attr + `="lightbox-plate"`; !strings.Contains(page, want) {
			t.Errorf("%s has no %s - the export still names the part something "+
				"framepanel.css no longer styles and wire() cannot find", f.name, want)
		}
		// Only on the element itself: a comment explaining the rename is the
		// point of keeping the old name in the file at all.
		if got := f.attr + `="lightbox-marks"`; strings.Contains(page, got) {
			t.Errorf("%s still carries %s on an element - the rename was missed here, "+
				"not merely mentioned in a comment", f.name, got)
		}
	}
}

// ---- TOR-169: Save .torrent moves up to sit level with the name. ----

// TestSaveTorrentSitsInTheHeaderBesideCancel guards the move itself. Save
// .torrent used to live two blocks below the header, inside .torrent-actions,
// after .torrent-summary. It now belongs in the header's own
// .run-detail-header-actions group, ahead of Cancel - and .torrent-actions
// must no longer contain the save link at all, or the control would render
// twice.
//
// This reads app.js as served text, the same way
// TestLightboxScalingAndPanAreWiredInTheServedScript does: there is no JS
// runner here, so it cannot build the template and inspect the DOM, only
// confirm the markup and its order are what TOR-169 asked for.
func TestSaveTorrentSitsInTheHeaderBesideCancel(t *testing.T) {
	// RETARGETED ONTO run-detail.js BY TOR-195: the header is what the row
	// says about the RUN, so its template went with it. The template is still
	// a string rather than markup in index.html for the reason that module's
	// header sets out - there is one detail per torrent - so this check reads
	// exactly the same way it did.
	js := runDetailJS(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(js, "")
	live = regexp.MustCompile(`(?m)//[^\n]*`).ReplaceAllString(live, "")

	// TOR-258: <div>, not <header> (rundetail-b2.css:24) - the tag changed,
	// the group and its fixed order did not, so this guard now looks for the
	// div and its own close.
	header := strings.Index(live, `'<div class="run-detail-header">'`)
	if header < 0 {
		t.Fatal("run-detail.js has no .run-detail-header template to check")
	}
	headerEnd := strings.Index(live[header:], `"</div>"`)
	if headerEnd < 0 {
		t.Fatal("the .run-detail-header template is never closed")
	}
	headerBlock := live[header : header+headerEnd]

	actionsIdx := strings.Index(headerBlock, `class="run-detail-header-actions"`)
	saveIdx := strings.Index(headerBlock, `class="torrent-save"`)
	sendIdx := strings.Index(headerBlock, `class="torrent-send"`)
	cancelIdx := strings.Index(headerBlock, `class="run-detail-cancel"`)
	if actionsIdx < 0 {
		t.Fatal("the header template has no .run-detail-header-actions group - Save .torrent, " +
			"Send to my client and Cancel each need a fixed slot in it, not their own " +
			"separate pinning")
	}
	if saveIdx < 0 || sendIdx < 0 || cancelIdx < 0 {
		t.Fatalf("the header template is missing torrent-save (index %d), torrent-send (index "+
			"%d) or run-detail-cancel (index %d)", saveIdx, sendIdx, cancelIdx)
	}
	// SEND JOINED THE GROUP IN TOR-232 and sits between the two, which is
	// where the two things you can do WITH the .torrent end up adjacent.
	// Cancel is still last, and that half is unchanged rather than merely
	// still true: it is flush against the header's own right edge, and the
	// group is `position: sticky` there, so anything after it would move the
	// one control whose position TOR-169 fixed.
	if !(actionsIdx < saveIdx && saveIdx < sendIdx && sendIdx < cancelIdx) {
		t.Errorf("the header's controls are not in the order .run-detail-header-actions, "+
			"torrent-save, torrent-send, run-detail-cancel (actions=%d save=%d send=%d "+
			"cancel=%d) - Cancel has to come last so it stays flush against the header's "+
			"own right edge regardless of the two beside it",
			actionsIdx, saveIdx, sendIdx, cancelIdx)
	}
	if !strings.Contains(headerBlock, `class="run-detail-cancel" type="button" data-idle>`) {
		t.Error(`Cancel's template markup does not start with data-idle - it must not start ` +
			`hidden via the [hidden] attribute, or its box leaves the flow and Save slides over ` +
			`to take its place the moment a run is not cancellable`)
	}

	actionsBlockStart := strings.Index(live, `'<p class="torrent-actions" hidden>'`)
	if actionsBlockStart < 0 {
		t.Fatal("run-detail.js has no .torrent-actions template to check")
	}
	actionsBlockEnd := strings.Index(live[actionsBlockStart:], `'</p>'`)
	if actionsBlockEnd < 0 {
		t.Fatal("the .torrent-actions template is never closed")
	}
	actionsBlock := live[actionsBlockStart : actionsBlockStart+actionsBlockEnd]
	// BOTH CONTROLS ARE IN THE HEADER NOW, and neither may also render here:
	// Save moved up in TOR-169 and Send followed in TOR-232, so a copy left
	// behind is the same control on screen twice. What is left in this
	// paragraph is the note and only the note.
	for _, moved := range []string{"torrent-save", "torrent-send"} {
		if strings.Contains(actionsBlock, moved) {
			t.Errorf(".torrent-actions still contains %s - it moved into the pinned header "+
				"group and must not also render here, or the same control shows twice", moved)
		}
	}
	if !strings.Contains(actionsBlock, "torrent-note") {
		t.Error(".torrent-actions has lost torrent-note. The note is the whole of what is " +
			"left below the header - the one confirmation a send can have, since nothing " +
			"here can watch a torrent client pick a file up - so an empty paragraph is " +
			"not what this move was supposed to leave behind")
	}
}

// TestSaveAndCancelStayPinnedRegardlessOfEachOther is TOR-169's CSS half.
// Cancel is reserved rather than removed when it does not apply, so Save's
// own position beside it never depends on whether a cancellable run is what
// is currently showing (see .run-detail-cancel[data-idle]'s own comment),
// and the whole group tracks the table's visible scrollport rather than the
// row's full width, which .run-table-wrap's overflow-x: auto (TOR-157) can
// make wider than the pane.
func TestSaveAndCancelStayPinnedRegardlessOfEachOther(t *testing.T) {
	css := stylesheet(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")

	actions := block(t, css, ".run-detail-header-actions {")
	if got := actions["margin-left"]; got != "auto" {
		t.Errorf(".run-detail-header-actions margin-left is %q, want auto - it has to sit flush "+
			"against the header's own right edge when there is nothing to scroll", got)
	}
	if got := actions["position"]; got != "sticky" {
		t.Errorf(".run-detail-header-actions position is %q, want sticky - margin-left: auto alone "+
			"pins the group to the ROW's own right edge, which .run-table-wrap's overflow-x: auto "+
			"can put off screen; sticky is what keeps it on the visible pane instead, the same "+
			"primitive .run-grid-head-row already uses on the vertical axis", got)
	}
	if got := actions["right"]; got != "0" {
		t.Errorf(".run-detail-header-actions right is %q, want 0 - the edge sticky measures the "+
			"scrollport against", got)
	}

	if !regexp.MustCompile(`(?s)\.run-detail-cancel\[data-idle\]\s*\{[^}]*visibility:\s*hidden`).MatchString(live) {
		t.Error("no .run-detail-cancel[data-idle] { visibility: hidden } rule - an idle Cancel " +
			"has to keep its box in the flow (visibility, not [hidden]'s display: none) or Save " +
			"slides sideways into the space it leaves the moment Cancel stops applying")
	}
	if regexp.MustCompile(`(?s)\.run-detail-cancel\[data-idle\]\s*\{[^}]*display:\s*none`).MatchString(live) {
		t.Error(".run-detail-cancel[data-idle] sets display: none - that removes Cancel from the " +
			"flow, which is exactly what reserving its box with visibility was meant to avoid")
	}
}

// TestTheConcatenationOrderIsThePagesOwn is what the split made necessary,
// and it defends a claim that was until now only WRITTEN DOWN.
//
// While there was one app.css, "later in the file wins" was a fact about the
// file, and tick_test.go's byte-offset assertion could read it directly. The
// split (TOR-189 for :root, TOR-190 for the rest) moved the cascade's second
// axis out of the stylesheet and into index.html: the order of its <link>
// elements now decides which of two equal-specificity rules in DIFFERENT
// files wins, and stylesheet() reproduces that order from a hand-written
// list, stylesheetFiles, so the tests can keep reading one text.
//
// stylesheetFiles' own comment asserts it is "in the exact order index.html
// links them", and nothing checked that. A list that silently disagrees with
// the page is the worst of the available failures: every CSS test keeps
// passing, tick_test.go's byte-offset comparison still returns two numbers
// and still compares them - against a concatenation the browser never builds.
// That is the same defect one level up as the one tick_test.go's cursor block
// was rewritten to remove: an assertion whose message promises a guarantee it
// does not provide.
//
// So the page is the source of truth and the list is checked against it,
// rather than the two being maintained in parallel and hoped to agree.
func TestTheConcatenationOrderIsThePagesOwn(t *testing.T) {
	html, err := embedded.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("reading the embedded index.html: %v", err)
	}

	// Matched in document order, which is the only order that matters here -
	// FindAllStringSubmatch returns matches left to right, so the resulting
	// slice IS the cascade order the browser applies.
	re := regexp.MustCompile(`<link[^>]+rel="stylesheet"[^>]+href="([^"]+)"`)
	var linked []string
	for _, m := range re.FindAllStringSubmatch(string(html), -1) {
		linked = append(linked, m[1])
	}

	if len(linked) == 0 {
		t.Fatal("index.html links no stylesheet at all - either the page stopped " +
			"styling itself or this test's regex stopped matching the markup; " +
			"both are failures, and a silent pass here would hide either")
	}

	if len(linked) != len(stylesheetFiles) {
		t.Fatalf("index.html links %d stylesheets %v, stylesheetFiles has %d %v; "+
			"every CSS test reads the concatenation of the latter, so a file the "+
			"page loads and this list omits is a file no test looks at",
			len(linked), linked, len(stylesheetFiles), stylesheetFiles)
	}

	for i, href := range linked {
		if href != stylesheetFiles[i] {
			t.Errorf("index.html loads %q at position %d, stylesheetFiles has %q there; "+
				"at equal specificity the later file wins, so a list in a different "+
				"order than the page builds a cascade the browser never applies - and "+
				"tick_test.go's byte-offset assertion would then compare offsets "+
				"inside a fiction and pass\nlinked: %v\nlist:   %v",
				href, i, stylesheetFiles[i], linked, stylesheetFiles)
		}
	}
}

// exportStylesheetPath is .design-sync/export/styles.css, relative to this
// package's directory (internal/web). It is read from DISK rather than
// through embedded.ReadFile, on purpose: internal/web's //go:embed directive
// only reaches internal/web/assets (assets.go), and .design-sync/export
// sits outside that tree entirely - it is never compiled into the binary at
// all. So there is no embedded copy this test could reach for even if it
// wanted to; reading the repo-root-relative path is not a shortcut around
// the embedded FS, it is the only FS this file is ever on.
const exportStylesheetPath = "../../.design-sync/export/styles.css"

// TestExportStylesheetOrderMatchesThePage is TestTheConcatenationOrderIsThePagesOwn's
// argument, one hop further out.
//
// That test holds stylesheetFiles - the Go test helper's idea of the load
// order - to index.html, because a hand-written list silently disagreeing
// with the page would leave every CSS test green while comparing a
// concatenation the browser never builds. .design-sync/export/styles.css's
// @import list is a THIRD copy of that same order, and it answers to a
// stricter reader than either: a rendered design receives ONLY this file's
// transitive @import closure and nothing else torpeek ships - not
// index.html, not stylesheetFiles, not the four rule pairs' own comments
// explaining why order matters. If this list drops a file or reorders one,
// the design agent building against it never sees the file this repo's own
// tests keep green, and never sees the cascade this repo's own tests defend
// - not because the design is wrong, but because it was handed a stylesheet
// this project never actually serves. TOR-208 grew the export from three
// files to eight and left this exact gap open (recorded in
// .design-sync/NOTES.md as "A GAP WORTH KNOWING"); this closes it the same
// way TestTheConcatenationOrderIsThePagesOwn closed the first one - by
// reading the order back from its source rather than hoping a second list
// kept up with it.
func TestExportStylesheetOrderMatchesThePage(t *testing.T) {
	html, err := embedded.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("reading the embedded index.html: %v", err)
	}

	re := regexp.MustCompile(`<link[^>]+rel="stylesheet"[^>]+href="([^"]+)"`)
	var linked []string
	for _, m := range re.FindAllStringSubmatch(string(html), -1) {
		linked = append(linked, m[1])
	}
	if len(linked) == 0 {
		t.Fatal("index.html links no stylesheet at all - either the page stopped " +
			"styling itself or this test's regex stopped matching the markup; " +
			"both are failures, and a silent pass here would hide either")
	}

	css, err := os.ReadFile(exportStylesheetPath)
	if err != nil {
		t.Fatalf("reading %s from disk: %v - this file is NOT embedded "+
			"(internal/web's //go:embed directive only reaches internal/web/assets), "+
			"so there is no embedded.ReadFile call that could ever reach it; a design "+
			"gets it by whatever uploads .design-sync/export, never by anything this "+
			"binary serves", exportStylesheetPath, err)
	}

	importRe := regexp.MustCompile(`@import\s+url\("([^"]+)"\)`)
	var imported []string
	for _, m := range importRe.FindAllStringSubmatch(string(css), -1) {
		imported = append(imported, m[1])
	}
	if len(imported) == 0 {
		t.Fatalf("%s has no @import at all - either the export stopped shipping "+
			"styles or this test's regex stopped matching its own @import lines",
			exportStylesheetPath)
	}

	if len(imported) != len(linked) {
		importedSet := make(map[string]bool, len(imported))
		for _, name := range imported {
			importedSet[name] = true
		}
		var missing []string
		for i, href := range linked {
			if !importedSet[href] {
				missing = append(missing, fmt.Sprintf("%q at position %d", href, i))
			}
		}
		t.Fatalf("index.html links %d stylesheets %v, %s @imports %d %v; missing "+
			"from the export: %v - a rendered design receives ONLY this file's "+
			"transitive @import closure, so a file the page loads and the export's "+
			"list omits ships with its rules simply absent from every design - "+
			"silently, because nothing that renders a design lives in this repo to "+
			"notice",
			len(linked), linked, exportStylesheetPath, len(imported), imported, missing)
	}

	for i, href := range linked {
		if imported[i] != href {
			t.Errorf("index.html loads %q at position %d, %s @imports %q there; "+
				"at equal specificity the later FILE wins, so an @import list in a "+
				"different order than the page builds a cascade no rendered design "+
				"ever gets right - one of the four order-decided rule pairs this "+
				"repo defends would resolve backwards in every design and nothing "+
				"here would know\nlinked:   %v\nimported: %v",
				href, i, exportStylesheetPath, imported[i], linked, imported)
		}
	}
}

// positionDecidedPairs are the rule pairs whose winner is decided by POSITION
// rather than specificity. Each follows the same shape: a GROUPED rule sets a
// value for several controls at once, and a later STANDALONE rule overrides it
// for one of them. Both selectors weigh the same, so only order separates them.
//
// TOR-190's commit message names all four and states that each pair stayed
// inside one file, in its original relative order, so no cross-file load order
// can un-decide it. That statement was true when written and nothing held it
// true afterwards: only the cursor pair had a test (tick_test.go's byte-offset
// assertion), and that one reads stylesheet()'s concatenation, which cannot
// tell "both rules are in filelist.css" from "they are in two files that
// happen to be concatenated in this order".
//
// EACH ANCHOR IS THE RULE'S OWN TEXT, and uniqueness is asserted below rather
// than assumed. The first version of this test anchored on the bare selectors
// `.run-cancel` and `.run-priority`, which was inert: `.run-priority` occurs
// seven times in table.css (:hover, :disabled, :focus-visible), so moving the
// standalone rule to another file left the substring behind and the guard
// passed. A guard that cannot fail is worse than none, so the anchors are the
// full declarations and a match count that is not exactly one fails the test.
var positionDecidedPairs = []struct {
	what     string
	grouped  string
	override string
	breakage string
}{
	{
		what:     "the file picker's cursor",
		grouped:  `.picker-item[data-tick="asked"] .picker-file,`,
		override: `.picker-item[data-detail="true"] > .picker-file { cursor: pointer; }`,
		breakage: "an asked row would look inert while still opening its detail (TOR-181/TOR-182)",
	},
	{
		what:     "the queue arrows' opacity",
		grouped:  ".run-cancel,\n.run-priority {",
		override: ".run-priority { font-size: .7rem; padding: .3rem .15rem; opacity: .45; }",
		breakage: "the arrows would take Cancel's weight, and a control that reads as " +
			"equally weighty as the destructive one beside it is one people hesitate over",
	},
	// The comparison dialog's step font and key hints pairs (originally here)
	// are GONE, not merely renamed, as of TOR-228: pre-type-A, .compare-step
	// alone carried var(--mono) (Flip kept the body font) and .compare-keys
	// alone carried a smaller size than .compare-note, so each needed a
	// later standalone override at equal specificity - exactly the
	// position-decided shape this test guards. Type A unifies both pairs
	// instead: .compare-step and .compare-flip now share one font treatment
	// (mono, uppercase) in a single rule, and .compare-note/.compare-keys
	// share one font treatment in another - see compare.css's own rules.
	// There is no longer a same-specificity override for either pair to
	// un-decide by moving to another file, so there is nothing left here to
	// assert.
}

// TestEveryPositionDecidedPairStaysInOneFile asserts what the split's safety
// rests on. It is deliberately a statement about FILES, not about
// stylesheet()'s concatenated text: within one file the relative order is a
// fact about that file and survives any reordering of index.html, which is
// precisely the property that makes a pair safe. A pair spread across two
// files is not necessarily wrong today - that depends on the link order - but
// it has stopped being decided by anything local, and that is the regression.
func TestEveryPositionDecidedPairStaysInOneFile(t *testing.T) {
	texts := map[string]string{}
	for _, name := range stylesheetFiles {
		b, err := embedded.ReadFile("assets/" + name)
		if err != nil {
			t.Fatalf("reading the embedded %s: %v", name, err)
		}
		texts[name] = string(b)
	}

	// holder returns the one stylesheet containing sel, failing if the count
	// across every served file is anything but exactly one - zero means the
	// rule was renamed or deleted and this guard has quietly stopped guarding;
	// more than one means the anchor is too loose to locate anything.
	holder := func(t *testing.T, what, sel string) string {
		t.Helper()
		var in []string
		total := 0
		for _, name := range stylesheetFiles {
			if n := strings.Count(texts[name], sel); n > 0 {
				in = append(in, name)
				total += n
			}
		}
		if total != 1 {
			t.Errorf("%s: %q matches %d times across %v, want exactly 1 - an anchor that "+
				"matches nothing guards nothing, and one that matches twice cannot say "+
				"where the rule is", what, sel, total, in)
			return ""
		}
		return in[0]
	}

	for _, p := range positionDecidedPairs {
		groupedIn := holder(t, p.what, p.grouped)
		overrideIn := holder(t, p.what, p.override)
		if groupedIn == "" || overrideIn == "" {
			continue
		}

		if groupedIn != overrideIn {
			t.Errorf("%s: the grouped rule is in %s and its override in %s, so which one wins "+
				"is decided by index.html's link order instead of by one file's own "+
				"contents; %s", p.what, groupedIn, overrideIn, p.breakage)
			continue
		}

		css := texts[groupedIn]
		g, o := strings.Index(css, p.grouped), strings.Index(css, p.override)
		if o < g {
			t.Errorf("%s: in %s the override is at byte %d, BEFORE the grouped rule at %d; "+
				"at equal specificity the later rule wins, so the override no longer "+
				"overrides anything and %s", p.what, groupedIn, o, g, p.breakage)
		}
	}
}

// accordionJS returns the embedded accordion.js source. TOR-212 pulled the
// three DOM writes that ARE a disclosure - aria-expanded, the region's
// `hidden` and the row's data-expanded - out of run-table.js and
// file-detail.js, where they stood three times over, into one class.
func accordionJS(t *testing.T) string {
	t.Helper()
	b, err := embedded.ReadFile("assets/accordion.js")
	if err != nil {
		t.Fatalf("reading the embedded accordion.js: %v", err)
	}
	return string(b)
}

// compareDialogJS returns the embedded compare-dialog.js source. TOR-193 moved
// the flipbook's behaviour out of app.js into its own custom element.
func compareDialogJS(t *testing.T) string {
	t.Helper()
	b, err := embedded.ReadFile("assets/compare-dialog.js")
	if err != nil {
		t.Fatalf("reading the embedded compare-dialog.js: %v", err)
	}
	return string(b)
}

// TestTheFlipbookIsWiredInTheServedScript is a guard that did not exist before
// TOR-193, and its absence is the finding worth recording: moving 337 lines -
// the whole of TOR-109's design, its no-partner note included - out of app.js
// into a new module broke not one test. compare_test.go is 541 lines of
// SERVER tests covering the pairing; the front end that draws it had nothing.
//
// So a silent loss was available on every item the ticket listed as
// must-survive, and this is what closes that. It cannot tell whether the
// picture actually holds still on a flip - only a browser can, by measuring
// the same rectangle twice, which TOR-193's report records - but it can catch
// each mechanism being deleted, renamed or regated.
func TestTheFlipbookIsWiredInTheServedScript(t *testing.T) {
	js := compareDialogJS(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(js, "")
	live = regexp.MustCompile(`(?m)//[^\n]*`).ReplaceAllString(live, "")

	// THE FLIP IS A VISIBILITY TOGGLE, not a fetch. Both arms get a src for
	// every position whichever is live, and a src is re-assigned only when it
	// actually changes - that pair of facts is what makes flipping back and
	// forth free, and either one alone does not.
	shot := jsMethod(t, live, "setShot")
	if !strings.Contains(shot, `if (img.getAttribute("src") !== href) img.src = href;`) {
		t.Error("setShot assigns src unconditionally - flipping back and forth would " +
			"re-decode the picture each time, and the whole design rests on the flip " +
			"being a toggle over pixels the browser already has")
	}
	position := jsMethod(t, live, "renderPosition")
	for _, want := range []string{
		"this.setShot(this.shotA, position.a,",
		"this.setShot(this.shotB, position.b,",
	} {
		if !strings.Contains(position, want) {
			t.Errorf("renderPosition does not contain %q - BOTH arms must be given their "+
				"picture at every position, whichever is live, or the flip becomes a fetch", want)
		}
	}

	// THE SHAPE COMES FROM THE ARMS' RESOLUTION, once per comparison and never
	// per position: a stage that re-shaped itself as pictures arrived would
	// move the picture, which is the one thing this must not do.
	render := jsMethod(t, live, "renderComparison")
	if !strings.Contains(render, "--compare-aspect") {
		t.Error("renderComparison no longer sets --compare-aspect - the stage's shape would " +
			"then come from whichever image happened to arrive first")
	}
	if strings.Contains(position, "--compare-aspect") {
		t.Error("renderPosition sets --compare-aspect - the shape belongs to the COMPARISON, " +
			"not to a position; setting it per position re-shapes the stage as the " +
			"flipbook is walked and slides the picture")
	}
	aspect := jsMethod(t, live, "aspectOf")
	if !strings.Contains(aspect, "String(arm.width / arm.height)") {
		t.Error("aspectOf no longer returns a bare number - compare.css multiplies this " +
			"inside a calc() to bound the stage's height without breaking its shape, and " +
			"only a number can be multiplied")
	}

	// THE NO-PARTNER NOTE, which the ticket named as the thing easiest to lose
	// in a move. Both arms, and the count for each, or a person who counted
	// twenty frames in the grid is left wondering where they went.
	// Each arm is asserted as its WHOLE clause, gate and text together, not as
	// the field name: `data.b.unpaired` occurs twice in its own line (once as
	// the gate, once in the sentence), so a check for the bare name stays
	// green while the gate is disabled - which is what a falsification run
	// showed, on the arm this guard exists for. A guard weaker than its own
	// error message is the defect it was written to catch, one level up.
	note := jsMethod(t, live, "comparisonNote")
	for _, want := range []string{
		`if (data.a.unpaired) orphans.push(data.a.unpaired + " of set 1's " + data.a.points);`,
		`if (data.b.unpaired) orphans.push(data.b.unpaired + " of set 2's " + data.b.points);`,
		"capture points have no partner in the other set",
	} {
		if !strings.Contains(note, want) {
			t.Errorf("comparisonNote does not contain %q - the pairing's leftovers have to be "+
				"said out loud, per arm and with its count, rather than silently dropped", want)
		}
	}
	if !strings.Contains(note, `data.basis === "time"`) {
		t.Error("comparisonNote no longer says when the pairing fell back to timecode - a " +
			"comparison paired by absolute time rather than by fraction of duration is a " +
			"weaker claim, and the page has to admit which one it is making")
	}

	// STEPPING WRAPS. The flipbook is short and a person walking it with one
	// finger should not have to turn round.
	step := jsMethod(t, live, "step")
	if !strings.Contains(step, "% positions.length") {
		t.Error("step no longer wraps - the modulo is what lets one finger walk the whole " +
			"flipbook in either direction")
	}

	// THE KEYS. 1 and 2 pick an arm outright, the arrows step, and the pickers
	// keep their own arrows - a select is being used to choose a set, not to
	// steer the flipbook.
	keys := jsMethod(t, live, "dialogKeydown")
	for _, want := range []string{
		`case "1": this.showArm("a");`,
		`case "2": this.showArm("b");`,
		`case "ArrowLeft": this.step(-1);`,
		`case "ArrowRight": this.step(1);`,
		"this.flip();",
	} {
		if !strings.Contains(keys, want) {
			t.Errorf("the flipbook's keydown handler does not contain %q", want)
		}
	}
	if !strings.Contains(keys, `tag === "select"`) {
		t.Error("the keydown handler no longer exempts a focused select - arrow keys belong " +
			"to the picker while someone is choosing a set with it")
	}
	if !strings.Contains(keys, `tag === "button" && event.key === " "`) {
		t.Error("the keydown handler no longer exempts space on a focused button - space is " +
			"that button's own activation, so intercepting it flips twice for one press")
	}
	if strings.Contains(keys, "Escape") {
		t.Error("the keydown handler mentions Escape - the dialog closes itself on Escape " +
			"for free, and a handler that touches it is how that gets lost")
	}

	// ONE MODAL AT A TIME, which TOR-193 established is not automatic: the
	// platform allows two, and this page could reach it because open() awaits
	// a fetch before showModal().
	open := jsMethod(t, live, "open")
	if !strings.Contains(open, `document.querySelectorAll("dialog[open]")`) {
		t.Error("open() no longer closes any other open dialog - two modal dialogs can be " +
			"open at once (measured, on a bare pair), and this page can reach that state " +
			"because open() awaits a fetch before showModal()")
	}
	if !strings.Contains(open, "this.dialog.showModal();") {
		t.Error("open() never calls showModal - it is the only entry point the page has " +
			"into the flipbook")
	}

	// THE SERVICES, injected because they cannot move: url() carries the base
	// path and the token, log() writes to the page's activity log.
	if !strings.Contains(live, "function setServices(services)") {
		t.Error("compare-dialog.js exports no setServices - url() and log() belong to the " +
			"page's bootstrap, and an element that reached for them directly could not be " +
			"loaded without it")
	}
	if !strings.Contains(live, `throw new Error("compare-dialog: setServices needs a "`) {
		t.Error("setServices accepts a missing service silently - the failure it forecloses " +
			"is a request built without the base path, which breaks only behind a reverse " +
			"proxy and only in production")
	}
	if !strings.Contains(live, `customElements.define("compare-dialog", CompareDialog)`) {
		t.Error("compare-dialog.js never registers the element - the tag in index.html " +
			"would be inert and pressing Compare would throw on a null dialog")
	}
}

// TestTheFlipbookMarkupIsInsideItsElement is the companion to
// TestLightboxMarkupHoldsTheWindowAndItsChrome, and exists for the same
// reason: compare-dialog.js finds every part with this.querySelector, so
// markup outside the element is markup it cannot see, and app.js reaches the
// element as document.querySelector("compare-dialog").
func TestTheFlipbookMarkupIsInsideItsElement(t *testing.T) {
	html, err := embedded.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("reading the embedded index.html: %v", err)
	}
	page := string(html)

	wrap := strings.Index(page, "<compare-dialog>")
	wrapEnd := strings.Index(page, "</compare-dialog>")
	if wrap < 0 || wrapEnd < 0 {
		t.Fatalf("index.html has no <compare-dialog> element (open=%d close=%d)", wrap, wrapEnd)
	}

	// Every selector the element queries, checked against the markup rather
	// than assumed: this list is the element's constructor read out loud, and
	// a class where the markup carries only an id resolves to null.
	for _, sel := range []string{
		`class="compare"`, `class="compare-stage"`, `id="compare-a"`, `id="compare-b"`,
		`id="compare-shot-a"`, `id="compare-shot-b"`, `class="compare-gap-code"`,
		`id="compare-prev"`, `id="compare-next"`, `class="compare-flip"`,
		`id="compare-close"`, `class="compare-place"`, `class="compare-times"`,
		`class="compare-note"`, `class="compare-plate"`,
	} {
		at := strings.Index(page, sel)
		if at < 0 {
			t.Errorf("index.html has no %s - compare-dialog.js queries for it and would get null", sel)
			continue
		}
		if at < wrap || at > wrapEnd {
			t.Errorf("%s is at %d, outside <compare-dialog> (%d..%d) - the element only "+
				"searches inside itself", sel, at, wrap, wrapEnd)
		}
	}

	// THE PLATE MUST BE THE LAST CHILD (TOR-228, both the patch's own header
	// and compare-hud-a/readme.md say so): its clip-path is 2px tighter than
	// the dialog's own, so anything painted after it inside the dialog would
	// sit outside the hairline the plate exists to keep even. Checked as
	// "nothing but whitespace/comments between the plate's own closing tag
	// and </dialog>", not merely "the span exists somewhere inside it".
	plate := strings.Index(page, `class="compare-plate"`)
	if plate < 0 {
		t.Fatal("index.html has no class=\"compare-plate\" to check the position of")
	}
	plateEnd := strings.Index(page[plate:], "</span>")
	if plateEnd < 0 {
		t.Fatal("the compare-plate span is never closed")
	}
	dialogEnd := strings.Index(page[plate:], "</dialog>")
	if dialogEnd < 0 {
		t.Fatal("no </dialog> found after the compare-plate span")
	}
	between := page[plate+plateEnd+len("</span>") : plate+dialogEnd]
	live := regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(between, "")
	if strings.TrimSpace(live) != "" {
		t.Errorf("something other than whitespace/comments sits between the compare-plate "+
			"span and </dialog>: %q - it must be the LAST child of the dialog, or the "+
			"hairline the plate exists to keep even loses width on the chamfer", strings.TrimSpace(live))
	}
}

// TestCompareChromeIsHudTypeAWithTheGradientEdgeAndThePlate is TOR-228's
// analogue of TestLightboxChromeIsHudTypeAWithTheGradientEdgeAndThePlate:
// the dialog itself becomes the gradient hairline, clipped to a two-corner
// chamfer, with .compare-plate as the solid panel 2px inside it. Unlike the
// frame panel this dialog had no existing bracket chrome to remove - it goes
// straight from TOR-190's rounded, flat --s1 panel to type A - so this test
// has no "the old chrome is gone" half, only "the new chrome is right".
func TestCompareChromeIsHudTypeAWithTheGradientEdgeAndThePlate(t *testing.T) {
	css := stylesheet(t)

	panel := block(t, css, ".compare {")
	if v, ok := panel["border-radius"]; !ok || v != "0" {
		t.Errorf(".compare border-radius is %q (present: %v), want 0 - type A has no radii "+
			"anywhere", v, ok)
	}
	if v, ok := panel["clip-path"]; !ok || !strings.Contains(v, "polygon(") || !strings.Contains(v, "var(--cut)") {
		t.Errorf(".compare clip-path is %q (present: %v) - the two-corner chamfer, cut from "+
			"var(--cut)", v, ok)
	}
	if v, ok := panel["background"]; !ok || !strings.Contains(v, "var(--edge-gradient)") {
		t.Errorf(".compare background is %q (present: %v), want var(--edge-gradient) - the "+
			"dialog IS the gradient layer, since <dialog> has no spare wrapper for one", v, ok)
	}
	if v, ok := panel["filter"]; !ok || !strings.Contains(v, "var(--frame-glow)") {
		t.Errorf(".compare filter is %q (present: %v), want var(--frame-glow) - a drop-shadow, "+
			"not box-shadow, because clip-path clips a box-shadow away", v, ok)
	}
	if v, ok := panel["isolation"]; !ok || v != "isolate" {
		t.Errorf(".compare isolation is %q (present: %v), want isolate - .compare-plate's own "+
			"z-index: 0 has to stay contained to this panel", v, ok)
	}

	// THE PLATE: the solid panel, 2px inside the hairline, behind everything
	// else (see .compare's own isolation above).
	plate := block(t, css, ".compare-plate {")
	if v := plate["inset"]; v != "2px" {
		t.Errorf(".compare-plate inset is %q, want 2px - the hairline's own width", v)
	}
	if v := plate["background-color"]; !strings.Contains(v, "var(--plate-ground)") {
		t.Errorf(".compare-plate background-color is %q, want var(--plate-ground) - reused from "+
			"TOR-227, not redeclared", v)
	}
	if v := plate["background-image"]; !strings.Contains(v, "var(--scanlines)") {
		t.Errorf(".compare-plate background-image is %q, want var(--scanlines)", v)
	}
	if v, ok := plate["clip-path"]; !ok || !strings.Contains(v, "var(--cut-in)") {
		t.Errorf(".compare-plate clip-path is %q (present: %v), want the tighter var(--cut-in) "+
			"polygon, so the hairline keeps an even width around the corner", v, ok)
	}
	if v := plate["pointer-events"]; v != "none" {
		t.Errorf(".compare-plate pointer-events is %q, want none", v)
	}

	// EVERY DIRECT CHILD THAT IS CONTENT sits above the plate (z-index: 0) and
	// inside the panel's own stacking context (isolation: isolate above).
	for _, sel := range []string{".compare-head {", ".compare-stage {", ".compare-bar {"} {
		b := block(t, css, sel)
		if v, ok := b["position"]; !ok || v != "relative" {
			t.Errorf("%s position is %q (present: %v), want relative - needed for the z-index "+
				"below to do anything", sel, v, ok)
		}
		if v, ok := b["z-index"]; !ok || v != "1" {
			t.Errorf("%s z-index is %q (present: %v), want 1 - above .compare-plate's 0, or "+
				"this content paints under the plate's own ground", sel, v, ok)
		}
	}
	noteKeys := block(t, css, ".compare-note, .compare-keys {")
	if v, ok := noteKeys["z-index"]; !ok || v != "1" {
		t.Errorf(".compare-note, .compare-keys z-index is %q (present: %v), want 1", v, ok)
	}

	// THE CLOSE CROSS: TOR-228's whole dependency on TOR-227 landing first is
	// that this dialog declares no .lightbox-close of its own, only reuses
	// framepanel.css's, plus a z-index override for the stacking context
	// .compare-plate introduces (the defect the patch's own readme records:
	// an earlier draft let .compare-head paint over the cross).
	// framepanel.css's own .lightbox-close must still exist in the
	// concatenated sheet, or the override below styles nothing.
	if !regexp.MustCompile(`(?m)^\.lightbox-close\s*\{`).MatchString(css) {
		t.Fatal("the served stylesheet has no bare .lightbox-close rule (framepanel.css's own) " +
			"for .compare .lightbox-close to override")
	}
	// A short, single-line override (this file's own idiom for a one-property
	// rule, e.g. .compare-times .compare-live), so read directly rather than
	// through block() - block() expects a declaration on its own line, which
	// a deliberately terse override does not have.
	if !regexp.MustCompile(`(?m)^\.compare \.lightbox-close\s*\{\s*z-index:\s*2;\s*\}`).MatchString(css) {
		t.Error(".compare .lightbox-close does not set z-index: 2 - above .compare-head's own " +
			"z-index: 1, or the head paints over the cross")
	}
	head := block(t, css, ".compare-head {")
	if _, ok := head["padding-right"]; !ok {
		t.Error(".compare-head declares no padding-right - without room for the close cross, " +
			"the second picker runs under it")
	}

	// FLIP CARRIES THE CHAMFER, NOT THE ACCENT FILL - the patch's own rule
	// that overrides the kit: the accent marks which arm is live, in exactly
	// two places, and a filled Flip button would be a third.
	// The leading "\n" matters: ".compare-flip {" alone is also a substring
	// of the combined ".compare-step, .compare-flip {" rule a few lines
	// above (the shared height/padding/border block), so an unanchored
	// search would read THAT rule's declarations instead of this one's own.
	flip := block(t, css, "\n.compare-flip {")
	if v, ok := flip["clip-path"]; !ok || !strings.Contains(v, "polygon(") {
		t.Errorf(".compare-flip clip-path is %q (present: %v), want the chamfer polygon", v, ok)
	}
	if v, ok := flip["background"]; ok && strings.Contains(v, "var(--accent)") {
		t.Errorf(".compare-flip background is %q - Flip must not be a filled accent button, "+
			"the one thing the patch's kit override forbids here", v)
	}

	// NOTHING MAY BE LAID OVER THE STAGE - the patch's other override: no
	// scanline wash, no glow, no tint, so a person flipping between two
	// encodes never mistakes a texture for a compression artefact.
	stage := block(t, css, ".compare-stage {")
	if v, ok := stage["background"]; !ok || strings.Contains(v, "gradient") || strings.Contains(v, "var(--scanlines)") {
		t.Errorf(".compare-stage background is %q (present: %v) - the stage must be an OPAQUE, "+
			"flat ground (var(--plate-ink)), load-bearing against the plate's own scanline wash "+
			"sitting directly behind it", v, ok)
	}
	if _, ok := stage["filter"]; ok {
		t.Error(".compare-stage declares a filter - nothing may be laid over the stage, " +
			"including a glow on its own edge")
	}

	// THE SET PICKER: the kit's first select, hard corners with --edge at
	// rest and appearance: none so the native arrow can be replaced by the
	// kit's own chevron.
	pick := block(t, css, ".compare-pick {")
	if v, ok := pick["appearance"]; !ok || v != "none" {
		t.Errorf(".compare-pick appearance is %q (present: %v), want none", v, ok)
	}
	if v, ok := pick["border"]; !ok || !strings.Contains(v, "var(--edge)") {
		t.Errorf(".compare-pick border is %q (present: %v), want var(--edge) at rest", v, ok)
	}
	if v, ok := pick["background-image"]; !ok || strings.Count(v, "linear-gradient(") != 2 {
		t.Errorf(".compare-pick background-image is %q (present: %v), want two linear-gradient() "+
			"layers - the chevron, drawn without an image", v, ok)
	}

	// EVERY CONTROL IN THE BAR IS 36PX, the kit's small size, not its 44px
	// minimum hit target - the row is the tighter constraint (a taller bar is
	// a taller dialog, and a dialog that changes height re-centres).
	for _, sel := range []string{".compare-step, .compare-flip {"} {
		b := block(t, css, sel)
		if v, ok := b["height"]; !ok || v != "36px" {
			t.Errorf("%s height is %q (present: %v), want 36px", sel, v, ok)
		}
	}
	bar := block(t, css, ".compare-bar {")
	barHeight, ok := bar["height"]
	if !ok {
		t.Fatal(".compare-bar declares no height")
	}
	if !strings.HasSuffix(barHeight, "px") && !strings.HasSuffix(barHeight, "rem") {
		t.Fatalf(".compare-bar height %q is not a length this test knows how to compare to 36px", barHeight)
	}
	// The row also clips with overflow: hidden (unchanged from TOR-190), so a
	// bar shorter than its own 36px controls would crop them top and bottom -
	// checked in pixels regardless of which unit the two rules used.
	toPx := func(v string) float64 {
		v = strings.TrimSuffix(v, "px")
		if f, err := strconv.ParseFloat(strings.TrimSuffix(v, "rem"), 64); err == nil {
			if strings.HasSuffix(bar["height"], "rem") {
				return f * 16
			}
			return f
		}
		t.Fatalf("cannot parse length %q", v)
		return 0
	}
	if bh := toPx(barHeight); bh < 36 {
		t.Errorf(".compare-bar height is %q (%.1fpx), less than its own controls' 36px - "+
			"overflow: hidden on this row would crop them", barHeight, bh)
	}
	if v, ok := bar["overflow"]; !ok || v != "hidden" {
		t.Errorf(".compare-bar overflow is %q (present: %v), want hidden - unchanged from "+
			"TOR-190, still guarding the one-line constraint", v, ok)
	}
}

// TestCompareDialogPartLookupMatchesMarkup is TOR-228's analogue of
// TestFramePanelPartLookupMatchesMarkup: ties compare-dialog.js's own
// this.querySelector calls in wire() to the classes and ids index.html
// actually carries inside <compare-dialog>, so a rename or a new part added
// on one side and missed on the other is caught here rather than failing
// quietly into awaitParts() and only loudly ten seconds later (TOR-205).
func TestCompareDialogPartLookupMatchesMarkup(t *testing.T) {
	js := compareDialogJS(t)
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(js, "")
	live = regexp.MustCompile(`(?m)//[^\n]*`).ReplaceAllString(live, "")
	wiring := jsMethod(t, live, "wire")

	selRe := regexp.MustCompile(`this\.querySelector\("([^"]+)"\)`)
	selectors := selRe.FindAllStringSubmatch(wiring, -1)
	if len(selectors) == 0 {
		t.Fatal("wire() calls this.querySelector nowhere this regex can find - the scan is " +
			"broken, not the JS")
	}

	html, err := embedded.ReadFile("assets/index.html")
	if err != nil {
		t.Fatalf("reading the embedded index.html: %v", err)
	}
	page := string(html)
	wrap := strings.Index(page, "<compare-dialog>")
	wrapEnd := strings.Index(page, "</compare-dialog>")
	if wrap < 0 || wrapEnd < 0 {
		t.Fatal("index.html has no <compare-dialog> element to look for wire()'s parts inside")
	}
	inside := page[wrap:wrapEnd]

	for _, m := range selectors {
		sel := m[1]
		var needle string
		switch {
		case strings.HasPrefix(sel, "#"):
			needle = `id="` + sel[1:] + `"`
		case strings.HasPrefix(sel, "."):
			needle = `class="` + sel[1:] + `"`
		default:
			t.Fatalf("wire() queries %q, which this test does not know how to look for in "+
				"markup - extend the switch above rather than skip a selector it cannot check", sel)
		}
		if !strings.Contains(inside, needle) {
			t.Errorf("wire() calls this.querySelector(%q), but <compare-dialog> in index.html "+
				"has no %s - a rename done on one side and missed on the other wires nothing: "+
				"wire() bails quietly (TOR-205) and only fails loudly ten seconds later", sel, needle)
		}
	}

	// The reverse direction: the plate specifically, TOR-228's own required
	// part, the same way TOR-227 made .lightbox-plate one.
	if !strings.Contains(wiring, `this.plate = this.querySelector(".compare-plate")`) {
		t.Error(`wire() no longer reads this.plate from this.querySelector(".compare-plate") - ` +
			"TOR-228 makes the plate a required part, tied to the markup the same way the other " +
			"parts already are, so a rename or an omission on either side fails through this " +
			"same mechanism")
	}
}

// TestTheExportCarriesTheComparePlate covers the two files under
// .design-sync/export/ that carry the compare dialog's markup without
// running compare-dialog.js, so no part lookup can tie them to the served
// page - the same gap TestTheExportCarriesTheRenamedPlate closes for the
// frame panel, and the same lesson behind it: the previous ticket's handoff
// named three call sites for a rename and was wrong about two, one of them
// being exactly this component's own .jsx bridge's sibling (FramePanel.jsx).
// So this is keyed off the FILES that carry the markup, enumerated by
// reading the export tree rather than trusted from any list, and it checks
// the span is not merely present but the LAST child - the one property the
// patch's whole design depends on (an earlier position loses the hairline on
// exactly the two corners the chamfer is named after).
func TestTheExportCarriesTheComparePlate(t *testing.T) {
	const dir = "../../.design-sync/export/components/panels/CompareDialog/"
	for _, f := range []struct{ name, attr string }{
		{"CompareDialog.html", "class"},    // the static card humans pick from
		{"CompareDialog.jsx", "className"}, // the bridge a design actually mounts
	} {
		b, err := os.ReadFile(dir + f.name)
		if err != nil {
			t.Fatalf("reading %s%s: %v - one of the two export files that carry the "+
				"dialog's markup", dir, f.name, err)
		}
		page := string(b)
		want := f.attr + `="compare-plate"`
		plate := strings.Index(page, want)
		if plate < 0 {
			t.Errorf("%s has no %s - the export carries no compare-plate for the dialog's own "+
				"type A hairline to sit on", f.name, want)
			continue
		}

		dialogEnd := strings.Index(page[plate:], "</dialog>")
		if dialogEnd < 0 {
			t.Errorf("%s: no </dialog> found after %s", f.name, want)
			continue
		}
		tagEnd := strings.Index(page[plate:], "</span>")
		if tagEnd < 0 {
			t.Errorf("%s: the compare-plate span is never closed", f.name)
			continue
		}
		between := page[plate+tagEnd+len("</span>") : plate+dialogEnd]
		live := regexp.MustCompile(`(?s)<!--.*?-->|\{/\*.*?\*/\}`).ReplaceAllString(between, "")
		if strings.TrimSpace(live) != "" {
			t.Errorf("%s: something other than whitespace/comments sits between the "+
				"compare-plate span and </dialog>: %q - it must be the LAST child",
				f.name, strings.TrimSpace(live))
		}
	}
}
