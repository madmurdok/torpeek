package web

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TOR-229: THE FILE LIST BECOMES HUD DIRECTION C, AND WHAT MAKES THAT LEGAL.
//
// The direction hides the per-row price (filelist.css keeps writing
// .picker-cost and stops drawing it) and moves the cost of a tick into the
// list's own title, beside a figure in the head that says what the whole list
// would spend. Every check in this file exists because of ONE rule the page
// has kept since TOR-181: a tick's price sits where the box that spends it is,
// so nobody ticks something expensive without having read the cost.
//
// The argument for hiding the column is not "the strip looks better". It is
// that `-n` is frames PER VIDEO FILE, so every tickable row's figure is the
// SAME NUMBER, and a column of identical figures is one sentence printed once
// per row rather than a price at the point of spending. That argument only
// holds while the sentence is actually said somewhere on screen - so the
// title's `· each tick takes 8 frames` is not decoration, it is the whole of
// what keeps the rule kept. Delete it and the per-row figure has to come back.
//
// Which is why this pair is checked BY EXECUTION rather than by reading the
// module's text. A text check cannot tell a clause that is written from a
// clause that is reached: the unit is gated on three conditions, and the
// interesting cases are the ones where the gate is meant to be shut.

// costStripCase is one list, drawn by the shipped element, and what its head
// said afterwards.
type costStripCase struct {
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Total     string   `json:"total"`
	Armed     string   `json:"armed"`
	AllHidden bool     `json:"allHidden"`
	AllLabel  string   `json:"allLabel"`
	RowCosts  []string `json:"rowCosts"`
}

