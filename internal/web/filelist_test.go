package web

import (
	"regexp"
	"strings"
	"testing"
)

// TOR-180: a row expands onto the LIST OF FILES the torrent holds - every
// file, not only the videos - and the non-video ones are shown but cannot be
// ticked.
//
// These read the script and the stylesheet as served, which is the same
// boundary rundetailwidth_test.go's own comment draws for its CSS/JS pair:
// this repository ships no JS runner (see columns_test.go's note), so a text
// check can catch the plumbing deleted, renamed or silently regated by a
// later refactor, and it cannot catch a wrong pixel or a wrong row in a real
// layout. A real browser is what TOR-180's own report used for that, on a
// torrent holding one video, one sample and three non-video files.

// cssRule returns one rule's declarations, from its selector to the next
// closing brace. block() in theme_test.go cannot be used here: it bounds a
// rule at a brace in COLUMN ZERO, which only exists for a multi-line rule,
// and several of the rules below are deliberately one-liners.
func cssRule(t *testing.T, css, sel string) string {
	t.Helper()
	i := strings.Index(css, sel)
	if i < 0 {
		t.Fatalf("app.css has no %q rule", sel)
	}
	rest := css[i+len(sel):]
	end := strings.Index(rest, "}")
	if end < 0 {
		t.Fatalf("the %q rule is never closed", sel)
	}
	return rest[:end]
}

func servedScript(t *testing.T) string {
	t.Helper()
	b, err := embedded.ReadFile("assets/app.js")
	if err != nil {
		t.Fatalf("reading the embedded app.js: %v", err)
	}
	return string(b)
}

// jsLiteralAfter returns the body of the `{ ... }` object literal that opens
// on the line `open`, searching from `after` - so a file holding two literals
// of the same shape (state.js's newRunState and newFileState both open with
// "  return {") can have either of them asked for by name.
//
// `close` is the exact text that ends it, and it is a parameter rather than a
// constant because TOR-194 added a literal one level deeper: run-table.js's
// newRow returns from inside a class method, so its fields sit at six spaces
// and it closes at "\n    };" where every other literal here closes at
// "\n  };". Passing the close in keeps this exact - the first close at the
// literal's OWN indent - instead of loosening the anchor for all four callers.
func jsLiteralAfter(t *testing.T, js, after, open, close string) string {
	t.Helper()
	at := strings.Index(js, after)
	if at < 0 {
		t.Fatalf("no %q to search from - this check is anchored on it", after)
	}
	rest := js[at:]
	start := strings.Index(rest, open)
	if start < 0 {
		t.Fatalf("no %q literal after %q", open, after)
	}
	rest = rest[start+len(open):]
	end := strings.Index(rest, close)
	if end < 0 {
		t.Fatalf("the %q literal after %q is never closed by %q", open, after, close)
	}
	return rest[:end]
}

