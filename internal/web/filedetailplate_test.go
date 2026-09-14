package web

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// TOR-230: FILEDETAIL BECOMES HUD DIRECTION A ("PLATE HEADERS"), AND THE TWO
// FILES THAT SPLIT BETWEEN THEM.
//
// The patch is docs/templates/filedetail-plate/, and it is the first one whose
// rules land in TWO stylesheets. That is torpeek's own area split rather than
// an accident: framepanel.css is "seeing the frames a run captured" and
// filelist.css is "picking which files to capture from", and <file-detail>
// does both. So the slot, the metadata plate, the specs, the tracks and the
// regen row go to filelist.css; the frame grid, the reach strip and the swarm
// chip go to framepanel.css. A rule in the wrong file still renders - which is
// exactly why it needs a test and not a habit.
//
// Following this package's own precedent (columns_test.go says why at length):
// there is no JS runner here, so these read the served text. That catches a
// rule deleted, a token declared twice, a selector doubled, scaffolding
// shipped. It cannot catch a wrong pixel - the drawing was checked in headless
// Chrome on the real markup, and two of the three defects the fold-in fixed
// were only ever visible there. Where a rendered finding is the REASON for a
// declaration, the test below says so, so nobody quietly reverts it as
// redundant.

// TestTheFileDetailPatchLandedInTheRightTwoFiles is criterion 3. Each rule is
// checked against the area rule, in the file that owns that area - not against
// whichever file was easiest to reach.
func TestTheFileDetailPatchLandedInTheRightTwoFiles(t *testing.T) {
	list, err := embedded.ReadFile("assets/filelist.css")
	if err != nil {
		t.Fatalf("reading the embedded filelist.css: %v", err)
	}
	panel, err := embedded.ReadFile("assets/framepanel.css")
	if err != nil {
		t.Fatalf("reading the embedded framepanel.css: %v", err)
	}
	strip := regexp.MustCompile(`(?s)/\*.*?\*/`)
	picking := strip.ReplaceAllString(string(list), "")
	seeing := strip.ReplaceAllString(string(panel), "")

	// "picking which files to capture from": the slot itself and everything
	// the metadata plate is made of.
	for _, sel := range []string{
		".file-detail {", ".meta-toggle {", ".meta-body {", ".specs {",
		".specs dt::after {", ".track-group h3 {", ".file-regen {",
		".file-regen-go {", ".file-compare {",
	} {
		if !strings.Contains(picking, sel) {
			t.Errorf("filelist.css has no %q. It is part of the file's own slot - what a "+
				"person picks with - so it belongs in the file that owns that area", sel)
		}
		if strings.Contains(seeing, sel) {
			t.Errorf("framepanel.css declares %q. That file is about SEEING the frames a "+
				"run captured; this rule is about picking which file to capture from", sel)
		}
	}

	// "seeing the frames a run captured": the grid's cells, the strip, the chip.
	for _, sel := range []string{
		".thumb img {", ".thumb-shifted img {", ".thumb-code {", ".thumb-delete {",
		".reach-strip {", ".avail-swarm {", ".avail-swarm-dot {", ".reach-note {",
	} {
		if !strings.Contains(seeing, sel) {
			t.Errorf("framepanel.css has no %q - it draws a captured frame, or the row "+
				"that says where the frames came from, and that is this file's area", sel)
		}
		if strings.Contains(picking, sel) {
			t.Errorf("filelist.css declares %q, which is the frame panel's", sel)
		}
	}

	// THE ONE RULE THAT LOOKS LIKE IT IS IN THE WRONG FILE AND IS NOT. The
	// slot's children take their side room from filelist.css, and .grid is one
	// of them - because what is being set is where the SLOT puts things, not
	// what a frame CELL looks like. It is scoped to .file-detail for exactly
	// that reason: the frame panel's own grid must not move with it.
	if !strings.Contains(picking, ".file-detail .grid,") {
		t.Error("filelist.css no longer gives the slot's children their side room. " +
			"The metadata plate runs to the panel's edges, so the box cannot carry " +
			"padding for all of its children and the other five carry their own")
	}
	if strings.Contains(picking, "\n.grid {") || strings.Contains(picking, "\n.grid,") {
		t.Error("filelist.css declares an UNSCOPED .grid rule. The frame grid is " +
			"framepanel.css's; only the slot's placement of it belongs here, and that " +
			"has to be written .file-detail .grid or it reaches the frame panel too")
	}
}