// fileListDriver mounts the SHIPPED <file-list> under node and reports what
// its head says in six situations.
//
// The DOM shim is the one accordion_test.go's own driver already uses, with
// one addition it needs and that one does not: an innerHTML setter, because
// build() writes the element's markup as a string and then FINDS ITS PARTS IN
// IT with querySelector. That is the point rather than an inconvenience - it
// is what makes "the template carries .picker-total" a thing this test
// observes instead of a substring it matches, and build()'s own loud throw
// names the part if the template and the lookup ever disagree.
//
// <file-detail> is stubbed, and only that. This driver is about the head of
// the list; what a row OPENS ONTO is the other side of the boundary
// file-list.js's own header draws, and building it here would drag
// accordion.js's regions in for no assertion.
const fileListDriver = `
globalThis.customElements = { define() {} };

const VOID = new Set(["input", "br", "img"]);

class ShimElement {
  constructor(tag) {
    this.tag = tag || "";
    this.children = [];
    this.parent = null;
    this.attrs = {};
    this.dataset = {};
    this.hidden = false;
    this.textContent = "";
    this.title = "";
    this._classes = new Set();
  }
  get className() { return [...this._classes].join(" "); }
  set className(v) { this._classes = new Set(String(v).split(/\s+/).filter(Boolean)); }
  get classList() {
    const s = this._classes;
    return { add: (...cs) => { for (const c of cs) s.add(c); }, contains: (c) => s.has(c) };
  }
  setAttribute(n, v) { this.attrs[n] = String(v); }
  getAttribute(n) { return n in this.attrs ? this.attrs[n] : null; }
  removeAttribute(n) { delete this.attrs[n]; }
  addEventListener() {}
  append(...kids) {
    for (const k of kids) {
      if (k.parent) k.parent.children = k.parent.children.filter((x) => x !== k);
      k.parent = this;
      this.children.push(k);
    }
  }
  replaceChildren(...kids) {
    for (const k of this.children) k.parent = null;
    this.children = [];
    this.append(...kids);
  }
  set innerHTML(html) { this.replaceChildren(...parseHTML(html)); }
  get innerHTML() { return ""; }
  querySelector(sel) {
    const want = sel.replace(/^\./, "");
    for (const kid of this.children) {
      if (kid._classes.has(want)) return kid;
      const deeper = kid.querySelector(sel);
      if (deeper) return deeper;
    }
    return null;
  }
}
globalThis.HTMLElement = ShimElement;

// Enough of a parser for the one string it is ever handed: file-list.js's
// LIST, which is nested tags with class/role attributes and no text worth
// keeping (every part's text is written by the element afterwards).
function parseHTML(html) {
  const roots = [];
  const stack = [];
  const tagRe = /<(\/?)([a-zA-Z-]+)([^>]*)>/g;
  let m;
  while ((m = tagRe.exec(html))) {
    if (m[1]) { stack.pop(); continue; }
    const el = new ShimElement(m[2]);
    const cls = /class="([^"]*)"/.exec(m[3]);
    if (cls) el.className = cls[1];
    const role = /role="([^"]*)"/.exec(m[3]);
    if (role) el.setAttribute("role", role[1]);
    if (/(^|\s)hidden(\s|$|=)/.test(m[3])) el.hidden = true;
    const parent = stack[stack.length - 1];
    if (parent) parent.append(el); else roots.push(el);
    if (!VOID.has(m[2])) stack.push(el);
  }
  return roots;
}

let detailSeq = 0;
globalThis.document = {
  createElement(tag) {
    const el = new ShimElement(tag);
    if (tag === "file-detail") {
      detailSeq += 1;
      el.regionId = "file-detail-" + detailSeq;
      el.build = () => {};
      el.mount = () => ({});
    }
    return el;
  },
};
globalThis.window = { addEventListener() {}, removeEventListener() {} };

const { FileList, setServices } = await import("./file-list.js");
const { newRunState } = await import("./state.js");

// The intake box's own -n, which passCount falls back to until this row has
// locked one of its own.
let intake = 8;
setServices({
  url: () => "",
  post: async () => ({}),
  del: async () => ({}),
  log() {},
  showError() {},
  count: () => intake,
  cancelRun() {},
});

// videos/files of one torrent: index 0..n-1, the first VIDEOS of them
// capturable, the rest not.
function torrent(files, videos) {
  const fileList = [];
  for (let i = 0; i < files; i += 1) {
    fileList.push({ index: i, path: "T/f" + i + (i < videos ? ".mkv" : ".nfo"), length: 1000 });
  }
  return { fileList, videos: fileList.slice(0, videos).map((f) => ({ index: f.index })) };
}

function draw(spec) {
  intake = spec.intake === undefined ? 8 : spec.intake;

  const entry = newRunState("r1");
  const held = torrent(spec.files, spec.videos);
  entry.fileList = held.fileList;
  entry.videos = held.videos;
  entry.fileListKnown = true;
  entry.state = spec.state;
  entry.tickable = !!spec.tickable;
  entry.tickRefusal = spec.tickRefusal || "";
  for (const i of spec.picked || []) entry.picked.add(i);
  for (const i of spec.fetching || []) entry.fetching.add(i);

  const el = new FileList();
  el.build();
  el.bind(entry);
  el.rebuild();
  el.syncFileList();
  if (spec.arm) el.armSelectAll();

  return {
    name: spec.name,
    title: el.pickerTitle.textContent,
    total: el.pickerTotal.textContent,
    armed: el.pickerArmed.textContent,
    allHidden: !!el.pickerAll.hidden,
    allLabel: el.pickerAll.textContent,
    rowCosts: [...el.rows.values()].map((r) => r.cost.textContent),
  };
}

// AND ONE LIST DRAWN TWICE, which is a different question from the six below
// and the only one that catches a figure LEFT STANDING. Each case above builds
// its own element, so a strip that never cleared what it wrote would still
// report an empty figure on a settled list - it was simply never given one.
// This arms a parked list, then settles the SAME element and re-syncs.
function lifecycle() {
  intake = 8;
  const entry = newRunState("r2");
  const held = torrent(2, 2);
  entry.fileList = held.fileList;
  entry.videos = held.videos;
  entry.fileListKnown = true;
  entry.state = "needs-action";
  entry.tickable = true;

  const el = new FileList();
  el.build();
  el.bind(entry);
  el.rebuild();
  el.syncFileList();
  el.armSelectAll();
  const armed = el.pickerTotal.textContent;

  // The run happened and ended. Both files were taken, the server closes the
  // row to ticks, and nothing is left for a press to spend.
  entry.state = "done";
  entry.tickable = false;
  entry.picked.add(0);
  entry.picked.add(1);
  el.syncFileList();

  return {
    name: "lifecycle",
    title: el.pickerTitle.textContent,
    total: el.pickerTotal.textContent,
    armed: el.pickerArmed.textContent,
    allHidden: !!el.pickerAll.hidden,
    allLabel: el.pickerAll.textContent,
    rowCosts: [armed],
  };
}

// AND A SECOND LIST DRAWN TWICE, for TOR-241's own state and the same reason
// lifecycle() exists above: a figure written once and never cleared (or, the
// mirror failure this one is built to catch, never written at all until a
// SECOND draw on the same element) is invisible to a test that only ever
// mounts a fresh one. A fresh-element case can pass "by absence" - the
// element was simply never asked to redraw with the tick that would have
// exposed the hole - so this arms nothing, parks every file unticked, ticks
// them all in place and asks the SAME element to redraw, then lets the run
// finish and asks it again.
function allTickedLifecycle() {
  intake = 8;
  const entry = newRunState("r3");
  const held = torrent(2, 2);
  entry.fileList = held.fileList;
  entry.videos = held.videos;
  entry.fileListKnown = true;
  entry.state = "needs-action";
  entry.tickable = true;

  const el = new FileList();
  el.build();
  el.bind(entry);
  el.rebuild();
  el.syncFileList();
  const parkedTitle = el.pickerTitle.textContent;

  // Every file gets ticked and the row leaves needs-action for queued - the
  // same lifecycle a real tick drives (file-list.js's own "A TICK GROWS ONE
  // RUN"). Nothing is fetching yet, so the "un-ticking a file it is
  // fetching" suffix is silent too: before TOR-241 this title carried
  // neither the unit nor anything about the pass, which is the hole.
  entry.state = "queued";
  entry.picked.add(0);
  entry.picked.add(1);
  entry.passCount = 8;
  el.syncFileList();
  const queuedTitle = el.pickerTitle.textContent;

  // The run finishes. FINAL excludes this clause exactly as it already
  // excludes the unit, on the SAME element that just carried it - proving
  // the new clause is cleared rather than merely never written.
  entry.state = "done";
  entry.tickable = false;
  el.syncFileList();
  const doneTitle = el.pickerTitle.textContent;

  return {
    name: "all-ticked-lifecycle",
    title: queuedTitle,
    total: el.pickerTotal.textContent,
    armed: el.pickerArmed.textContent,
    allHidden: !!el.pickerAll.hidden,
    allLabel: el.pickerAll.textContent,
    rowCosts: [parkedTitle, doneTitle],
  };
}

const cases = [
  // The accepted design's own card: a parked list of two videos with Select
  // all armed. 2 x 8 = 16.
  { name: "parked-armed", state: "needs-action", files: 2, videos: 2, tickable: true, arm: true },
  // Criterion 2's first edge case. One file, so the total and the unit are
  // the same number - which is exactly the shape that would let a wrong
  // arithmetic pass unnoticed if only the two-file case were checked.
  { name: "one-file", state: "needs-action", files: 1, videos: 1, tickable: true, arm: true },
  // Criterion 2's second. The server has closed this row to ticks, so there
  // is no tick for a price to be about.
  { name: "nothing-tickable", state: "done", files: 3, videos: 2, tickable: false,
    tickRefusal: "run 9c1f is done", picked: [0, 1] },
  // Nothing tickable for the other reason: every video is already asked for.
  { name: "all-taken", state: "running", files: 2, videos: 2, tickable: true,
    picked: [0, 1], fetching: [0] },
  // The case that decides where the unit is gated. A running row still
  // offering an untaken file: Select all is parked-only, so the strip's
  // figure is blank, and the title is the only carrier left.
  { name: "running-with-room", state: "running", files: 3, videos: 3, tickable: true,
    picked: [0], fetching: [0] },
  // And the count the page cannot name yet: passCount answers 0 for "the
  // server's own -n", so there is no figure to quote.
  { name: "count-unknown", state: "needs-action", files: 2, videos: 2, tickable: true, intake: 0 },
  // TOR-241's own state: queued rather than running, so nothing is fetching
  // yet and the "un-ticking a file it is fetching" suffix cannot fire either
  // - the title's suffix is empty here, and before TOR-241 so was its unit,
  // so a queued row with every file asked for said its cost nowhere at all.
  { name: "queued-all-ticked", state: "queued", files: 2, videos: 2, tickable: true,
    picked: [0, 1] },
];

process.stdout.write(JSON.stringify([...cases.map(draw), lifecycle(), allTickedLifecycle()]));
`