// TestTheFileListIsTheRowsContentNotAState is the shape of the whole ticket.
// Before it, one line in syncEntry read `state === "needs-action"` and that
// alone decided whether the list was on screen - so a running, finished or
// reopened torrent showed no file list at all, and the list was a state a run
// happened to be in rather than what the row contains.
//
// What replaced it must be keyed off HAVING a list, not off being in a state:
// a queued row (no metadata fetched yet) and a disk row whose replay has not
// arrived genuinely have nothing to list, and that is the only reason the
// section may be hidden.
func TestTheFileListIsTheRowsContentNotAState(t *testing.T) {
	// RETARGETED ONTO file-list.js BY TOR-195: the list decides for itself
	// whether it is on screen, which is the whole of what makes it the row's
	// content rather than a state - and it is now the element that holds the
	// section, so `this.pickerEl` rather than `entry.pickerEl`.
	js := fileListJS(t)
	fn := jsMethod(t, js, "syncFileList")

	// The one statement that decides whether the section is on screen.
	hidden := regexp.MustCompile(`this\.pickerEl\.hidden = ([^;]+);`).FindStringSubmatch(fn)
	if hidden == nil {
		t.Fatal("syncFileList never sets entry.pickerEl.hidden - it is the only function " +
			"that may put the file list on screen or take it off")
	}
	if strings.Contains(hidden[1], "state") {
		t.Errorf("the file list is still gated on the run's state: %q. TOR-180's whole "+
			"point is that the list is the row's content in EVERY state, so the only "+
			"thing that may hide it is having nothing to list", hidden[1])
	}
	if !strings.Contains(hidden[1], "fileList") {
		t.Errorf("the file list's visibility is decided by %q, which does not read the "+
			"file list itself - having nothing to list is the one honest reason to "+
			"hide it", hidden[1])
	}

	// And the gating that DID survive must be about the frame, not the list:
	// a --warn border says "nothing happens until you act", which is only
	// true of a parked torrent.
	if !strings.Contains(fn, `entry.state === "needs-action"`) {
		t.Error("syncFileList never asks whether the row is parked - the amber frame " +
			"belongs to the one state where nothing at all happens until somebody acts")
	}
	// TOR-181 rewrote what this used to check. Select none and the foot's
	// "Take frames" are gone with the staged selection they served (see
	// TestTheButtonUnderTheFileListIsGone), and whether a TICK works is no
	// longer read off the state here at all - it is the server's own verdict,
	// carried on run_state (entry.tickable, runEntry.refuseTick). What is
	// still parked-only is Select all, and it says so in its own function.
	//
	// TOR-247 SPLIT "GATE" FROM "HIDE": syncSelectAll still computes `offer`
	// off the parked state and is still where that gate lives, but no longer
	// writes `pickerAll.hidden` itself - the button's own visibility now
	// collapses over a transition rather than snapping (filelist.css), and
	// setSelectAllOffered is the function that owns seeing that through
	// (including deferring `hidden` past it; see its own comment). So the
	// gate is read off syncSelectAll and the write off the function it hands
	// the gate to, rather than both off one function's text as before.
	all := jsMethod(t, js, "syncSelectAll")
	offered := jsMethod(t, js, "setSelectAllOffered")
	if !strings.Contains(all, `entry.state === "needs-action"`) ||
		!strings.Contains(all, "this.setSelectAllOffered(") ||
		!strings.Contains(offered, "this.pickerAll.hidden") {
		t.Error("syncSelectAll does not gate Select all on the parked state - \"all of " +
			"it\" answers a torrent whose whole list is undecided, and on a row already " +
			"fetching it would undo, in one press, the choice not to take the rest")
	}
	if strings.Contains(fn, "entry.tickable = ") {
		t.Error("syncFileList decides tickability for itself - it is the server's answer " +
			"(refuseTick, run_state's \"tickable\"), and a second copy of that rule is " +
			"how the page comes to offer a live box the server then refuses")
	}
}