// TestTheFileDetailIsDrawnFromTokensAndNoPatchScaffoldingSurvives is the
// fold-in discipline docs/templates/readme.md states for every patch, checked
// for this one: the new tokens declared once, the doubled selectors dropped,
// the webfont @import gone rather than kept "as a fallback", and the mono's
// single weight respected.
func TestTheFileDetailIsDrawnFromTokensAndNoPatchScaffoldingSurvives(t *testing.T) {
	css := stylesheet(t)

	// The three grounds this patch adds, plus the two it SHARES with patches
	// already landed and must therefore reuse rather than redeclare - which is
	// the half of "declared once" a standalone patch always gets wrong.
	for _, tok := range []string{
		"--data-grid", "--data-grid-size", "--hatch", "--highlight", "--plate-ink",
	} {
		re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(tok) + `:`)
		if n := len(re.FindAllString(css, -1)); n != 1 {
			t.Errorf("%s is declared %d times in the served stylesheet, want exactly 1. "+
				"filedetail-plate.css declares five in its own :root so it can be judged "+
				"standalone; two of them were already here", tok, n)
		}
	}

	// The doubled selectors. The design system's preview host injects the
	// patch AFTER the file it patches, so every selector in it is doubled to
	// win at equal specificity there. Inside the real file a single class is
	// correct, and shipping the double would be dead specificity.
	for _, doubled := range []string{".file-detail.file-detail", ".grid.grid", ".reach.reach"} {
		if strings.Contains(css, doubled) {
			t.Errorf("the served stylesheet still contains a doubled %q selector - that "+
				"exists only so the patch wins in the preview host's own <head>, where "+
				"the sheet it patches is injected twice", doubled)
		}
	}

	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	if strings.Contains(live, "@import") {
		t.Error("the served stylesheet contains an @import outside a comment. Both " +
			"families ship as local woff2 subsets (TOR-225) and tokens.css records why " +
			"torpeek fetches no font over the network at all - the patch's @import is " +
			"scaffolding, not a fallback")
	}
	// And the name that may never appear in a served sheet: torpeek ships a
	// SUBSET of a family released with Reserved Font Name 'Share', which is a
	// Modified Version, so OFL clause 3 forbids the original name. var(--mono)
	// is how the face is reached; the served face is Torpeek Tech Mono.
	if strings.Contains(live, "Share Tech Mono") {
		t.Error("a served stylesheet names 'Share Tech Mono'. torpeek ships a subset of " +
			"that family, which is a Modified Version, and OFL clause 3 forbids " +
			"presenting it under the Reserved Font Name - reach it through var(--mono)")
	}

	// THE MONO HAS ONE WEIGHT (tokens.css), and this patch sets the mono on
	// eight new elements. font_test.go's weight guard covers the page; this
	// narrows to the rules this ticket wrote, where a 600 would be a
	// synthesised bold rather than a face.
	for _, sel := range []string{
		".meta-toggle {", ".specs {", ".track-group h3 {", ".file-regen-label {",
		".file-regen-go,", ".avail-swarm {", ".reach-note {", ".thumb-code {",
	} {
		rule := cssRule(t, css, sel)
		if m := regexp.MustCompile(`font-weight:\s*([1-9]\d\d)`).FindStringSubmatch(rule); m != nil && m[1] != "400" {
			t.Errorf("%s asks for font-weight %s on a mono rule. Share Tech Mono ships a "+
				"single 400 cut, so the browser synthesises the difference and it reads "+
				"as a slightly wrong typeface", sel, m[1])
		}
	}
}