// runFileListDriver executes the shipped modules and returns what each list's
// head said.
func runFileListDriver(t *testing.T) map[string]costStripCase {
	t.Helper()
	node := requireNode(t)

	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatalf("writing %s into the harness directory: %v", name, err)
		}
	}
	write("package.json", `{"type":"module"}`)
	write("state.js", stateJS(t))
	write("accordion.js", accordionJS(t))
	write("file-detail.js", fileDetailJS(t))
	write("file-list.js", fileListJS(t))
	write("driver.js", fileListDriver)

	cmd := exec.Command(node, filepath.Join(dir, "driver.js"))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("node exited with an error running the shipped file list: %v\n"+
			"--- stderr ---\n%s\n--- stdout ---\n%s", err, stderr.String(), stdout.String())
	}

	var got []costStripCase
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("node's stdout was not the JSON this harness expects: %v\n"+
			"--- stdout ---\n%s\n--- stderr ---\n%s", err, stdout.String(), stderr.String())
	}
	out := map[string]costStripCase{}
	for _, c := range got {
		out[c.Name] = c
	}
	if len(out) != len(got) || len(out) == 0 {
		t.Fatalf("the driver reported %d cases under %d names; each case has to be "+
			"asked for by name or a silently dropped one reads as a pass", len(got), len(out))
	}
	return out
}

func stripCase(t *testing.T, all map[string]costStripCase, name string) costStripCase {
	t.Helper()
	c, ok := all[name]
	if !ok {
		t.Fatalf("the driver drew no %q list; this test names its cases, so one that "+
			"stopped being drawn must fail rather than pass by absence", name)
	}
	return c
}