// TestNoRunEntryFieldIsDeclaredTwice exists because TOR-180 walked into
// exactly that and got away with it for a while. The run entry is one large
// object literal, and a duplicate key there is not an error in JavaScript -
// the LAST one silently wins. TOR-180 added a `files` list beside the
// `files: 0` count GET /runs already puts on every row (RunSummary.Files,
// read by badgeState and metaLabel), so the badge's completeness arithmetic
// started reading an array's length as a count, and nothing said a word.
//
// It was caught by a mutation run, not by reading the diff, which is what
// makes it worth a standing check rather than a lesson: the entry gains
// fields in most tickets that touch this file, and every one of them is a
// chance to shadow a field declared two hundred lines away.
//
// SINCE TOR-191 THERE ARE SEVERAL LITERALS PER ENTRY AND THE SCAN COVERS
// THEIR UNION, which is strictly more than it could see before. An entry is
// the data half state.js owns (newRunState) spread into the DOM half app.js
// adds (`const entry = {`), and they are ONE object - so a key declared in
// the second still shadows the same key in the first, silently, exactly as
// two keys in one literal always did. Scanning either one alone would have
// made the split a way to reintroduce TOR-180's bug invisibly.
//
// TOR-194 MADE IT THREE, and it is the riskiest of the three additions so
// far: run-table.js's newRow returns the row's own elements and app.js
// spreads them into the same entry, so a field named there and a field named
// in app.js's own literal are now written by two different people in two
// different files, with the LAST one silently winning. That is TOR-180's bug
// with a file boundary in the middle of it.
//
// AND TOR-195 SHRANK IT AGAIN, which is worth recording because it is the
// opposite direction and the same reasoning. The run's detail became three
// nested elements, each holding its own parts, so the entry lost twenty-two
// DOM fields and gained one (`detail`, written as shorthand, which cannot
// collide silently because shorthand names a variable that has to exist). The
// two literals left with named keys are the ones in state.js and
// run-table.js - two people, two files, and still every reason for this check
// to exist.
//
// The file entry is scanned the same way and for the same reason, one level
// in: newFileState plus the file's own element literal. It had no check at
// all before TOR-183, and it grew three fields in it (media, heartbeat,
// sheetURL) then and one more (`block`) with TOR-195.
func TestNoRunEntryFieldIsDeclaredTwice(t *testing.T) {
	page := servedScript(t)
	derive := stateJS(t)
	table := runTableJS(t)
	detail := fileDetailJS(t)

	for _, subject := range []struct {
		what   string
		least  int
		must   []string
		halves map[string]string
	}{
		{
			what:  "run entry",
			least: 20,
			// The two that actually collided, plus one row field, named so a
			// later rename cannot quietly remove the thing this test is about.
			// No detail field any more: since TOR-195 the detail's own
			// elements are the element's, and the one field app.js's literal
			// adds is shorthand (`detail,`), which the key scan below
			// deliberately cannot see - and which cannot collide silently
			// anyway.
			must: []string{"files", "fileList", "rowQueueCell"},
			halves: map[string]string{
				"state.js's newRunState": jsLiteralAfter(t, derive, "function newRunState(id) {", "  return {", "\n  };"),
				"run-table.js's newRow":  jsLiteralAfter(t, table, "  newRow() {", "    return {", "\n    };"),
				"app.js's newRunEntry":   jsLiteralAfter(t, page, "function newRunEntry(id) {", "  const entry = {", "\n  };"),
			},
		},
		{
			what:  "file entry",
			least: 10,
			// The three TOR-191 added, which are the whole reason a file's
			// metadata, progress line and contact sheet can be redrawn from
			// state at all, plus the one TOR-195 added: the element that draws
			// every one of them.
			must: []string{"media", "heartbeat", "sheetURL", "block"},
			halves: map[string]string{
				"state.js's newFileState": jsLiteralAfter(t, derive, "function newFileState(index, entry) {", "  return {", "\n  };"),
				"file-detail.js's mount":  jsLiteralAfter(t, detail, "  mount(entry, index, row) {", "    this.fentry = {", "\n    };"),
			},
		},
	} {
		// Comments first: several of them name other fields in prose,
		// including this very collision.
		comments := regexp.MustCompile(`(?m)//.*$`)
		key := regexp.MustCompile(`(?m)(?:^|[{,])\s*([A-Za-z_][A-Za-z0-9_]*)\s*:`)

		seen := map[string]string{}
		for where, body := range subject.halves {
			body = comments.ReplaceAllString(body, "")
			for _, m := range key.FindAllStringSubmatch(body, -1) {
				// A key is a name that opens the literal, follows a comma, or
				// opens a line - which is every shape these literals actually
				// use, shorthand (`id`, `detailEl`) aside, and shorthand
				// cannot collide silently because it names a variable that
				// has to exist.
				if prev, ok := seen[m[1]]; ok {
					t.Errorf("the %s declares %q twice - in %s and in %s. JavaScript keeps the "+
						"LAST one silently (and a spread loses to a literal key beside it), so "+
						"whichever reader wanted the first is now reading the other one's type",
						subject.what, m[1], prev, where)
				}
				seen[m[1]] = where
			}
		}
		if len(seen) < subject.least {
			t.Fatalf("only %d fields were found across the %s's two literals; the scan is "+
				"broken, not the literals", len(seen), subject.what)
		}
		for _, want := range subject.must {
			if _, ok := seen[want]; !ok {
				t.Errorf("the %s has no %q field - if it was renamed, rename it here too rather "+
					"than leaving this check pointing at nothing", subject.what, want)
			}
		}
	}
}