// TestTheMetadataHeaderIsALabelAndNotAPlate is the one place direction A is
// deliberately not followed, kept as a decision rather than a drift.
//
// A's own draft filled this bar with --ok and put ink in the void. That
// inverts the accordion's scale: the three disclosures get QUIETER as they
// nest (accordion.js's LEVELS - rail 3px, none, none; ground true, false,
// false), and a solid bar at the deepest level makes the smallest heading the
// loudest object in the block. The fix is COLOUR INSTEAD OF AREA - dressing is
// grounds and rails, and a coloured label is neither - so level 3 keeps
// claiming to dress nothing and TestTheLevelsLooksAreTheStylesheetsOwn keeps
// agreeing with it.
func TestTheMetadataHeaderIsALabelAndNotAPlate(t *testing.T) {
	css := stylesheet(t)
	rule := cssRule(t, css, ".meta-toggle {")

	if !strings.Contains(rule, "color: var(--highlight)") {
		t.Errorf(".meta-toggle is %q; the Metadata label is --highlight, which is the "+
			"kit's highlight rather than a fourth semantic - it identifies the section "+
			"without claiming the block is live, done, costly or wrong", rule)
	}
	if regexp.MustCompile(`(^|[;{\s])background\s*:\s*var\(--(ok|accent|warn|bad|highlight)`).MatchString(rule) {
		t.Errorf(".meta-toggle is %q and FILLS its background. That is the draft this "+
			"ticket refused: an area at the deepest of three nested disclosures makes "+
			"the smallest heading the loudest thing in the block, and the level's own "+
			"table (accordion.js) says this level dresses nothing", rule)
	}
	// Full strength, not the .75 the level used to run at: a lime dimmed to
	// .75 reads as olive, which is a different colour rather than a quieter
	// one.
	if !strings.Contains(rule, "opacity: 1") {
		t.Errorf(".meta-toggle is %q and does not restore opacity to 1. It inherited .75 "+
			"from the old grey label, and --highlight at .75 is olive", rule)
	}
	// The mark is base.css's, once, for all three depths (TOR-212). The
	// accepted patch drew its own rotated corner at this level; folding that
	// in would have recreated the three-copies problem TOR-212 removed.
	if strings.Contains(css, ".meta-toggle-icon::before") ||
		strings.Contains(css, ".meta-toggle .disclosure-mark::before") {
		t.Error("a second chevron is drawn at the Metadata level. base.css's " +
			".disclosure-mark is the one rule for all three depths - opening a torrent " +
			"and opening one of its files are the same gesture (TOR-212)")
	}

	// The body wears the parameter ground, from tokens rather than from two
	// gradients written here.
	body := block(t, css, ".meta-body {")
	if body["background-image"] != "var(--data-grid)" {
		t.Errorf(".meta-body background-image is %q, want var(--data-grid)", body["background-image"])
	}
	if body["background-size"] != "var(--data-grid-size)" {
		t.Errorf(".meta-body background-size is %q, want var(--data-grid-size) - the pitch "+
			"is what decides whether the ground reads as a grid or as noise, so it "+
			"travels with the image", body["background-size"])
	}
}

// TestTheFourCellStatesStillReadAsFour is TOR-110's, re-checked because TOR-230
// restyles every one of them.
//
// A cell is one capture point and the states are spent unevenly on purpose:
// exact gets nothing, pending is the quietest, shifted keeps the plain
// thumbnail and gains exactly ONE signal, failed is the only bordered state and
// the only one with text inside. A restyle must not merge two of them into one
// appearance - and one already had, silently, before this ticket.
func TestTheFourCellStatesStillReadAsFour(t *testing.T) {
	css := stylesheet(t)

	// EXACT HAS NO RULE, and that is the design rather than an omission: most
	// cells are exact, the picture is the content, and a grid that marks every
	// cell marks none of them.
	if strings.Contains(css, ".thumb-exact") {
		t.Error("something declares .thumb-exact. The commonest state is the one that " +
			"gets nothing at all - the moment it has a look of its own, the three that " +
			"mean something stop standing out from it")
	}

	// FAILED is the only bordered state, which is what makes a border in this
	// grid mean "nothing was captured here".
	failed := cssRule(t, css, ".thumb-failed .thumb-box {")
	if !strings.Contains(failed, "border: 1px dashed var(--bad)") {
		t.Errorf(".thumb-failed .thumb-box is %q, want the dashed --bad border - it is "+
			"the only border in this grid and that is what gives it its meaning", failed)
	}
	pending := cssRule(t, css, ".thumb-pending .thumb-box {")
	if strings.Contains(pending, "border:") || strings.Contains(pending, "animation") {
		t.Errorf(".thumb-pending .thumb-box is %q. Pending is the normal state of a run "+
			"that is still working, so it must not read as something wrong: no border "+
			"(that means failed) and no animation (twenty pulsing boxes say once what "+
			"the progress line already says)", pending)
	}

	// SHIFTED'S ONE SIGNAL, AND THE BUG THIS TICKET FOUND BY RENDERING IT.
	//
	// The foot used to be `inset 0 -3px 0 var(--warn)` on the <img>. An inner
	// box-shadow is painted above an element's BACKGROUND and below its
	// CONTENT, and an <img>'s content is the picture - so on every cell that
	// actually had a frame in it the foot was underneath the photograph, and
	// `shifted` and `exact` rendered identically. The computed value was
	// present the whole time, which is why no text check caught it and why
	// this one is written against the MECHANISM rather than the colour.
	//
	// Measured with a control that can tell the arms apart: the same two
	// insets on a plain <div> of the same size draw both marks; on an <img> of
	// the same size they draw neither.
	shifted := cssRule(t, css, ".thumb-shifted img {")
	if !strings.Contains(shifted, "border-bottom: 3px solid var(--warn)") {
		t.Errorf(".thumb-shifted img is %q. The one thing separating shifted from exact "+
			"has to be painted OVER the picture, so it is a border; an inset box-shadow "+
			"there is drawn under the frame and the two states become one", shifted)
	}
	if regexp.MustCompile(`box-shadow:[^;]*inset[^;]*var\(--warn\)`).MatchString(shifted) {
		t.Errorf(".thumb-shifted img is %q and draws the warn foot as an INSET SHADOW on "+
			"a replaced element, which is not painted over the picture. This is the "+
			"exact defect TOR-230 fixed: the state was invisible on every cell that had "+
			"a frame", shifted)
	}
	// And the mark must not cost the grid its regularity - the whole point of
	// a contact sheet is that the cells are one size.
	img := cssRule(t, css, ".thumb img {")
	if !strings.Contains(img, "box-sizing: border-box") {
		t.Errorf(".thumb img is %q. Without border-box the 3px foot above is added to "+
			"the cell instead of taken out of the picture, and a shifted cell stands "+
			"3px taller than its neighbours", img)
	}
}