// TestTheCostStripStatesTheUnitAndTheTotalFromOneArithmetic is criterion 1:
// the per-tick unit is in the list's title AND .picker-total carries the
// strip's figure, both driven by the same arithmetic that fills .picker-armed.
//
// BY EXECUTION, because that pair is what makes the direction legal rather
// than a style choice, and because the failure this guards against is
// arithmetic rather than absence: a .picker-total written from its own
// multiplication would satisfy every text check ever written about it and
// still be able to disagree with the sentence beside it.
func TestTheCostStripStatesTheUnitAndTheTotalFromOneArithmetic(t *testing.T) {
	all := runFileListDriver(t)

	// The accepted design's own numbers: two video files at 8 frames each.
	armed := stripCase(t, all, "parked-armed")
	if armed.Total != "16" {
		t.Errorf("the strip's figure on an armed two-file list is %q, want %q - without "+
			"it this is a tinted head rather than a cost strip, which is the thing "+
			"direction C IS", armed.Total, "16")
	}
	if !strings.Contains(armed.Armed, "2 file(s) × 8 = 16 frames") {
		t.Errorf("the armed sentence is %q and does not state the multiplication", armed.Armed)
	}
	// ONE ARITHMETIC, AND THIS IS WHERE THAT IS ACTUALLY SHOWN: the figure is
	// the product the sentence beside it spells out, read off the rendered
	// head rather than off the source. A second sum in the strip would pass
	// every substring check and fail here the moment the two drifted.
	if !strings.Contains(armed.Armed, "= "+armed.Total+" frames") {
		t.Errorf("the strip says %q and the sentence beside it says %q; they are meant "+
			"to be one number said twice, so a figure the sentence does not end in is a "+
			"second sum", armed.Total, armed.Armed)
	}
	if !strings.Contains(armed.AllLabel, armed.Total+" frames") {
		t.Errorf("the armed button says %q, which does not name the strip's own figure "+
			"%q - three carriers of one total, or it is not one total", armed.AllLabel, armed.Total)
	}
	if !strings.Contains(armed.Title, "· each tick takes 8 frames") {
		t.Fatalf("the list's title is %q and does not say what ONE tick costs. That "+
			"clause is what makes hiding the per-row figure legal: without it the price "+
			"of a tick is nowhere on screen, and .picker-cost has to come back",
			armed.Title)
	}

	// And the count is followed live, not baked: the unit and the total both
	// come from passCount, so a list the page cannot yet price says neither.
	unknown := stripCase(t, all, "count-unknown")
	if unknown.Total != "" {
		t.Errorf("with no frame count known the strip shows %q; a nought is a figure and "+
			"this is an absence - the sentence beside it says \"at the server's own frame "+
			"count\" in words instead", unknown.Total)
	}
	if strings.Contains(unknown.Title, "each tick takes") {
		t.Errorf("the title is %q and quotes a per-tick cost the page does not know; "+
			"\"each tick takes server default\" states nothing", unknown.Title)
	}
}

// TestNothingHasLostThePriceOfATick is criterion 2, and it is the one this
// direction can actually get wrong: the per-row figure is no longer drawn, so
// for every list that CAN be ticked something else has to say what a tick
// costs, and for every list that cannot there must be nothing left claiming
// one.
//
// The two edge cases the ticket names are here as cases rather than as
// reasoning, because both are places the gate could be shut for the wrong
// reason: a list of ONE file (where the total and the unit are the same
// number, so a wrong one is invisible in the two-file case) and a list where
// NOTHING is tickable (where the honest answer is silence, and the failure
// would be a sentence about a gesture nobody has).
func TestNothingHasLostThePriceOfATick(t *testing.T) {
	all := runFileListDriver(t)

	// EDGE CASE ONE: one file. The unit is per file, so it reads exactly as it
	// does on a season pack, and the total is that one file's own price.
	one := stripCase(t, all, "one-file")
	if !strings.Contains(one.Title, "· each tick takes 8 frames") {
		t.Errorf("a one-file list's title is %q and does not price a tick. The unit is "+
			"PER FILE, so a list of one is the case where it is least tempting to state "+
			"and exactly as true", one.Title)
	}
	if one.Total != "8" {
		t.Errorf("a one-file armed list's strip says %q, want \"8\" - one file at eight "+
			"frames", one.Total)
	}
	if !strings.Contains(one.Armed, "1 file(s) × 8 = 8 frames") {
		t.Errorf("a one-file armed sentence is %q", one.Armed)
	}

	// EDGE CASE TWO: nothing is tickable, because the server has closed the
	// row. There is no tick, so there is no price - and nothing may claim one.
	closed := stripCase(t, all, "nothing-tickable")
	if strings.Contains(closed.Title, "each tick takes") {
		t.Errorf("a list the server refuses ticks on says %q - it prices a gesture "+
			"nobody on this row has. The refusal itself is on each box, in the server's "+
			"own words", closed.Title)
	}
	if closed.Total != "" {
		t.Errorf("a list that can spend nothing shows %q in the strip; :empty is what "+
			"takes the box away, and it only gets to when nothing is written", closed.Total)
	}
	if !closed.AllHidden {
		t.Error("Select all is on offer on a row the server has closed")
	}

	// And the same absence for the other reason: every video already asked
	// for, so there is nothing left a tick could reach.
	taken := stripCase(t, all, "all-taken")
	if strings.Contains(taken.Title, "each tick takes") {
		t.Errorf("a list with every video already asked for says %q - the price is of a "+
			"tick, and there is no box left to tick", taken.Title)
	}

	// A FIGURE IS ALSO SOMETHING THAT HAS TO BE TAKEN AWAY, and that is a
	// different claim from every one above: the cases above each draw a fresh
	// list, so a strip that wrote a figure and never cleared it would report
	// an empty one here purely by never having been given anything. This is
	// the same element, armed while parked and then settled - which is what a
	// run actually does to a list somebody armed and then let run.
	//
	// Measured: without the clearing write this test passed and only this
	// case failed, which is why it exists as a case rather than as a line.
	life := stripCase(t, all, "lifecycle")
	if life.RowCosts[0] != "16" {
		t.Fatalf("the lifecycle list armed to %q rather than 16, so the second half of "+
			"this case is not measuring a figure being taken away", life.RowCosts[0])
	}
	if life.Total != "" {
		t.Errorf("a list that was armed and then settled still shows %q in the strip. "+
			"The run is over and there is nothing left to spend - a figure standing over "+
			"it is a price for a gesture nobody has any more", life.Total)
	}
	if life.Armed != "" {
		t.Errorf("the armed sentence survived the run: %q", life.Armed)
	}
	if strings.Contains(life.Title, "each tick takes") {
		t.Errorf("the settled title still prices a tick: %q", life.Title)
	}

	// THE CASE THAT DECIDES WHERE THE CLAUSE IS GATED, and the reason it is
	// not gated on the parked state. Select all is parked-only, so the strip's
	// figure is blank on a running row - and the per-row figure is not drawn -
	// so if the title stayed quiet here a person could tick a file on a
	// fetching torrent with no price on screen at all.
	running := stripCase(t, all, "running-with-room")
	if running.Total != "" {
		t.Errorf("a running list shows %q in the strip; that figure is what a press of "+
			"Select all would spend and there is no such press here", running.Total)
	}
	if !running.AllHidden {
		t.Error("Select all is offered on a running row, which would undo in one press " +
			"the choice not to take the rest")
	}
	if !strings.Contains(running.Title, "· each tick takes 8 frames") {
		t.Fatalf("a running row that still offers an untaken file says %q. Nothing else "+
			"on this list prices a tick - the strip's figure is blank and the per-row "+
			"figure is not drawn - so gating the clause on the parked state would take "+
			"the price off screen entirely here", running.Title)
	}
	// It still says the stop's scope too: TOR-184's sentence and TOR-229's
	// clause share this line and neither may push the other off it.
	if !strings.Contains(running.Title, "stops this torrent's fetch") {
		t.Errorf("the running row's title is %q and no longer carries the stop's scope, "+
			"which is TOR-184's one on-screen carrier", running.Title)
	}

	// AND THE ROW STILL WRITES THE FIGURE IT NO LONGER DRAWS. This is what
	// makes "put the price back" one deleted declaration rather than a
	// restored column, and it is the claim filelist.css's own comment makes.
	if len(running.RowCosts) != 3 {
		t.Fatalf("the running list drew %d rows, want 3", len(running.RowCosts))
	}
	written := 0
	for _, c := range running.RowCosts {
		if c != "" {
			written++
		}
	}
	if written != 2 {
		t.Errorf("the rows' own price spans hold %v; two of these three files have not "+
			"been asked for, so two figures should still be WRITTEN even though the "+
			"stylesheet does not draw them", running.RowCosts)
	}
}