// TestTheFileListRendersEveryFileAndFallsBackWhenItCannotKnow is the client
// half of the wire widening. Two things it must not do: render only the video
// list (the pre-TOR-180 behaviour), and treat a message with no "files" key
// as a torrent holding nothing - a replay of a run recorded before
// cache.Run.Files existed is exactly that message, and the video list is the
// honest stand-in.
func TestTheFileListRendersEveryFileAndFallsBackWhenItCannotKnow(t *testing.T) {
	fn := jsMethod(t, fileListJS(t), "renderFileList")
	// SINCE TOR-191 the two halves of this are in two files, and each is
	// where it belongs: reading the message is the event layer's
	// (applyFileList), building the rows is the page's (renderFileList).
	// Neither half alone is the guard - a fallback that reached the entry but
	// no row that read it, or rows built off a list nothing filled, would
	// each satisfy one of them.
	apply := jsFunc(t, eventsJS(t), "applyFileList")

	if !regexp.MustCompile(`entry\.fileList = ev\.files \|\| entry\.videos`).MatchString(apply) {
		t.Error("applyFileList does not fall back from ev.files to the video list - an " +
			"absent \"files\" key means \"cannot say\", never \"holds nothing\", and no " +
			"torrent holds no files")
	}
	if !strings.Contains(apply, "entry.fileListKnown = !!ev.files") {
		t.Error("applyFileList does not record whether the whole list was actually " +
			"known - without it the title reports one list's length as the other's")
	}
	// The rows come from the whole list, and tickability from the video one.
	if !strings.Contains(fn, "entry.fileList.map(") {
		t.Error("renderFileList does not build its rows from entry.fileList - drawing " +
			"the video list is the behaviour this ticket replaced")
	}
	if !regexp.MustCompile(`tickable = new Set\(entry\.videos\.map`).MatchString(fn) {
		t.Error("renderFileList does not decide tickability from the video list - which " +
			"file can be captured is swarm.SelectVideos' judgement (a small .mkv beside " +
			"a large one is a sample), never something a path can be re-read for here")
	}
}