// TestTheSwarmChipStaysItsOwnBoxAgainstASegmentedStrip is TOR-153's decision,
// re-checked because TOR-230 redraws both halves of the row it lives on.
//
// entry.live.swarm is ONE mean copies-per-piece for the whole TORRENT; the
// reach strip is THIS FILE's piece span. Anything that puts the two into one
// colour on one axis claims a resolution the swarm figure does not have. The
// strip gained segments and a ground in this ticket, and the ground is where
// that could have gone wrong.
func TestTheSwarmChipStaysItsOwnBoxAgainstASegmentedStrip(t *testing.T) {
	css := stylesheet(t)

	// THE KNOWN-STATE GROUND IS --ok-dim (TOR-260, reversing TOR-230's --bg
	// below). TOR-230's objection was real - --ok-dim is a SEMANTIC green
	// already spent six millimetres away on this row, .avail-swarm
	// [data-health="ok"]'s own fill - but it is an objection to the
	// template, not a reading of it: filedetail-plate.css:287 draws this
	// ground as --ok-dim, and the template is the specification (the owner,
	// 2026-09-14), not a conflation risk to defend against unasked. The risk
	// this guard was written for - the swarm's reading painted onto the
	// strip's own per-position axis - is still checked below, on the
	// reach-block layer the reading could actually leak onto; a shared
	// GROUND colour is not that, and the chip beside it still carries its
	// own border, fill and dot regardless of what the strip sits on.
	strip := cssRule(t, css, ".reach-strip {")
	if !strings.Contains(strip, "background: var(--bg)") {
		t.Errorf(".reach-strip is %q, want background: var(--bg) as the BASE ground - "+
			"the not-known-yet state hatches over it, and it is what the strip falls "+
			"back to absent the known-state override checked below", strip)
	}
	known := cssRule(t, css, `.reach-strip[data-known="true"] {`)
	if !strings.Contains(known, "background: var(--ok-dim)") {
		t.Errorf(`.reach-strip[data-known="true"] is %q, want background: var(--ok-dim) - `+
			"filedetail-plate.css:287's own value, restored by TOR-260 over TOR-230's "+
			"--bg", known)
	}
	for _, semantic := range []string{"var(--warn", "var(--bad"} {
		if strings.Contains(strip, semantic) || strings.Contains(known, semantic) {
			t.Errorf(".reach-strip is %q / %q and wears %s. Pieces the run ordered are "+
				"not a warning or a fault, they are the thing the tool did - the accent "+
				"carries them and nothing else does", strip, known, semantic)
		}
	}

	// The chip keeps all four healths, and now says each one three times over -
	// border, ground and dot - with the reading also printed as text beside
	// them, because colour is never the only carrier.
	for _, health := range []string{"ok", "warn", "bad", "unknown"} {
		if !strings.Contains(css, `.avail-swarm[data-health="`+health+`"]`) {
			t.Errorf("the swarm chip has no %q state - absent is not zero, and a chip "+
				"with no unknown state has to invent a health it does not know", health)
		}
		// \s+ rather than the literal run of spaces the file happens to use:
		// those columns are aligned by the longest health name, so hard-coding
		// them would assert the indentation of one line and nothing about the
		// other three.
		dot := regexp.MustCompile(`\.avail-swarm\[data-health="` + health + `"\]\s+\.avail-swarm-dot`)
		if !dot.MatchString(css) {
			t.Errorf("the dot lost its %q state. The colour is carried twice on purpose: "+
				"the reading is also printed as text, and the dot is the part that "+
				"survives a colourblind reader looking for \"which of the four\"", health)
		}
	}
	chip := cssRule(t, css, ".avail-swarm {")
	if !strings.Contains(chip, "border: 1px solid") {
		t.Errorf(".avail-swarm is %q. Beside a flat bar an inset hairline said \"chip\" "+
			"well enough; beside blocks on a dark ground it does not, so the chip owns a "+
			"real border in its own health's colour", chip)
	}
	if strings.Contains(css, ".reach-block[data-health") {
		t.Error("a reach block carries a data-health attribute: the swarm reading has " +
			"been moved onto the position axis, where it claims a per-position " +
			"resolution it does not have (core.Progress.Swarm)")
	}
}