// TestAQueuedRowWithEveryFileTickedStatesThePassSpend is TOR-241: the third
// state TOR-229's own criterion 2 did not name (a one-file list, a list with
// nothing tickable) and TOR-233 found by looking at a real row - everything
// tickable, all of it ticked. Both existing gates are correctly silent here
// (the unit has no tick left to be about, the strip has nothing left for
// Select all to start), which used to mean the row's cost was nowhere.
func TestAQueuedRowWithEveryFileTickedStatesThePassSpend(t *testing.T) {
	all := runFileListDriver(t)

	// THE STATE ITSELF: queued rather than running, so the suffix that would
	// otherwise say something ("un-ticking a file it is fetching stops this
	// torrent's fetch") is silent too - nothing is fetching a queued row yet.
	// Before TOR-241 this title said only "2 file(s), 2 video".
	queued := stripCase(t, all, "queued-all-ticked")
	if !strings.Contains(queued.Title, "this pass spends 2 file(s) × 8 = 16 frames") {
		t.Fatalf("a queued row with every file ticked has title %q and does not state "+
			"what the pass will spend", queued.Title)
	}
	if strings.Contains(queued.Title, "each tick takes") {
		t.Errorf("a queued row with nothing left to tick still prices ONE tick: %q - "+
			"there is no box left for that sentence to be about", queued.Title)
	}
	// NEITHER EXISTING GATE IS LOOSENED: the strip stays blank (queued is not
	// parked, so Select all was never on offer here regardless of TOR-241),
	// which is criterion 2's own reasoning, untouched.
	if queued.Total != "" {
		t.Errorf("a queued row's strip shows %q; Select all is parked-only and this row "+
			"is queued, so the figure that prices ITS press must stay blank", queued.Total)
	}
	if !queued.AllHidden {
		t.Error("Select all is offered on a queued row, which syncSelectAll restricts to " +
			"the parked state")
	}

	// THE SAME STATE REACHED THE WAY A PERSON REACHES IT: a running row that
	// still holds a file mid-fetch and has every video ticked (the existing
	// all-taken case) gets the same clause - it is priced by "every video
	// asked for", not by which non-final state carries that.
	taken := stripCase(t, all, "all-taken")
	if !strings.Contains(taken.Title, "this pass spends 2 file(s) × 8 = 16 frames") {
		t.Errorf("a running row with every video already asked for has title %q and does "+
			"not state the pass's spend either", taken.Title)
	}

	// ONE LIST DRAWN TWICE, following TOR-229's own lifecycle() above: a
	// figure written once and never cleared - or, the mirror failure, one
	// that only ever appears because the case built a fresh element already
	// in the state that should carry it - is invisible to a test that mounts
	// once and asserts. This list starts parked with nothing ticked, has
	// every file ticked in place, and is asked to redraw the SAME element.
	life := stripCase(t, all, "all-ticked-lifecycle")
	if !strings.Contains(life.Title, "this pass spends 2 file(s) × 8 = 16 frames") {
		t.Fatalf("the same element, redrawn after every file was ticked, has title %q - "+
			"the clause has to appear on a redraw, not only on a list built fresh already "+
			"in this state", life.Title)
	}
	parkedBefore := life.RowCosts[0]
	if strings.Contains(parkedBefore, "this pass spends") {
		t.Errorf("the SAME element's title read %q while still parked with nothing "+
			"ticked - the pass-spend clause fired before there was a pass", parkedBefore)
	}
	if !strings.Contains(parkedBefore, "· each tick takes 8 frames") {
		t.Errorf("the parked title (before any tick) is %q and lost the per-tick unit, "+
			"which TOR-229 already established there", parkedBefore)
	}
	doneAfter := life.RowCosts[1]
	if strings.Contains(doneAfter, "this pass spends") {
		t.Errorf("the SAME element's title still read %q once the run finished - FINAL "+
			"rows are a record (framesOnDisk, the per-file Clear), not a spend still ahead, "+
			"and this clause has to clear the way the unit already does", doneAfter)
	}

	// AND THE NEIGHBOURING STATES THIS CLAUSE MUST NOT REACH INTO, so a
	// change that widened the gate rather than adding a sibling clause would
	// be caught here rather than only by the two tests above.
	one := stripCase(t, all, "one-file")
	if strings.Contains(one.Title, "this pass spends") {
		t.Errorf("a one-file list still offering its only tick says %q - there is a tick "+
			"left, so this is the unit's case and not this clause's", one.Title)
	}
	closed := stripCase(t, all, "nothing-tickable")
	if strings.Contains(closed.Title, "this pass spends") {
		t.Errorf("a FINAL, closed row says %q - its frames are a record, not a pass still "+
			"ahead", closed.Title)
	}
	running := stripCase(t, all, "running-with-room")
	if strings.Contains(running.Title, "this pass spends") {
		t.Errorf("a running row that still has an untaken file says %q - there is a tick "+
			"left, so the unit's clause is the one that must carry the price here", running.Title)
	}
}