// TestAnUntickableFileIsNotToldByColourAlone is the accessibility half, and
// the constraint the ticket states outright: somebody who cannot separate the
// two greys still has to know they cannot tick a row.
//
// Two carriers that are not colours, and this checks both. The checkbox is
// ABSENT - a non-video row gets no <input>, so there is nothing to click -
// and .picker-mark draws an em dash in the column the checkbox would have
// occupied, the same mark every absent metric cell in the run table already
// uses. THE ROW IS A <label> EITHER WAY (TOR-259: filelist-c's own template
// draws label.picker-file for an untickable row too, and the accepted design
// is the specification), so this no longer checks the row's TAG - only that
// no checkbox is built for one, and no `for` reaches for a control that is
// not there.
func TestAnUntickableFileIsNotToldByColourAlone(t *testing.T) {
	fn := jsMethod(t, fileListJS(t), "renderFileList")

	if !regexp.MustCompile(`createElement\("label"\)`).MatchString(fn) {
		t.Error("a file's row is not built as a <label> unconditionally - filelist-c's " +
			"own template draws label.picker-file for an untickable row too (TOR-259), " +
			"and a <span> there is a divergence from the design, not a fix for it")
	}
	if !regexp.MustCompile(`(?s)if \(video\) \{.*?box\.type = "checkbox"`).MatchString(fn) {
		t.Error("renderFileList does not build the checkbox only for a tickable row - " +
			"the checkbox's ABSENCE is what says \"you cannot tick this\" without colour")
	}
	if !strings.Contains(fn, `"picker-mark"`) || !strings.Contains(fn, `"—"`) {
		t.Error("no .picker-mark em dash on an untickable row - it is the visible, " +
			"non-colour half of the same statement, and the page's own mark for a " +
			"reading that is not there")
	}
	if !strings.Contains(fn, "WHY_NOT_VIDEO") {
		t.Error("an untickable row carries no title saying why - the reason has to be " +
			"reachable in words, not only inferred from a missing control")
	}

	css := stylesheet(t)
	grey := cssRule(t, css, `.picker-item[data-video="false"] .picker-file {`)
	if !strings.Contains(grey, "var(--ink-2)") {
		t.Errorf("an untickable row's colour is %q, want var(--ink-2)", grey)
	}
	if strings.Contains(grey, "--ink-3") {
		t.Errorf("an untickable row reads in --ink-3 (%q). TOR-158 took that level off "+
			"text entirely: it measured 3.14-4.14 against the surfaces it was painted "+
			"on, under AA's 4.5 on every one of them", grey)
	}
}

// TestTheAmberFrameIsOnlyForARowThatIsBlocking is what the list becoming
// permanent costs if nobody notices it. .picker wore a --warn border because
// it WAS the blocking state - nothing happened until somebody ticked a box -
// and a list that is now on screen for every row would wear that alarm
// against a run that is already fetching, or one that finished a month ago.
func TestTheAmberFrameIsOnlyForARowThatIsBlocking(t *testing.T) {
	css := stylesheet(t)

	resting := cssRule(t, css, ".picker {")
	if strings.Contains(resting, "var(--warn)") {
		t.Errorf(".picker wears var(--warn) at rest: %q. Since TOR-180 the list is on "+
			"screen in every state, and an amber frame says \"this is blocking\" - which "+
			"is a false alarm on a run that is already going", resting)
	}
	if !strings.Contains(resting, "var(--rule)") {
		t.Errorf(".picker's resting border is %q, want the quiet var(--rule) - the same "+
			"choice .run-again makes for an offer rather than a demand", resting)
	}

	parked := cssRule(t, css, `.picker[data-parked="true"] {`)
	if !strings.Contains(parked, "var(--warn)") {
		t.Errorf("a parked row's frame is %q, want var(--warn) - nothing at all happens "+
			"there until somebody ticks a box, which is what earns the alarm", parked)
	}
}