// TestAClippedControlKeepsItsFocusRingInsideTheClip is a rendered finding, and
// it is the one in this ticket that no amount of reading would have produced.
//
// clip-path clips EVERYTHING an element paints. An outline is painted outside
// the border box, so on a chamfered control a ring at a positive offset is not
// cut at the corners - it is not drawn at all. Measured in headless Chrome with
// a 3px magenta ring on this ticket's own polygon: +2 renders nothing, -3
// renders a ring the two cuts bite into, and the control at rest looks
// identical in every case. A keyboard user simply loses the control.
//
// TOR-230 hand-listed the three controls it added, and TOR-232 hand-added a
// fourth. TOR-245 found four MORE, pre-existing ones the same defect had
// already reached - by reading every clip-path in the served sheets one at a
// time, which is exactly the kind of check a hand-written list quietly stops
// covering the moment the next control gains a chamfer. So this walks the
// served stylesheets instead of naming controls:
//
//  1. every selector some rule attaches a clip-path to is a CANDIDATE;
//  2. a candidate counts as a CONTROL - something a person operates, as
//     opposed to a dialog or its backdrop plate, which are clipped too but
//     are never themselves focused - when some OTHER rule dresses that exact
//     selector for :hover, :disabled, :checked or :active: the conventional
//     marks of an interactive element. .lightbox/.compare (the two dialogs)
//     and .lightbox-plate/.compare-plate (their backdrops) carry a clip-path
//     and NONE of those four pseudo-classes anywhere, so the walk correctly
//     leaves them out rather than demanding a ring on a shape a keyboard
//     can never land the browser's focus on;
//  3. every control found that way must carry a :focus-visible rule of its
//     own, with a negative outline-offset. Having NO rule at all - which is
//     exactly .picker-all[data-armed="true"]'s case, since it started with no
//     focus-visible rule whatsoever - is a failure here, not something the
//     walk is allowed to skip past.
func TestAClippedControlKeepsItsFocusRingInsideTheClip(t *testing.T) {
	css := stylesheet(t)
	rules := splitRules(regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, ""))

	clipped := map[string]bool{}
	for _, r := range rules {
		if !strings.Contains(r.body, "clip-path:") {
			continue
		}
		for _, sel := range strings.Split(r.selector, ",") {
			clipped[strings.TrimSpace(sel)] = true
		}
	}
	// The floor, so a broken scan cannot pass as nothing-to-check - the
	// failure mode TOR-227 paid for. Two dialogs, their two backdrop plates
	// and eight controls carry the chamfer today.
	if len(clipped) < 10 {
		t.Fatalf("only %d clipped selectors found in the served stylesheet: %v. Both "+
			"panels and several controls carry a chamfer, so a shorter answer means "+
			"this scan broke rather than that the chamfers went", len(clipped), clipped)
	}

	// Which of the clipped selectors are CONTROLS - see the function comment
	// for why :hover/:disabled/:checked/:active elsewhere is the signal,
	// rather than a list of names. Anchored at the selector's START so a
	// different, longer selector that merely CONTAINS this one as a substring
	// cannot false-match (".compare-flip:hover" must not count for base
	// ".compare"; requiring the pseudo-class immediately after the exact
	// selector text rules that out).
	isControl := map[string]bool{}
	for sel := range clipped {
		marker := regexp.MustCompile(`^` + regexp.QuoteMeta(sel) + `:(hover|disabled|checked|active)\b`)
		for _, r := range rules {
			for _, s := range strings.Split(r.selector, ",") {
				if marker.MatchString(strings.TrimSpace(s)) {
					isControl[sel] = true
				}
			}
		}
	}
	var controls []string
	for sel := range isControl {
		controls = append(controls, sel)
	}
	sort.Strings(controls)
	// The other half of the floor: TOR-230's three, TOR-232's one and
	// TOR-245's four, found by the walk rather than named here.
	if len(controls) < 6 {
		t.Fatalf("the walk found only %d clipped controls: %v. Several buttons and one "+
			"checkbox carry a chamfer, so a shorter answer means the control/panel split "+
			"broke rather than that the controls went", len(controls), controls)
	}

	offsetRe := regexp.MustCompile(`outline-offset:\s*(-?[\d.]+)px`)
	for _, sel := range controls {
		// EVERY rule that dresses this control's focus, not the first one whose
		// text matches. .thumb-delete:focus-visible appears twice - once in the
		// group that reveals the control (`opacity: 1`, shared with :hover and
		// :focus-within) and once on its own with the ring - so a first-match
		// helper reads the wrong one and reports a ring that is right there.
		var found []string
		for _, r := range rules {
			for _, s := range strings.Split(r.selector, ",") {
				if strings.TrimSpace(s) != sel+":focus-visible" {
					continue
				}
				if m := offsetRe.FindStringSubmatch(r.body); m != nil {
					found = append(found, m[1])
				}
			}
		}
		if len(found) == 0 {
			t.Errorf("no rule sets an outline-offset on %s:focus-visible. On a clipped "+
				"control 0 is the largest offset that survives, and anything above it "+
				"vanishes entirely - and having NO rule is no safer than a wrong one, "+
				"since the UA's own default ring is exactly as clipped as a declared one", sel)
			continue
		}
		for _, off := range found {
			if !strings.HasPrefix(off, "-") {
				t.Errorf("%s:focus-visible sets outline-offset: %spx. The control is "+
					"clipped, so a ring outside its border box is not drawn AT ALL - "+
					"measured, not assumed. It has to sit inside the clip", sel, off)
			}
		}
	}
}