// TestThePerRowPriceIsHiddenAndNotRemoved holds the other half of that claim,
// in the stylesheet: the rule is still there, still amber, and hidden by one
// declaration. Deleting that declaration is the whole of putting the column
// back, which is what lets TOR-229 be reversed without being rebuilt.
func TestThePerRowPriceIsHiddenAndNotRemoved(t *testing.T) {
	css := stylesheet(t)

	cost := cssRule(t, css, ".picker-cost {")
	if !strings.Contains(cost, "display: none") {
		t.Errorf(".picker-cost is %q and is still drawn. Direction C's whole content "+
			"change is that the per-row figure comes off, because -n is per video file "+
			"and every row's figure is the same number", cost)
	}
	if !strings.Contains(cost, "var(--warn)") {
		t.Errorf(".picker-cost is %q; the rule is meant to survive intact so that "+
			"putting the figure back is deleting one declaration rather than writing a "+
			"column again", cost)
	}
}

// TestTheOpenRowIsMarkedByTheChevronAlone is the handoff note TOR-226 left,
// asserted rather than trusted. That ticket DELETED filelist.css's inset rail
// on .picker-file[data-expanded="true"] - the chevron in base.css already says
// "this is open" identically at every depth, so a second rail was a second
// source for one fact - and accordion.js stopped writing the attribute at this
// level at all.
//
// The accepted patch for TOR-229 carries two rules keyed on that selector: a
// `box-shadow: none` no-op and a chevron of its own. Neither was folded in.
// The no-op is exactly what TOR-226 refused (and what
// TestTheLevelsLooksAreTheStylesheetsOwn treats as an error), and the chevron
// is base.css's since TOR-212, so a second copy here would be the same
// two-sources defect wearing a different declaration.
//
// This check is narrower than that test and complements it: that one counts
// dressing rules across the whole served stylesheet, this one says the
// SELECTOR SHAPE is gone from the file that used to own it, which is what a
// later patch would reintroduce by paste.
func TestTheOpenRowIsMarkedByTheChevronAlone(t *testing.T) {
	b, err := os.ReadFile("assets/filelist.css")
	if err != nil {
		t.Fatalf("reading the embedded filelist.css: %v", err)
	}
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")

	if strings.Contains(live, `[data-expanded=`) {
		t.Errorf("filelist.css has a rule keyed on data-expanded outside a comment. "+
			"Level 2's rail came out in TOR-226 and accordion.js no longer writes the "+
			"attribute on .picker-file at all, so such a rule is dead as well as a "+
			"second source for what the chevron already says:\n%s",
			strings.Join(dataExpandedLines(live), "\n"))
	}

	// And what replaced it is on screen without being hovered: the name of a
	// row that opens is underlined at rest.
	css := stylesheet(t)
	rule := cssRule(t, css, `.picker-item[data-detail="true"] > .picker-file .picker-name {`)
	if !strings.Contains(rule, "text-decoration: underline") {
		t.Errorf("an openable row's name is %q and is not underlined; the cursor is only "+
			"news to somebody already pointing at it", rule)
	}
	hover := cssRule(t, css, `.picker-item[data-detail="true"] > .picker-file:hover .picker-name {`)
	if !strings.Contains(hover, "var(--accent)") {
		t.Errorf("the underline is %q under the pointer, want the accent - which is "+
			"exactly what \"where you are\" means", hover)
	}
}