// TestEverythingHiddenFromJSCanActuallyBeHidden is a trap this file has
// already paid for three times (see the note above .drop-overlay[hidden]):
// a class selector setting `display` beats the UA's rule for [hidden] at
// equal specificity, so hiding such an element from JS alone does nothing at
// all and the control stays on screen.
//
// It used to check one element, .picker-foot, which TOR-181 removed along
// with the button in it. Rather than delete the guard with its subject, this
// asks the general question: for EVERY element app.js hides by setting
// `.hidden`, if any rule naming that element declares display, there must be
// a [hidden] companion.
//
// TOR-182 WIDENED IT TWICE, and both widenings caught something standing.
//
// The scope was the file list; it is now every element in the run's detail
// that app.js hides, per-file ones included - the file details moved inside
// the list, so "the file list" and "the detail" are no longer two places. The
// two elements that walked into the trap long ago and have been on screen
// ever since are .file-links (an empty <p> plus its paragraph margins under
// every file card since the rule was written) and .torrent-actions (the same,
// under every torrent's summary). Both were invisible to a reader of the diff
// that introduced them, because the CONTROL inside each - the contact-sheet
// link, Send to my client - declares no display of its own and so was hidden
// correctly, leaving only whitespace to notice.
//
// And it reads the rules by SELECTOR LIST rather than by `sel + " {"`, which
// is what makes the answer trustworthy: `.run-cancel,\n.run-priority { ... }`
// is one rule for two hidden elements, and the old form found neither of them
// and silently passed. It happens to declare no display; the point is that
// nothing was checking.
func TestEverythingHiddenFromJSCanActuallyBeHidden(t *testing.T) {
	// TWO MODULES SINCE TOR-194, read as one text on purpose: the trap this
	// guard is about is a CLASS that declares display beating the UA's
	// [hidden], and it does not care which file wrote `.hidden = true`. Four
	// of the receivers below (rowCancel, rowRaise, rowLower, detailRowEl) are
	// row elements and moved into the table element with them; the rest are
	// the detail's and stayed. Reading only app.js would have quietly dropped
	// those four out of the scan and left it passing.
	// EVERY MODULE THAT DRAWS THE DETAIL, which since TOR-195 is five rather
	// than two - and widening the scan to all of them is the point: an element
	// hidden in a module nobody scanned is exactly this trap, unguarded.
	//
	// SIX SINCE TOR-212, and the sixth is the reason the table below gained a
	// name that stands for three selectors: all three of the page's
	// disclosures now take their region off screen through ONE component
	// (accordion.js's apply, `this.region.hidden = !expanded`), so the three
	// receivers this scan used to match one selector each - detailRowEl, body
	// and metaBody - are gone and `region` is what it sees instead. Leaving
	// accordion.js out would have dropped all three regions out of the scan
	// silently, which is this guard's own failure mode rather than a new one.
	js := strings.Join([]string{servedScript(t), runTableJS(t), runDetailJS(t),
		fileListJS(t), fileDetailJS(t), accordionJS(t)}, "\n")
	css := stylesheet(t)

	// The detail's own elements the front end takes off screen, as the
	// property assignments themselves - so an element that stops being hidden
	// drops out of this list rather than failing it. FOUR receivers, because
	// the detail hides elements through four bags of them: a run's own entry,
	// a file's fentry, a file's row in the picker list (an entry the list
	// calls `row` at every point of use, since TOR-183), and - since TOR-195 -
	// the three elements' own `this`, which is where the detail's parts, the
	// list's parts and a file's parts now live. Widening this rather than
	// adding rows to the alias table below is what keeps the scan the DEFAULT:
	// a `row.x.hidden` the alias table did not know about would have been
	// invisible here, which is exactly the failure mode TOR-182 found on
	// .run-progress.
	hidden := regexp.MustCompile(`(?:entry|fentry|row|this)\.([A-Za-z]+)\.hidden = `).FindAllStringSubmatch(js, -1)
	if len(hidden) == 0 {
		t.Fatal("the front end hides nothing in a run's detail - this guard is anchored on it")
	}

	// The element behind each name, since the JS reads a property and the CSS
	// a class. Kept as a table rather than derived, because the mapping is
	// the one thing a rename would silently break. An empty string is an
	// element whose class carries no rule at all in app.css, which is the
	// one honest way to be exempt: nothing can outrank the UA's [hidden].
	//
	// ONE NAME MAY STAND FOR SEVERAL SELECTORS since TOR-212: `region` is
	// every element the shared disclosure hides, and each of the three has to
	// be checked, because the trap is per RULE - one of them declaring
	// `display` would be beaten by nothing else on the list.
	selector := map[string][]string{
		"pickerEl":    {".picker"},
		"pickerHead":  {".picker-head"},
		"pickerAll":   {".picker-all"},
		"pickerArmed": {".picker-armed"},
		// The FOUR disclosure regions, hidden by accordion.js and nothing
		// else: a torrent's detail row, a video file's own slot, the Metadata
		// block inside that, and - since TOR-232 - the run's own ledger inside
		// the detail. .file-detail is the one of the four that has ever needed
		// its own [hidden] rule, and it still has one.
		//
		// .run-again-body IS THE ONE THAT DECLARES A DISPLAY AND STILL NEEDS
		// NO COMPANION, which is the other honest way out of this trap and the
		// only one on the page: its rule is `.run-again-body:not([hidden])`,
		// so it does not MATCH while the region is hidden and there is nothing
		// for the UA's rule to lose to. ruleBodiesNaming cannot see that form
		// (the selector is not followed by `,` or `{`), so this entry passes
		// by declaring nothing - and the moment somebody writes the bare
		// `.run-again-body { display: flex }` the first draft of that patch
		// had, this line is what fails.
		"region": {".run-detail-row", ".file-detail", ".meta-body", ".run-again-body"},
		// The table's own empty-state paragraph, which came into this scan
		// with TOR-195 only because the receiver widened to `this` - it was
		// always hidden the same way, through a part the element found inside
		// itself, and nothing was looking at it.
		"emptyNote":      {"#run-list-empty"},
		"detailError":    {".run-detail-error"},
		"torrentSummary": {".torrent-summary"},
		"torrentActions": {".torrent-actions"},
		"torrentSave":    {".torrent-save"},
		"torrentSend":    {".torrent-send"},
		"againEl":        {".run-again"},
		"againGo":        {".run-again-go"},
		"againRetry":     {".run-again-retry"},
		"rowCancel":      {".run-cancel"},
		"rowRaise":       {".run-priority-up"},
		"rowLower":       {".run-priority-down"},
		// Per file, and both are inside the list's own rows since TOR-182:
		// the contact-sheet link and the progress line. `body` (the detail
		// slot a row opens onto) and `metaBody` (the metadata one level in)
		// used to be two more entries here and are NOT missing - they are
		// `region` above, hidden through the one component all three
		// disclosures share since TOR-212. They were deleted rather than left
		// as unreachable rows: a name in this table that nothing matches any
		// more looks like coverage and is not.
		"links":    {".file-links"},
		"progress": {".file-progress"},
		// TOR-183, on a file's own row and in its detail: the clear this
		// ticket adds, the sentence beside it that reports a clear which only
		// partly happened, and the reach strip a clear takes off screen
		// because there are no frames left for it to be about.
		"clear": {".picker-clear"},
		"note":  {".picker-note"},
		"reach": {".reach"},
	}

	seen := map[string]bool{}
	for _, m := range hidden {
		name := m[1]
		if seen[name] {
			continue
		}
		seen[name] = true

		sels, ok := selector[name]
		if !ok {
			t.Errorf("the front end hides %s and this test does not know which class that "+
				"is - add it to the table rather than leaving the display/[hidden] trap "+
				"unguarded for it", name)
			continue
		}
		if len(sels) == 0 {
			t.Errorf("%s is in the table with no selector at all, so nothing is checked "+
				"for it", name)
			continue
		}

		for _, sel := range sels {
			declares := false
			for _, body := range ruleBodiesNaming(css, sel) {
				if strings.Contains(body, "display:") {
					declares = true
				}
			}
			if !declares {
				continue
			}
			got := cssRule(t, css, sel+"[hidden] {")
			if !strings.Contains(got, "display: none") {
				t.Errorf("%s declares display but %s[hidden] is %q, want display: none - "+
					"without it the class rule beats the UA's and app.js hiding it does "+
					"nothing", sel, sel, got)
			}
		}
	}
	// The scan found the elements it was widened for, rather than quietly
	// matching nothing after a rename.
	// `region` replaced `body` here with TOR-212 for a reason worth stating:
	// the element this list was widened for is .file-detail, and it is still
	// covered - through the one receiver that hides all three regions now. If
	// that name stops matching, all three drop out of the scan at once.
	for _, want := range []string{"links", "torrentActions", "region"} {
		if !seen[want] {
			t.Errorf("the front end no longer hides %q. If it was renamed, rename it in the "+
				"table above too - this guard was widened to cover exactly this element, "+
				"and it caught a live instance of the trap on it", want)
		}
	}

	// AND THE ONES HIDDEN THROUGH A LOCAL ALIAS, which the scan above cannot
	// see and which are therefore the likeliest place for this trap to sit
	// unnoticed: two functions take a reference first (`const el =
	// entry.rowProgress`) and then hide `el`, so there is no
	// `entry.<name>.hidden` for a receiver-based scan to match.
	//
	// .run-progress is the live instance TOR-182 found here. It declares
	// `display: flex`, so `el.hidden = true` on a finished run never took it
	// off screen - and because renderRunProgress also sets role="progressbar"
	// and the aria-value* attributes when it shows the bar, and removes none
	// of them when it hides it, a done row kept announcing a progress bar
	// stuck at its last reading. Nothing was VISIBLE (the bar is .28rem tall
	// with no ground of its own and its segments are emptied), which is
	// exactly why it lasted: the trap's usual symptom, a control still on
	// screen, was missing.
	//
	// Kept as a small table of its own rather than folded above, because the
	// two halves are found differently and a reader has to know which is
	// which.
	//
	// ONE ROW LEFT SINCE TOR-195, and that is a real improvement rather than a
	// deletion: renderReach and renderAvail each opened with `const el =
	// fentry.reach` / `fentry.availSwarm` and then hid `el`, which is exactly
	// what the receiver-based scan above cannot see. Both are methods of the
	// file's own element now and write `this.reach.hidden` directly, so the
	// DEFAULT scan covers them - which is where this trap wants to be
	// covered. What is left is the row's own progress bar, whose alias is
	// still an alias.
	for _, alias := range []struct {
		fn, sel string
		method  bool
	}{
		{"renderRunProgress", ".run-progress", true},
	} {
		fn, sel := alias.fn, alias.sel
		var body string
		if alias.method {
			body = jsMethod(t, runTableJS(t), fn)
		} else {
			body = jsFunc(t, servedScript(t), fn)
		}
		if !strings.Contains(body, "el.hidden") {
			t.Errorf("%s no longer hides anything through a local alias. If the alias is "+
				"gone the scan above covers it and this row should go; if the function "+
				"is gone, so should the row", fn)
			continue
		}
		declares := false
		for _, rule := range ruleBodiesNaming(css, sel) {
			if strings.Contains(rule, "display:") {
				declares = true
			}
		}
		if !declares {
			continue
		}
		if got := cssRule(t, css, sel+"[hidden] {"); !strings.Contains(got, "display: none") {
			t.Errorf("%s hides %s, which declares display, but %s[hidden] is %q, want "+
				"display: none", fn, sel, sel, got)
		}
	}
}

// ruleBodiesNaming returns the declaration block of every rule whose selector
// list names sel on a line of its own - `.x {` and the `.x,` of a grouped
// selector both count. Comments are stripped first, so a brace inside one
// cannot be mistaken for a rule's.
//
// It exists because `strings.Contains(css, sel + " {")` cannot see a grouped
// rule at all, and a grouped rule declares just as much display as a lone
// one. Deliberately no more than this: every selector it is asked about is a
// plain class, and a rule reached only through a compound or a descendant
// selector is not what the [hidden] question is about.
func ruleBodiesNaming(css, sel string) []string {
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(css, "")
	re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(sel) + `\s*(?:,|\{)`)

	var out []string
	for _, loc := range re.FindAllStringIndex(live, -1) {
		rest := live[loc[0]:]
		open := strings.Index(rest, "{")
		end := strings.Index(rest, "}")
		if open < 0 || end < open {
			continue
		}
		out = append(out, rest[open+1:end])
	}
	return out
}