// TestTheRegenAndCompareControlsStayOnTheAccent is TOR-250's guard.
//
// TOR-238 demoted .file-regen-go and .file-compare off --accent, arguing a
// button is neither live nor a location. That argument was sound and TOR-238
// even measured it (see filelist.css's own comment at these two rules); the
// owner overruled it anyway, because these two are singular - one of each,
// inside one open file detail - while the budget's own strongest evidence was
// about MULTIPLICATION (96 reach blocks per strip, one tick per file). TOR-250
// restored both to the accent the accepted design (docs/templates/
// filedetail-plate/) always gave them.
//
// A later budget sweep re-reading "nothing decorative wears the accent" could
// rediscover TOR-238's argument, not read its own rule's correction, and
// demote these two a second time - exactly the outcome this ticket's own
// comment warns the next reader against. This test is the tripwire: it checks
// the accepted template's rest AND hover for both controls, literally, so a
// reversion fails the build instead of only reading wrong in a browser nobody
// opened that day.
func TestTheRegenAndCompareControlsStayOnTheAccent(t *testing.T) {
	css := stylesheet(t)

	regen := block(t, css, ".file-regen-go {")
	if regen["background"] != "var(--accent)" {
		t.Errorf(".file-regen-go background is %q, want var(--accent) - the accepted "+
			"template's rest state, restored by TOR-250 over TOR-238's --ink demotion", regen["background"])
	}
	if regen["color"] != "var(--plate-ink)" {
		t.Errorf(".file-regen-go color is %q, want var(--plate-ink) - unchanged by "+
			"TOR-250, it is the ink the template always asked for on a filled accent", regen["color"])
	}
	if regen["border"] != "0" {
		t.Errorf(".file-regen-go border is %q, want 0 - the template's filled control "+
			"carries no border", regen["border"])
	}
	regenHover := cssRule(t, css, ".file-regen-go:hover {")
	if !strings.Contains(regenHover, "background: var(--highlight)") {
		t.Errorf(".file-regen-go:hover is %q, want background: var(--highlight) - the "+
			"one thing that already agreed with the template before TOR-250 and must "+
			"keep agreeing after it", regenHover)
	}

	// Anchored past the shared ".file-regen-go,\n.file-compare {" rule above -
	// a bare ".file-compare {" would match THAT block first (it is a valid
	// substring of the combined selector list), so the anchor includes enough
	// of the first declaration to land on the solo rule instead.
	compare := block(t, css, ".file-compare {\n  border: 1px solid var(--accent);")
	if compare["border"] != "1px solid var(--accent)" {
		t.Errorf(".file-compare border is %q, want 1px solid var(--accent) - the "+
			"accepted template's rest state, restored by TOR-250 over TOR-238's --edge "+
			"demotion", compare["border"])
	}
	if compare["background"] != "transparent" {
		t.Errorf(".file-compare background is %q, want transparent", compare["background"])
	}
	if compare["color"] != "var(--accent)" {
		t.Errorf(".file-compare color is %q, want var(--accent) - restored by TOR-250 "+
			"over TOR-238's --ink-2 demotion", compare["color"])
	}
	compareHover := cssRule(t, css, ".file-compare:hover {")
	if !strings.Contains(compareHover, "background: var(--accent-dim)") {
		t.Errorf(".file-compare:hover is %q, want background: var(--accent-dim) - "+
			"TOR-249 found this hover stale against a premise TOR-238 had changed; "+
			"TOR-250 changed the premise back, which makes the template's original "+
			"hover correct again, not stale", compareHover)
	}

	// THE FOCUS RINGS, RECOMPUTED FOR THE RESTORED GROUND (TOR-245's guard
	// covers "does a ring exist and sit inside the clip" for every clipped
	// control; this narrows to the COLOUR these two specific rings must be
	// now that .file-regen-go's ground is --accent again rather than --ink).
	regenRing := cssRule(t, css, ".file-regen-go:focus-visible {")
	if !strings.Contains(regenRing, "outline: 2px solid var(--plate-ink)") {
		t.Errorf(".file-regen-go:focus-visible is %q, want outline: 2px solid "+
			"var(--plate-ink) - recomputed against --accent (12.27) rather than carried "+
			"over from the figure TOR-238 measured against --ink (16.82)", regenRing)
	}
	compareRing := cssRule(t, css, ".file-compare:focus-visible {")
	if !strings.Contains(compareRing, "outline: 2px solid var(--accent)") {
		t.Errorf(".file-compare:focus-visible is %q, want outline: 2px solid "+
			"var(--accent) - its ground was never --file-compare's own colour, only the "+
			"panel (--s1) underneath its transparent background, so TOR-250 does not "+
			"move it", compareRing)
	}
}