func dataExpandedLines(css string) []string {
	var out []string
	for _, line := range strings.Split(css, "\n") {
		if strings.Contains(line, "[data-expanded=") {
			out = append(out, "  "+strings.TrimSpace(line))
		}
	}
	return out
}

// TestTheCostStripIsDrawnFromTokensAndNoPatchScaffoldingSurvives is the fold-in
// discipline the master handoff states for every patch, checked for this one:
// tokens declared once, doubled selectors gone, no webfont @import, and the
// mono's single weight respected.
//
// AND ONE THIS PATCH IS THE FIRST TO NEED. The checkbox's tick is a background
// SVG - an <input> is a replaced element, so a pseudo-element on one is not
// guaranteed - and a data URI cannot contain a var(), so its ink is a colour
// literal. Written the only way a URI can write one, `%23` for the `#`, it is
// invisible to TestEveryColourComesFromAToken's own regex: that scan looks for
// a literal hash. So the escaped form is checked here, and the value is
// compared against the token it duplicates, which is the part that would
// otherwise drift in silence.
func TestTheCostStripIsDrawnFromTokensAndNoPatchScaffoldingSurvives(t *testing.T) {
	css := stylesheet(t)

	for _, tok := range []string{"--warn-glow", "--tick-mark"} {
		re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(tok) + `:`)
		if n := len(re.FindAllString(css, -1)); n != 1 {
			t.Errorf("%s is declared %d times in the served stylesheet, want exactly 1", tok, n)
		}
	}

	// The doubled selectors the preview host needs and the real sheet must
	// not carry - the same scaffolding TOR-227 and TOR-228 each dropped.
	if strings.Contains(css, ".picker.picker") {
		t.Error("the served stylesheet still contains a doubled .picker.picker selector - " +
			"it exists only so the patch wins in the preview host's own <head>, where " +
			"the sheet it patches is injected twice; inside filelist.css a single class " +
			"is correct")
	}

	// THE URL-ESCAPED LITERAL, which is the one shape the colour guard cannot
	// see. Outside :root there must be none at all.
	root := strings.Index(css, ":root {")
	if root < 0 {
		t.Fatal("the served stylesheet declares no :root token rule")
	}
	end := strings.Index(css[root:], "\n}\n")
	outside := css[:root] + css[root+end:]
	outside = regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(outside, "")
	if m := regexp.MustCompile(`%23[0-9a-fA-F]{3,8}`).FindString(outside); m != "" {
		t.Errorf("a URL-escaped colour literal %q sits outside the :root token rule. "+
			"TestEveryColourComesFromAToken looks for a literal '#' and cannot see this "+
			"form, so escaping one is how a colour gets past that guard", m)
	}

	// And inside it, the tick's ink is --plate-ink's own value rather than a
	// second near-black nobody would notice diverging.
	// [^\n] rather than [^;]: the value is a data URI and `image/svg+xml;utf8`
	// carries a semicolon of its own, so a declaration-shaped scan stops
	// inside the media type and finds nothing.
	tick := regexp.MustCompile(`--tick-mark:[^\n]*stroke='%23([0-9a-fA-F]{6})'`).FindStringSubmatch(css)
	if tick == nil {
		t.Fatal("--tick-mark does not draw a stroke in an escaped hex colour, so the " +
			"comparison below has nothing to make; if the mark stopped being an SVG " +
			"path, say what it is instead rather than leaving this unchecked")
	}
	ink := block(t, css, ":root {")["--plate-ink"]
	if !strings.EqualFold("#"+tick[1], strings.TrimSpace(ink)) {
		t.Errorf("the tick is drawn in #%s and --plate-ink is %q. var() cannot be "+
			"substituted inside a data URI, so the ink of every filled accent strip is "+
			"written out a second time there - and the only thing keeping the two in "+
			"step is this comparison", tick[1], ink)
	}

	// The mark itself is a BACKGROUND on the input, not a pseudo-element on
	// one: that is the invented pattern, and the reason for it is that an
	// <input> is a replaced element.
	checked := cssRule(t, css, `.picker input[type="checkbox"]:checked {`)
	if !strings.Contains(checked, "background-image: var(--tick-mark)") {
		t.Errorf("a ticked box is %q and does not draw its mark as a background image. "+
			"An <input> is a replaced element, so ::before on one is not guaranteed to "+
			"render - the accepted design's first draft used one and drew a blank cyan "+
			"box", checked)
	}
	if strings.Contains(css, `input[type="checkbox"]:checked::before`) ||
		strings.Contains(css, `input[type="checkbox"]::before`) {
		t.Error("the tick is drawn with a pseudo-element on the <input> - the one thing " +
			"this pattern exists to avoid")
	}
	rest := cssRule(t, css, `.picker input[type="checkbox"] {`)
	if !strings.Contains(rest, "appearance: none") {
		t.Errorf("the box is %q; without appearance:none the native control is still "+
			"drawn and neither the chamfer nor the mark above it can be seen", rest)
	}

	// The strip's figure: amber, glowed from the token, and taken off screen
	// by :empty rather than by anything that could beat the UA's [hidden].
	total := cssRule(t, css, ".picker-total {")
	if !strings.Contains(total, "var(--warn)") {
		t.Errorf(".picker-total is %q, want var(--warn) - it is what a press would "+
			"SPEND, and the accent means \"live, or where you are\"", total)
	}
	if strings.Contains(total, "var(--accent)") {
		t.Errorf(".picker-total is %q and wears the accent", total)
	}
	if !strings.Contains(total, "text-shadow: var(--warn-glow)") {
		t.Errorf(".picker-total is %q; the glow has to follow the digits, so it is a "+
			"text-shadow from a token rather than a literal or a box-shadow", total)
	}
	if got := cssRule(t, css, ".picker-total:empty {"); !strings.Contains(got, "display: none") {
		t.Errorf(".picker-total:empty is %q, want display: none - a settled list spends "+
			"nothing and must show nothing", got)
	}

	// The em dash keeps the ink level TOR-158 left it at. The accepted patch
	// asks for --ink-3 here and does not get it: that level was taken off text
	// altogether after measuring 3.14-4.14 against the surfaces it is painted
	// on, and "the em dash every absent cell renders" is named in that
	// ticket's own list of what was failing.
	mark := cssRule(t, css, ".picker-mark {")
	if strings.Contains(mark, "--ink-3") {
		t.Errorf(".picker-mark is %q and reads in --ink-3, which TOR-158 took off text "+
			"for failing AA on every surface it sits on", mark)
	}
	// And it is the width of the control it stands in for, or the names below
	// a tickable row and an untickable one stop being one column.
	if !strings.Contains(mark, "width: 18px") {
		t.Errorf(".picker-mark is %q; the tick beside it is a declared 18px, so any "+
			"other width steps the name column sideways on every non-video row", mark)
	}
}

// TestTheExportCarriesTheCostStrip is the guard TOR-227 learned to write the
// hard way, applied to this ticket's markup change.
//
// That ticket named three call sites for a rename, was wrong twice, and a
// fourth file - the React bridge - silently kept the old name and needed a
// follow-up commit. So this does not take a list of files from anywhere: it
// WALKS the export tree, finds every file that carries a .picker-head, and
// requires each of them to carry the strip's figure too. A new card, or a
// bridge that starts writing this markup itself, is caught by the walk rather
// than by somebody remembering to add it here.
//
// Today the walk finds exactly two, and both are .html: the two bridges render
// a bare custom element and let it write its own markup. The floor below is
// what stops a broken walk from passing as "nothing to check".
//
// The walk itself is walkExportMarkup (exportwalk_test.go) - TOR-236 pulled
// it out after finding this file, exportruntablegrid_test.go and
// rundetailb2_test.go had each grown their own copy of it independently.
func TestTheExportCarriesTheCostStrip(t *testing.T) {
	const root = "../../.design-sync/export"

	type carrier struct{ path, attr, page string }
	var carriers []carrier
	walkExportMarkup(t, func(path, attr, page string) {
		if strings.Contains(page, "picker-head") {
			carriers = append(carriers, carrier{path, attr, page})
		}
	})
	if len(carriers) < 2 {
		t.Fatalf("only %d export file(s) carry a .picker-head: %v. Two cards draw this "+
			"list - FileList's own and RunDetail's abbreviated one - so a shorter answer "+
			"means the walk broke rather than that the markup moved", len(carriers), carriers)
	}

	for _, c := range carriers {
		// class for a card, className for a bridge - the same per-file
		// distinction TestTheExportCarriesTheRenamedPlate makes, decided by
		// the file rather than by a list somebody keeps in step by hand.
		heads := strings.Count(c.page, c.attr+`="picker-head"`)
		totals := strings.Count(c.page, c.attr+`="picker-total"`)
		if heads == 0 {
			t.Errorf("%s names a picker-head but not as %s=\"picker-head\" - this check "+
				"cannot pair its heads with its figures", c.path, c.attr)
			continue
		}
		if totals != heads {
			t.Errorf("%s has %d %s=\"picker-head\" and %d %s=\"picker-total\". The "+
				"element writes one figure into every head it builds, so a card that "+
				"draws a head without one is showing a strip torpeek does not serve",
				c.path, heads, c.attr, totals, c.attr)
		}
	}

	// AND THE UNIT, on the one card that shows a list a tick can still reach.
	// FileList.html is four lists, and the two whose rows are tickable are
	// where the price of a tick has to be readable - a card that dropped the
	// clause would be telling a design that direction C hides the price and
	// says nothing in its place.
	b, err := os.ReadFile(root + "/components/files/FileList/FileList.html")
	if err != nil {
		t.Fatalf("reading the FileList card: %v", err)
	}
	if n := strings.Count(string(b), "· each tick takes 8 frames"); n != 3 {
		t.Errorf("the FileList card states the per-tick unit %d times, want 3 - the "+
			"running, queued and parked lists each still have a box a tick can reach, "+
			"and the settled one does not", n)
	}
}