// TestTheExportDrawsAChevronOnEveryDisclosureItNames is the guard TOR-227
// learned to write the hard way, pointed at what TOR-229 half-found.
//
// That ticket named three call sites for a rename, was wrong twice, and a
// fourth file - the React bridge - silently kept the old name. So this does not
// take a list from anywhere: it WALKS the export tree, finds every class
// attribute that names one of the page's three disclosure parts, and requires
// .disclosure-mark in that same attribute.
//
// Since TOR-212 that class is the ONLY rule that draws the triangle, and the
// cards are static HTML with no script to add it at mount - so a card that
// names a disclosure without it renders a disclosure with no chevron at all,
// which is exactly what FileDetail.html (both of its two) and RunTable.html
// (all five of its rows) were doing when this ticket looked. A card that draws
// no chevron is a card telling a designer this page has no chevron.
//
// The bridges are not exempted by hand: they build the class dynamically
// (`shape.mark + " disclosure-mark"`), so no literal attribute of theirs
// matches and the walk simply does not see them. Nothing had to know that.
func TestTheExportDrawsAChevronOnEveryDisclosureItNames(t *testing.T) {
	// The four parts, which is the whole set: one per disclosure the page has -
	// the three nesting levels named in base.css's own .disclosure-mark comment,
	// plus the run's own ledger inside the detail (TOR-232), which sits at the
	// same depth as a file's block and wears the same mark.
	parts := map[string]bool{
		"run-toggle-icon": true, "picker-open": true, "meta-toggle-icon": true,
		"run-again-mark": true,
	}
	attrRe := regexp.MustCompile(`\b(?:class|className)="([^"]*)"`)

	type miss struct{ path, value string }
	var misses []miss
	carriers := map[string]bool{}
	total := 0

	// The walk itself is walkExportMarkup (exportwalk_test.go) - TOR-236
	// pulled it out after finding this test, coststrip_test.go's
	// TestTheExportCarriesTheCostStrip, exportruntablegrid_test.go's
	// TestTheExportRunTableIsAGridNotATable and rundetailb2_test.go's
	// TestTheExportCarriesTheRunsLedger had each grown a near-identical copy
	// of it on their own. The attribute the helper computes per file is not
	// needed here - the regexp below already matches class and className
	// both - so only path and page are used.
	walkExportMarkup(t, func(path, _, page string) {
		for _, m := range attrRe.FindAllStringSubmatch(page, -1) {
			names, marked := false, false
			for _, c := range strings.Fields(m[1]) {
				if parts[c] {
					names = true
				}
				if c == "disclosure-mark" {
					marked = true
				}
			}
			if !names {
				continue
			}
			total++
			carriers[path] = true
			if !marked {
				misses = append(misses, miss{path, m[1]})
			}
		}
	})

	// THE FLOOR, so a broken walk cannot pass as nothing-to-check. Five cards
	// draw a disclosure today - Accordion, FileDetail, FileList, RunDetail and
	// RunTable - and between them well over twenty of them.
	if len(carriers) < 5 || total < 20 {
		t.Fatalf("the walk found %d disclosure attributes across %d export files, want at "+
			"least 20 across 5. Accordion, FileDetail, FileList, RunDetail and RunTable "+
			"each draw at least one, so a shorter answer means the walk broke rather "+
			"than that the markup moved. Files: %v", total, len(carriers), carriers)
	}

	for _, m := range misses {
		t.Errorf("%s names a disclosure as class=%q with no disclosure-mark. Since "+
			"TOR-212 that class is the only rule that draws the triangle, and these "+
			"cards render with no script to add it - so this disclosure has no chevron "+
			"at all, in any state", m.path, m.value)
	}
}

// TestTheTickedCheckboxStaysOnTheAccent is TOR-252's guard.
//
// TOR-238 demoted the ticked checkbox off --accent onto --ink, and its
// strongest argument was MULTIPLICATION: one accent object per ticked file,
// a twenty-five file season pack ticked whole putting twenty-five of them on
// screen. That argument is real and unrefuted - TOR-252 measured it again on
// a harness-built list (25 real, selected video entries, not a cloned row)
// and got the same number - but the owner overruled it anyway, shown that
// exact view in both treatments: "так чекбоксы у нас тоже белые а в дизайне -
// циановые! всё делай как по дизайну" (his words, verbatim). The design's
// colour, unconditionally - not the conditional third option (accent while
// parked, quiet once running, or a count threshold) TOR-252's own
// description put on the table.
//
// A later budget sweep re-reading "no fifth accent object" could rediscover
// TOR-238's argument, not read its own rule's correction, and demote the
// tick a second time - exactly the outcome that rule's own comment warns
// against. This test is the tripwire: it checks the accepted template's
// colours literally, so a reversion fails the build instead of only reading
// wrong in a browser nobody opened that day.
func TestTheTickedCheckboxStaysOnTheAccent(t *testing.T) {
	css := stylesheet(t)

	checked := block(t, css, `.picker input[type="checkbox"]:checked {`)
	if checked["border-color"] != "var(--accent)" {
		t.Errorf(`.picker input[type="checkbox"]:checked border-color is %q, want `+
			"var(--accent) - the accepted template's colour, restored by TOR-252 over "+
			"TOR-238's --ink demotion", checked["border-color"])
	}
	if checked["background-color"] != "var(--accent)" {
		t.Errorf(`.picker input[type="checkbox"]:checked background-color is %q, want `+
			"var(--accent) - restored by TOR-252 over TOR-238's --ink demotion",
			checked["background-color"])
	}
	if checked["background-image"] != "var(--tick-mark)" {
		t.Errorf(`.picker input[type="checkbox"]:checked background-image is %q, want `+
			"var(--tick-mark) - the mark itself is unchanged by TOR-252, only its "+
			"ground moved", checked["background-image"])
	}

	// THE FOCUS RING, RECOMPUTED FOR THE RESTORED GROUND (TOR-252). The
	// unconditional ring at .picker input[type="checkbox"]:focus-visible
	// (TestAClippedControlKeepsItsFocusRingInsideTheClip covers its negative
	// offset, unaffected by this ticket) stays var(--accent) - fine for an
	// UNCHECKED box resting on --s2 - but a CHECKED, FOCUSED box needs its
	// own colour now that its ground is --accent again: measured directly
	// in Chrome (focus a checked box, read computed outlineColor against
	// backgroundColor and borderColor), all three came back identical before
	// this rule existed - an outline painted but not seen.
	checkedFocus := cssRule(t, css, `.picker input[type="checkbox"]:checked:focus-visible {`)
	if !strings.Contains(checkedFocus, "outline-color: var(--plate-ink)") {
		t.Errorf(`.picker input[type="checkbox"]:checked:focus-visible is %q, want `+
			"outline-color: var(--plate-ink) - --plate-ink on --accent measures 12.27, "+
			"the same figure already carried at the :checked rule above for the tick "+
			"mark's own ink", checkedFocus)
	}
}
