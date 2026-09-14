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

// TOR-232 folds in HUD direction B2 (docs/templates/rundetail-b2/), the last
// of the seven patches: the file list first, the run's own offer last and
// behind a disclosure, Send to my client moved up into the pinned header
// group, and the offer's arithmetic redrawn as a ledger.
//
// MOST OF THIS DIRECTION IS NOT CSS, which is what these tests are shaped by.
// Three of its four changes are markup or a line of JS, and every one of them
// is the kind that a stylesheet check cannot see:
//
//   - the reorder is a REORDER, not `order`. Both look identical in a
//     screenshot and only one of them gives a keyboard the same sequence the
//     eye gets, so what is checked is DOM order.
//   - the disclosure is the SHARED Accordion, and the open state is on the
//     record rather than in it. A hand-rolled fourth disclosure would pass
//     every appearance check ever written and diverge on the first re-sort.
//   - the teaser has to say what the hidden body holds - including when what
//     it holds is nothing to top up, which is the case a "does it show the
//     figure" test would never reach.
//
// So the middle of this file is EXECUTED: it mounts the shipped <run-detail>
// under node and reads back what it drew. The static checks around it are for
// the things execution cannot see (a token declared twice, the patch's own
// preview scaffolding shipped) and for the export card, which runs no script.

// ---------------------------------------------------------------------------
// THE EXECUTED HALF

// runDetailDriver mounts the SHIPPED <run-detail> under node with a DOM small
// enough to fit in this file, and reports what it actually built.
//
// WHAT IS REAL HERE: run-detail.js, accordion.js and state.js are the embedded
// files, unmodified. build() writes DETAIL as a string and then FINDS ITS
// PARTS IN IT with querySelector, which is the point rather than an
// inconvenience - "the template carries a .run-again-teaser" is a thing this
// test observes rather than a substring it matches, and build()'s own loud
// throw names the part if the template and the lookup ever disagree. The
// disclosure is the real Accordion over the real markup, so its containment
// refusals apply to this element exactly as they do to the other three.
//
// <file-list> is stubbed, and only that: what a run's detail holds one level
// in is the other side of the boundary run-detail.js's own header draws, and
// building it here would drag the whole file tree in for no assertion. Its
// POSITION is not stubbed - the stub is a real node in the real subtree, so
// where build() puts it is what this reads.
const runDetailDriver = `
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
    this.disabled = false;
    this._classes = new Set();
    this._listeners = new Map();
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
  toggleAttribute(n, on) { if (on) this.attrs[n] = ""; else delete this.attrs[n]; }
  addEventListener(type, fn) {
    if (!this._listeners.has(type)) this._listeners.set(type, []);
    this._listeners.get(type).push(fn);
  }
  fire(type) { for (const fn of this._listeners.get(type) || []) fn({}); }
  // The DOM's own containment, transitively - which is what accordion.js's
  // constructor asks, and a shim comparing direct parents only would make
  // every containment refusal pass for the wrong reason.
  contains(other) {
    for (let n = other; n; n = n.parent) if (n === this) return true;
    return false;
  }
  // Relocating, exactly as the real append does: a node already somewhere
  // else is MOVED rather than copied, which is what makes the re-sort's own
  // move reproducible below.
  append(...kids) {
    for (const k of kids) {
      if (k.parent) k.parent.children = k.parent.children.filter((x) => x !== k);
      k.parent = this;
      this.children.push(k);
    }
  }
  insertBefore(node, ref) {
    if (node.parent) node.parent.children = node.parent.children.filter((x) => x !== node);
    const at = this.children.indexOf(ref);
    if (at < 0) throw new Error("insertBefore: the reference node is not a child");
    node.parent = this;
    this.children.splice(at, 0, node);
    return node;
  }
  replaceChildren(...kids) {
    for (const k of this.children) k.parent = null;
    this.children = [];
    this.append(...kids);
  }
  set innerHTML(html) { this.replaceChildren(...parseHTML(html)); }
  get innerHTML() { return ""; }
  // Class selectors, optionally descendant-chained - which run-detail.js's
  // own lookups need (".run-detail-header .run-badge").
  querySelector(sel) {
    const steps = sel.trim().split(/\s+/).map((s) => s.replace(/^\./, ""));
    const find = (node, i) => {
      for (const kid of node.children) {
        if (kid._classes.has(steps[i])) {
          if (i === steps.length - 1) return kid;
          const deeper = find(kid, i + 1);
          if (deeper) return deeper;
        }
        const deeper = find(kid, i);
        if (deeper) return deeper;
      }
      return null;
    };
    return find(this, 0);
  }
}
globalThis.HTMLElement = ShimElement;

// Enough of a parser for the one string it is ever handed: run-detail.js's
// DETAIL. Nested tags with class/aria/title attributes, and no text worth
// keeping - every part's text is written by the element afterwards.
function parseHTML(html) {
  const roots = [];
  const stack = [];
  const tagRe = /<(\/?)([a-zA-Z0-9-]+)([^>]*)>/g;
  let m;
  while ((m = tagRe.exec(html))) {
    if (m[1]) { stack.pop(); continue; }
    const el = new ShimElement(m[2]);
    const cls = /class="([^"]*)"/.exec(m[3]);
    if (cls) el.className = cls[1];
    const aria = /aria-expanded="([^"]*)"/.exec(m[3]);
    if (aria) el.setAttribute("aria-expanded", aria[1]);
    if (/(^|\s)hidden(\s|$|=)/.test(m[3])) el.hidden = true;
    if (/(^|\s)data-idle(\s|$|=)/.test(m[3])) el.setAttribute("data-idle", "");
    const parent = stack[stack.length - 1];
    if (parent) parent.append(el); else roots.push(el);
    if (!VOID.has(m[2])) stack.push(el);
  }
  return roots;
}

globalThis.document = {
  createElement(tag) {
    const el = new ShimElement(tag);
    if (tag === "file-list") {
      el.build = () => {};
      el.bind = () => {};
      el.syncFileList = () => {};
      el.reset = () => {};
    }
    return el;
  },
};
globalThis.window = { addEventListener() {}, removeEventListener() {} };
globalThis.fetch = () => new Promise(() => {});

const { RunDetail, setServices } = await import("./run-detail.js");
const { newRunState } = await import("./state.js");
const { Accordion } = await import("./accordion.js");

setServices({
  url: (p) => ({ searchParams: { set() {} }, toString: () => p }),
  post: async () => ({}),
  log() {},
  showError() {},
  redraw() {},
  cancelRun() {},
});

const build = () => {
  const el = new RunDetail();
  el.build();
  return el;
};

// A settled run's entry, with whatever answer the endpoint gave it.
function settled(state, topup) {
  const entry = newRunState("r1");
  entry.state = state;
  entry.infohash = "5a8062c07b3e6a1d0c9f4b2e8a1d7c3f5e9b0a24";
  entry.topup = topup;
  return entry;
}

// The set the design's own card is drawn from: three files, eight frames each,
// nineteen taken, five still missing across two of them.
const files = [
  { index: 0, path: "T/01.mkv", captured: 8, planned: 8 },
  { index: 1, path: "T/02.mkv", captured: 5, planned: 8 },
  { index: 2, path: "T/03.mkv", captured: 6, planned: 8 },
];
const priced = (over) => Object.assign({
  count: 8, files, captured: 19, remaining: 5,
  offer_bytes: 402653184, raise_helps: true,
  limit: "traffic", ceiling_bytes: 2147483648,
}, over || {});

// ---------------------------------------------------------------------------
// 1. THE SHAPE THE MARKUP ACTUALLY HAS, read off a built element.
const shapeEl = build();
const structure = {
  detail: shapeEl.detailEl.children.map((c) => c.className || c.tag),
  headerActions: shapeEl.querySelector(".run-detail-header-actions").children
    .map((c) => c.className),
  againBody: shapeEl.againBody.children.map((c) => c.className),
  // What the disclosure wrote on the box at construction, and on the mark.
  boxLevel: shapeEl.againEl.dataset.accordionLevel,
  boxName: shapeEl.againEl.dataset.accordion,
  marked: shapeEl.againMark.classList.contains("disclosure-mark"),
  // The mark is a CHILD of the toggle, not the toggle - base.css reaches it
  // as "[aria-expanded] > .disclosure-mark".
  markIsChild: shapeEl.againToggle.children.indexOf(shapeEl.againMark) === 0,
  toggleMarked: shapeEl.againToggle.classList.contains("disclosure-mark"),
  // Closed to begin with, from the template alone - the record agrees.
  ariaAtBuild: shapeEl.againToggle.getAttribute("aria-expanded"),
  bodyHiddenAtBuild: shapeEl.againBody.hidden,
  recordAtBuild: newRunState("r0").againExpanded,
};

// ---------------------------------------------------------------------------
// 2. THE DISCLOSURE, AND WHERE THE STATE LIVES.
const moveEl = build();
const moveEntry = settled("done", priced());
moveEl.bind(moveEntry);
moveEl.renderAgain();

const readOpen = (el, entry) => ({
  aria: el.againToggle.getAttribute("aria-expanded"),
  bodyHidden: el.againBody.hidden,
  record: entry.againExpanded,
  // Where the box is, so a move is visible at all.
  parentTag: el.againEl.parent === null
    ? "" : (el.againEl.parent.className || el.againEl.parent.tag),
});

const disclosure = [];
const at = (name) => disclosure.push(Object.assign({ name }, readOpen(moveEl, moveEntry)));

at("built");
moveEl.againToggle.fire("click");
at("opened");

// THE MOVE A RE-SORT MAKES. run-table.js's reorderRuns relocates a run's whole
// element with append(), which for a node already in the table is a remove
// followed by an insert - so every element inside it, this detail included, is
// taken out and put back. Here the box itself is moved into a parent that is
// not the detail at all, which is strictly harsher.
const elsewhere = new ShimElement("main");
elsewhere.append(moveEl.againEl);
at("moved");

// A redraw on top of the move, which is what actually follows one on the page:
// syncDetail runs on every event and ends in renderAgain.
moveEl.renderAgain();
at("redrawn");

// A SECOND ACCORDION OVER THE SAME ELEMENTS, which is the shape a component
// rebuilt on reconnection would take. It must find the box exactly as it is:
// nothing in the constructor may reset or re-derive the open state.
const rebuilt = new Accordion({
  level: 2,
  container: moveEl.againEl,
  summary: moveEl.againTitle,
  toggle: moveEl.againToggle,
  region: moveEl.againBody,
  mark: moveEl.againMark,
});
at("reconstructed");

// And it still closes, from wherever it now is.
moveEl.againToggle.fire("click");
at("closed");

// THE RECORD IS THE ANSWER, not the DOM: put the flag back by hand, apply it,
// and the box follows. A component holding its own copy would ignore this.
moveEntry.againExpanded = true;
rebuilt.apply(moveEntry.againExpanded);
at("applied-from-the-record");

// ---------------------------------------------------------------------------
// 3. WHAT THE TOGGLE SAYS, in every state the block has.
function teaser(name, entry) {
  const el = build();
  el.bind(entry);
  el.renderAgain();
  return {
    name,
    teaser: el.againTeaser.textContent,
    line: el.againLine.textContent,
    cost: el.againCost.textContent,
    note: el.againNote.textContent,
    ledger: el.againLedger.children.map((c) => c.tag + ":" + c.textContent),
    sectionHidden: el.againEl.hidden,
    goHidden: el.againGo.hidden,
    retryHidden: el.againRetry.hidden,
  };
}

// AND ONE ELEMENT DRAWN TWICE, which is a different question from the cases
// above and the only one that catches a figure LEFT STANDING: each case builds
// its own element, so a teaser that never cleared what it wrote would still
// report the right text on a retry - it was simply never given a figure.
function lifecycle() {
  const el = build();
  const entry = settled("done", priced());
  el.bind(entry);
  el.renderAgain();
  const first = el.againTeaser.textContent;

  // The same row, re-armed and failed: no record on disk, nothing to top up.
  entry.state = "failed";
  entry.topup = null;
  el.renderAgain();

  return {
    name: "lifecycle",
    teaser: el.againTeaser.textContent,
    line: el.againLine.textContent,
    cost: el.againCost.textContent,
    note: el.againNote.textContent,
    ledger: el.againLedger.children.map((c) => c.tag + ":" + c.textContent),
    sectionHidden: el.againEl.hidden,
    goHidden: el.againGo.hidden,
    retryHidden: el.againRetry.hidden,
    was: first,
  };
}

const teasers = [
  teaser("raise", settled("done", priced())),
  // A raise that would not help: the roof stopped this, not the run's own
  // ceiling. offer_bytes is 0 and 0 MEANS the ordinary ceiling here.
  teaser("no-raise", settled("done", priced({
    raise_helps: false, offer_bytes: 0, limit: "roof",
  }))),
  // The trap that rule exists for, pointed the other way: a zero offer with
  // raise_helps still set. "top up 0 B" is a promise of nothing on the one
  // control that spends somebody's allowance.
  teaser("zero-offer", settled("done", priced({ offer_bytes: 0 }))),
  // A set nothing stopped, which has no "Stopped by" reading at all.
  teaser("nothing-stopped", settled("done", priced({ limit: "", ceiling_bytes: 0 }))),
  // Refused for a real defect in the record - the one refusal that is not
  // completeness, so it is drawn rather than collapsed.
  teaser("refused", settled("done", {
    refused: "the record names files that are not on disk", complete: false,
  })),
  // Nothing to top up because the run produced nothing, and NO RECORD AT ALL
  // exists to say why (topUpFor's own 404 - a magnet whose metadata never
  // arrived writes nothing to reason from). Genuinely absent.
  teaser("retry-failed", settled("failed", null)),
  // TOR-242: the SAME run state and the SAME "nothing to top up" outcome as
  // retry-failed above, but a record DOES exist and it DOES carry a stop
  // reason - price()'s roof-floor refusal ("what finishing would cost at
  // the very least is more than the client-wide roof allows") fires only
  // after absorbCost has already read a limit off a file's manifest, so a
  // refused set is not the same as an absent one. This is the pair
  // TestAStoppedReasonReadsDifferentlyFromNoRecordAtAll compares against
  // retry-failed: same state, same "produced nothing" framing, and the only
  // difference between them is whether a reason was ever recorded - which
  // is exactly what must still be visible on screen.
  teaser("refused-with-reason", settled("failed", {
    refused: "the client-wide traffic roof of 8 MB is below the 82 MB finishing this " +
        "would cost at the very least, so no run can complete it however often it is " +
        "started - raise -max-client-bytes, or ask for fewer frames",
    complete: false, captured: 0, remaining: 24, limit: "traffic", ceiling_bytes: 2147483648,
  })),
  // Both at once: a cancelled run whose record is also stale.
  teaser("refused-and-retry", settled("cancelled", {
    refused: "the record is stale", complete: false,
  })),
  // TOR-240: both at once the OTHER way - a cancelled run whose record is
  // NOT stale, so there is a genuine top up to price as well as a retry to
  // offer. This is the case canTopUp's own early return used to skip past
  // before ever reaching canRetry's sentence below.
  teaser("cancelled-can-top-up", settled("cancelled", priced())),
  // Still going: no offer at all, and the whole section off screen.
  teaser("running", settled("running", null)),
  lifecycle(),
];

process.stdout.write(JSON.stringify({ structure, disclosure, teasers }));
`

type rdOpenStep struct {
	Name       string `json:"name"`
	Aria       string `json:"aria"`
	BodyHidden bool   `json:"bodyHidden"`
	Record     bool   `json:"record"`
	ParentTag  string `json:"parentTag"`
}

type rdTeaserCase struct {
	Name          string   `json:"name"`
	Teaser        string   `json:"teaser"`
	Line          string   `json:"line"`
	Cost          string   `json:"cost"`
	Note          string   `json:"note"`
	Ledger        []string `json:"ledger"`
	SectionHidden bool     `json:"sectionHidden"`
	GoHidden      bool     `json:"goHidden"`
	RetryHidden   bool     `json:"retryHidden"`
	Was           string   `json:"was"`
}

type rdResult struct {
	Structure struct {
		Detail            []string `json:"detail"`
		HeaderActions     []string `json:"headerActions"`
		AgainBody         []string `json:"againBody"`
		BoxLevel          string   `json:"boxLevel"`
		BoxName           string   `json:"boxName"`
		Marked            bool     `json:"marked"`
		MarkIsChild       bool     `json:"markIsChild"`
		ToggleMarked      bool     `json:"toggleMarked"`
		AriaAtBuild       string   `json:"ariaAtBuild"`
		BodyHiddenAtBuild bool     `json:"bodyHiddenAtBuild"`
		RecordAtBuild     bool     `json:"recordAtBuild"`
	} `json:"structure"`
	Disclosure []rdOpenStep   `json:"disclosure"`
	Teasers    []rdTeaserCase `json:"teasers"`
}

// runRunDetailDriver copies the shipped modules into a temp directory beside a
// package.json declaring {"type":"module"} - node reads a bare .js as CommonJS
// otherwise, and the shipped files must not be renamed or edited to be
// testable - and returns what the driver saw.
//
// Any node failure is reported with the FULL stdout and stderr, never a tail
// of either: a truncated diagnostic hides exactly the harness failures this
// shape produces.
func runRunDetailDriver(t *testing.T) rdResult {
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
	write("run-detail.js", runDetailJS(t))
	write("driver.js", runDetailDriver)

	cmd := exec.Command(node, filepath.Join(dir, "driver.js"))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("node exited with an error running the shipped run detail: %v\n"+
			"--- stderr ---\n%s\n--- stdout ---\n%s", err, stderr.String(), stdout.String())
	}

	var out rdResult
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("node's stdout was not the JSON this harness expects: %v\n"+
			"--- stdout ---\n%s\n--- stderr ---\n%s", err, stdout.String(), stderr.String())
	}
	return out
}

// TestTheDetailsMarkupIsInTheOrderItIsRead is criterion 1, and it is a claim
// about the DOM rather than about the stylesheet ON PURPOSE.
//
// The accepted patch offers a CSS-only route to this reorder - `display: flex`
// on .run-detail plus `order` on its children - and it works for the eye and
// only for the eye: DOM order would still put the run's offer before the files
// it is about, so a keyboard would reach Top up first and the two orders would
// disagree. Reading the built element's children is what tells the two apart,
// which no rule check can.
func TestTheDetailsMarkupIsInTheOrderItIsRead(t *testing.T) {
	got := runRunDetailDriver(t).Structure

	want := []string{
		// The header, with the badge, the name and the pinned group.
		"run-detail-header",
		// The run's own error, right under it.
		"run-detail-error",
		// What a send left behind. Above the caption because it is about the
		// button that is now in the header, not about the files.
		"torrent-actions",
		// THE CAPTION, immediately before the list it captions.
		"torrent-summary",
		// The files. A tag rather than a class - the element carries no class
		// of its own - and its POSITION here is the whole reorder.
		"file-list",
		// And the offer about the whole run, last.
		"run-again",
	}
	if strings.Join(got.Detail, " ") != strings.Join(want, " ") {
		t.Errorf("the run detail's blocks are\n  %v\nwant\n  %v\nDOM order IS the reading "+
			"order here: the caption has to come immediately before the list, and the "+
			"offer about the whole run after it. An `order` in detail.css would move "+
			"what the eye sees and leave this unchanged", got.Detail, want)
	}

	// THE PINNED GROUP, in the one order it may be in. Cancel last is TOR-169's
	// decision and is unchanged: it is flush against the header's own right
	// edge and the group is sticky there, so anything after it would move the
	// one control whose position that ticket fixed. Save and Send adjacent is
	// TOR-232's: they are the two things you can do WITH the .torrent.
	wantGroup := []string{"torrent-save", "torrent-send", "run-detail-cancel"}
	if strings.Join(got.HeaderActions, " ") != strings.Join(wantGroup, " ") {
		t.Errorf("the pinned group is %v, want %v", got.HeaderActions, wantGroup)
	}

	// THE BODY, and the one line of it that is a rule rather than a layout:
	// the ceiling sentence sits ABOVE the arithmetic. The figure is a ceiling
	// sized to finish in one press, not an estimate of what it will cost, and
	// a ledger showing the number first and the caveat last reads as a price.
	wantBody := []string{
		"run-again-line", "run-again-cost", "run-ledger", "run-again-note", "run-again-foot",
	}
	if strings.Join(got.AgainBody, " ") != strings.Join(wantBody, " ") {
		t.Errorf("the ledger body is\n  %v\nwant\n  %v\n.run-again-cost has to precede "+
			".run-ledger in the MARKUP - the patch does it with `order: -1`, which puts "+
			"the caveat first for the eye and second for a keyboard",
			got.AgainBody, wantBody)
	}
}

// TestTheRunsLedgerIsTheSharedDisclosure is criterion 2. TOR-222 rebuilt the
// accordion as a wrapper over a box the caller provides, and claimed it was
// usable anywhere; this is its first use outside the three it was built from,
// so this is where that claim is tested rather than repeated.
//
// The half that matters is where the STATE lives. A disclosure that remembered
// its own would pass every appearance check ever written and diverge on the
// first re-sort - and run-table.js re-sorts on every redraw, moving a run's
// whole element, dozens of times a second on a live run.
func TestTheRunsLedgerIsTheSharedDisclosure(t *testing.T) {
	got := runRunDetailDriver(t)

	// The component's own writes, on the box and on the mark, at construction.
	if got.Structure.BoxLevel != "2" {
		t.Errorf("the run's ledger is a level-%q disclosure, want level 2 - that is the "+
			"depth it sits at, one in from the run, and the depth is what decides how "+
			"loudly the open state is dressed (here: not at all, which is right for a "+
			"box already inside the detail's own ground and rail)", got.Structure.BoxLevel)
	}
	if got.Structure.BoxName != "file" {
		t.Errorf("the box says data-accordion=%q, want \"file\" - level 2's name in "+
			"accordion.js's table, after the first thing that sat at this depth. It is "+
			"the LEVEL that is being claimed here, not the name; if the name is ever "+
			"widened, widen it there and here together", got.Structure.BoxName)
	}
	if !got.Structure.Marked {
		t.Error("the chevron's span does not carry .disclosure-mark. Since TOR-212 that " +
			"class is the only rule that draws a triangle, and the Accordion is what puts " +
			"it on - a mark it never saw is a disclosure with nothing saying which way it " +
			"will go")
	}
	if !got.Structure.MarkIsChild || got.Structure.ToggleMarked {
		t.Errorf("the mark is a child of the toggle: %v, and the toggle itself is marked: "+
			"%v - want true/false. base.css reaches the mark as `[aria-expanded=\"true\"] "+
			"> .disclosure-mark`, and .disclosure-mark's own .7em box would fight this "+
			"toggle's full-width flex row if it landed on the button",
			got.Structure.MarkIsChild, got.Structure.ToggleMarked)
	}
	// The template and the record agree on closed, which is what stops the
	// first draw flipping a box nobody touched.
	if got.Structure.AriaAtBuild != "false" || !got.Structure.BodyHiddenAtBuild ||
		got.Structure.RecordAtBuild {
		t.Errorf("a freshly built ledger is aria-expanded=%q hidden=%v with "+
			"entry.againExpanded=%v; want \"false\"/true/false - the markup's own initial "+
			"state and the record's default have to agree, or the first redraw moves a "+
			"box nobody touched", got.Structure.AriaAtBuild,
			got.Structure.BodyHiddenAtBuild, got.Structure.RecordAtBuild)
	}

	steps := map[string]rdOpenStep{}
	for _, s := range got.Disclosure {
		steps[s.Name] = s
	}
	for _, want := range []struct {
		step   string
		aria   string
		hidden bool
		record bool
		parent string
	}{
		{"built", "false", true, false, "run-detail"},
		{"opened", "true", false, true, "run-detail"},
		// THE MOVE, and it is a real one: the box's parent changes. Nothing
		// about the disclosure may notice.
		{"moved", "true", false, true, "main"},
		// A redraw on top of the move - syncDetail ends in renderAgain, and it
		// runs on every event.
		{"redrawn", "true", false, true, "main"},
		// A fresh Accordion over the same elements, which is what a component
		// rebuilt on reconnection would be.
		{"reconstructed", "true", false, true, "main"},
		{"closed", "false", true, false, "main"},
		// And the record is the answer: set the flag, apply it, the box
		// follows. A component holding its own copy would ignore this.
		{"applied-from-the-record", "true", false, true, "main"},
	} {
		s, ok := steps[want.step]
		if !ok {
			t.Fatalf("the driver reported no %q step; it recorded %v", want.step, got.Disclosure)
		}
		if s.Aria != want.aria || s.BodyHidden != want.hidden || s.Record != want.record {
			t.Errorf("after %s the ledger is aria-expanded=%q hidden=%v "+
				"entry.againExpanded=%v; want %q/%v/%v", want.step, s.Aria, s.BodyHidden,
				s.Record, want.aria, want.hidden, want.record)
		}
		if s.ParentTag != want.parent {
			t.Errorf("after %s the box's parent is %q, want %q - the move has to be a real "+
				"change of parent or every reading after it proves nothing",
				want.step, s.ParentTag, want.parent)
		}
	}
}

// TestTheTeaserSaysWhatIsBehindTheToggle is criterion 4, and the reason it is
// executed rather than read: the interesting cases are the ones where there is
// NO figure. A toggle that hides an empty body while promising one is a worse
// interface than the block it replaced, and it is exactly what a check for
// "does the figure appear" would call a pass.
func TestTheTeaserSaysWhatIsBehindTheToggle(t *testing.T) {
	got := runRunDetailDriver(t)
	cases := map[string]rdTeaserCase{}
	for _, c := range got.Teasers {
		cases[c.Name] = c
	}
	pick := func(name string) rdTeaserCase {
		t.Helper()
		c, ok := cases[name]
		if !ok {
			t.Fatalf("the driver drew no %q case; this test names its cases, so one that "+
				"stopped being drawn must fail rather than pass by absence", name)
		}
		return c
	}

	for _, want := range []struct{ name, teaser, why string }{
		{"raise", "top up 384.0 MB",
			"a raise helps and there is an offer, so the toggle carries the figure"},
		{"no-raise", "top up at the ordinary ceiling",
			"the roof stopped this run, so no per-run raise would help - and offer_bytes " +
				"is 0, which on this endpoint MEANS the ordinary ceiling rather than nothing"},
		{"zero-offer", "top up at the ordinary ceiling",
			"absent is not zero, pointed the other way: a zero offer must not render as " +
				"\"top up 0 B\", which is a promise of nothing on the one control that " +
				"spends somebody's allowance"},
		{"refused", "nothing to top up",
			"the record has a real defect, so there is no top up and no retry either"},
		{"retry-failed", "retry · nothing to top up",
			"the run produced nothing, so retry is the only verb and the toggle says so"},
		{"refused-with-reason", "retry · nothing to top up",
			"TOR-242: same state and same teaser as retry-failed - the difference this " +
				"case exists to show is not in the teaser, it is in the ledger behind it"},
		{"refused-and-retry", "retry · nothing to top up",
			"a cancelled run with a stale record has both, and the teaser names the one " +
				"there IS rather than only what there is not"},
		{"cancelled-can-top-up", "retry · top up 384.0 MB",
			"TOR-240: a cancelled run that can ALSO be topped up names both offers, " +
				"not only the top-up canTopUp's own branch reaches first"},
		{"running", "",
			"nothing is on offer and the whole section is off screen, so a teaser left " +
				"standing would be a figure about a state this row has left"},
		{"lifecycle", "retry · nothing to top up",
			"the SAME element, drawn once with a figure and then as a retry - a teaser " +
				"that never cleared what it wrote would still be showing 384.0 MB"},
	} {
		c := pick(want.name)
		if c.Teaser != want.teaser {
			t.Errorf("%s: the toggle says %q, want %q - %s", want.name, c.Teaser,
				want.teaser, want.why)
		}
	}

	// The lifecycle case is only worth having if the first draw really did put
	// a figure there to be cleared.
	if life := pick("lifecycle"); life.Was != "top up 384.0 MB" {
		t.Errorf("the lifecycle case's FIRST draw said %q, want \"top up 384.0 MB\" - "+
			"without a figure to begin with, the second draw proves nothing about "+
			"clearing one", life.Was)
	}

	// AND THE BODY BEHIND EACH TOGGLE IS WHAT THE TEASER PROMISED. A teaser
	// saying "top up ..." over an empty body, or "nothing to top up" over a
	// live Top up button, is the defect this criterion exists to catch.
	raise := pick("raise")
	if raise.GoHidden || raise.SectionHidden {
		t.Errorf("the raise case promises a top up with Top up hidden=%v and the whole "+
			"section hidden=%v", raise.GoHidden, raise.SectionHidden)
	}
	if len(raise.Ledger) != 8 {
		t.Errorf("the raise case's ledger is %v, want four dt/dd pairs - frames taken, "+
			"the ceiling asked (which is where TOR-50's per-file multiplication is "+
			"stated), what is still missing, and what stopped it", raise.Ledger)
	}
	for _, want := range []string{
		"dt:Frames taken", "dd:19",
		"dt:Ceiling asked", "dd:8 × 3 file(s) = 24",
		"dt:Still missing", "dd:5 point(s) across 2 file(s)",
		"dt:Stopped by", "dd:stopped at this run's own traffic ceiling · 2.0 GB",
	} {
		found := false
		for _, row := range raise.Ledger {
			if row == want {
				found = true
			}
		}
		if !found {
			t.Errorf("the ledger has no %q; it drew %v", want, raise.Ledger)
		}
	}
	// THE PROSE LINE STATES THE LEDGER'S OWN ARITHMETIC AS A SENTENCE
	// (TOR-258), exactly as rundetail-b2.css's own settled-state mock draws
	// it - the `files`/`priced()` fixture above is that mock's own set (three
	// files, eight frames each, nineteen taken, five still missing across
	// two), so the expected sentence here is copied from the template, not
	// derived from the production formula a second time.
	wantRaiseLine := "19 of 24 frames taken — the ceiling asked for was 8 × 3 file(s), " +
		"and 5 point(s) are still missing across 2 file(s)."
	if raise.Line != wantRaiseLine {
		t.Errorf("the raise case draws .run-again-line as %q, want %q - rundetail-b2's own "+
			"caption draws this sentence above the ledger for a pure top-up", raise.Line,
			wantRaiseLine)
	}

	// TOR-240: THE BOTH-OFFERS CASE, which is the one an early return in
	// canTopUp used to skip past entirely. Retry and Top up are both on
	// screen, the ledger prices the top-up exactly as "raise" does (the fix
	// must not touch that arithmetic), and the body - left empty for a
	// top-up alone - now carries the sentence explaining what Retry does.
	both := pick("cancelled-can-top-up")
	if both.GoHidden || both.RetryHidden || both.SectionHidden {
		t.Errorf("the both-offers case has Top up hidden=%v Retry hidden=%v section "+
			"hidden=%v, want all false - a cancelled run that can also be topped up "+
			"offers both", both.GoHidden, both.RetryHidden, both.SectionHidden)
	}
	wantRetryLine := "Retry asks for the same thing again: the same source, the same " +
		"files, the same ceiling."
	if both.Line != wantRetryLine {
		t.Errorf("the both-offers case draws .run-again-line as %q, want %q - Retry is "+
			"on screen here and the body has to say what pressing it does", both.Line,
			wantRetryLine)
	}
	if len(both.Ledger) != len(raise.Ledger) || both.Cost != raise.Cost {
		t.Errorf("the both-offers case's ledger/cost is %v/%q, want the same arithmetic "+
			"as the top-up-only case (%v/%q) - a retry offered beside it must not change "+
			"what the top-up itself prices", both.Ledger, both.Cost, raise.Ledger, raise.Cost)
	}

	// AND THE RETRY-ONLY CASE'S OWN BODY IS UNCHANGED (criterion 3): this
	// branch was not touched, so its sentence still leads with the fact a
	// failed run has none of the other case's arithmetic to fall back on.
	retryOnly := pick("retry-failed")
	wantRetryOnlyLine := "This run produced nothing, so there is nothing to top up — " +
		"retry asks for the same thing again: the same source, the same files, the " +
		"same ceiling."
	if retryOnly.Line != wantRetryOnlyLine {
		t.Errorf("the retry-only case draws .run-again-line as %q, want %q unchanged",
			retryOnly.Line, wantRetryOnlyLine)
	}

	// ABSENT IS NOT ZERO, at the row where it bites: a set nothing stopped has
	// no "Stopped by" reading, and the row is not drawn rather than drawn
	// against a blank.
	none := pick("nothing-stopped")
	if len(none.Ledger) != 6 {
		t.Errorf("a set nothing stopped drew %v, want three dt/dd pairs - the fourth row "+
			"has no reading at all, and a label beside a blank reads as a reading that "+
			"came back empty, which is a different fact", none.Ledger)
	}
	for _, row := range none.Ledger {
		if strings.HasPrefix(row, "dt:Stopped by") {
			t.Errorf("a set nothing stopped still draws a %q row", row)
		}
	}

	// And every path with nothing to top up empties the ledger and the ceiling
	// line rather than leaving the last answer's figures under a toggle that
	// now says there is nothing there.
	for _, name := range []string{"refused", "retry-failed", "refused-and-retry", "lifecycle"} {
		c := pick(name)
		if len(c.Ledger) != 0 || c.Cost != "" {
			t.Errorf("%s: the ledger is %v and the ceiling line %q, want both empty - "+
				"there is no arithmetic on this path, and a figure left standing under "+
				"\"nothing to top up\" is the contradiction the teaser exists to prevent",
				name, c.Ledger, c.Cost)
		}
		if !c.GoHidden {
			t.Errorf("%s: Top up is on screen behind a toggle that says there is nothing "+
				"to top up", name)
		}
	}
	// TOR-242: refused-with-reason has no ARITHMETIC either - same rule, same
	// reason - but it is not in the loop above because its ledger is not
	// empty: it carries the one row that is not arithmetic, "Stopped by".
	// See TestAStoppedReasonReadsDifferentlyFromNoRecordAtAll for that row.
	if c := pick("refused-with-reason"); c.Cost != "" || !c.GoHidden {
		t.Errorf("refused-with-reason: the ceiling line is %q and Top up hidden=%v, want "+
			"\"\"/true - a refusal prices nothing, whatever its ledger says", c.Cost, c.GoHidden)
	}
	for _, name := range []string{"retry-failed", "refused-with-reason", "refused-and-retry"} {
		if c := pick(name); c.RetryHidden {
			t.Errorf("%s: the toggle offers a retry and Retry is hidden behind it", name)
		}
	}
}

// TestAStoppedReasonReadsDifferentlyFromNoRecordAtAll is criteria 2 and 3
// (TOR-242): the ledger's "Stopped by" row has to tell a run that left no
// record at all apart from one that left a refused record which still names
// a limit - "absent is not zero" applied to a reason rather than a figure.
//
// retry-failed and refused-with-reason are the closest pair this file has for
// that: same run state ("failed"), same "nothing to top up" teaser, same
// Retry-only offer. The ONLY difference between their two fixtures is
// whether entry.topup exists and carries a limit - retry-failed's is null
// (topUpFor's own 404, no run.json to read at all), refused-with-reason's is
// a real TopUp that price() refused for the roof-floor reason AFTER
// absorbCost had already read a limit off a file's manifest (runs.go).
//
// THE ASSERTION IS A COMPARISON, not two independent checks against
// hard-coded expectations: it fails if both cases draw the row, and it fails
// if neither does, whatever text either happens to carry. Two assertions
// each checking one case against its own expected string would still pass if
// a future edit collapsed the two into the same appearance and somebody
// "fixed" both expectations to match - this catches that the way the other
// two would not.
func TestAStoppedReasonReadsDifferentlyFromNoRecordAtAll(t *testing.T) {
	got := runRunDetailDriver(t)
	cases := map[string]rdTeaserCase{}
	for _, c := range got.Teasers {
		cases[c.Name] = c
	}

	stoppedByRow := func(name string) (row string, present bool) {
		c, ok := cases[name]
		if !ok {
			t.Fatalf("the driver drew no %q case; this test names its cases, so one that "+
				"stopped being drawn must fail rather than pass by absence", name)
		}
		for i, r := range c.Ledger {
			if strings.HasPrefix(r, "dt:Stopped by") {
				if i+1 >= len(c.Ledger) {
					t.Fatalf("%s: a dt:Stopped by row with no dd beside it: %v", name, c.Ledger)
				}
				return c.Ledger[i+1], true
			}
		}
		return "", false
	}

	absentRow, absentHas := stoppedByRow("retry-failed")
	presentRow, presentHas := stoppedByRow("refused-with-reason")

	// THE COMPARISON. The two fixtures differ in exactly one respect - a
	// recorded limit against none - and that is the one respect their ledgers
	// must differ in too, or the distinction this ticket exists to draw has
	// been collapsed.
	if absentHas == presentHas {
		t.Fatalf("retry-failed (no record at all) and refused-with-reason (a refused "+
			"record that still carries a stop reason) draw the SAME \"Stopped by\" "+
			"presence (drawn=%v for both) - collapsing an absent reason and a present one "+
			"into one appearance is exactly what absent-is-not-zero forbids.\n"+
			"retry-failed's ledger:            %v\n"+
			"refused-with-reason's ledger:     %v", absentHas, cases["retry-failed"].Ledger,
			cases["refused-with-reason"].Ledger)
	}
	if absentHas {
		t.Errorf("retry-failed drew a %q row - there is no record at all for this run, so "+
			"there is nothing it could have stopped AT", absentRow)
	}
	if !presentHas {
		t.Error("refused-with-reason drew no \"Stopped by\" row - the record exists and " +
			"names a limit (absorbCost sets it before price() ever refuses, runs.go), so " +
			"the reason was present here and simply never reached")
	}
	const wantRow = "dd:stopped at this run's own traffic ceiling · 2.0 GB"
	if presentRow != wantRow {
		t.Errorf("refused-with-reason's Stopped by row is %q, want %q", presentRow, wantRow)
	}
}

// ---------------------------------------------------------------------------
// THE STATIC HALF: what execution cannot see.

// TestTheDetailHasNoCornerBracketsLeft is the other side of the removal
// TestTheLoadBearingSelectorsSurvive stopped guarding.
//
// That list carried .run-detail::before because a bracket rule swallowed by a
// comment is silent; the brackets are now deliberately gone, so the name came
// off it. Removing a guard without putting one in its place is how a decision
// turns into a drift, so this is the same claim inverted: the rules must not
// come back, and the ::before technique itself must still be on the page, in
// the two places that still use it.
func TestTheDetailHasNoCornerBracketsLeft(t *testing.T) {
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(stylesheet(t), "")

	for _, sel := range []string{".run-detail::before", ".run-detail::after"} {
		if hasSelector(live, sel) {
			t.Errorf("the served stylesheet has a %q rule again. HUD direction B2 takes the "+
				"detail's two corner brackets off: the top-left one sits a few pixels from "+
				"the detail cell's accent rail, and at any weight that gets it off the "+
				"accent the two read as one bent neon shape rather than as a corner and an "+
				"edge. The detail is already told apart by its own ground and that rail", sel)
		}
	}

	// AND THE TECHNIQUE IS NOT GONE FROM THE PAGE, which is what makes the
	// check above a decision about this component rather than a sweep. The
	// dropzone still draws its border out of two pseudo-element corners, and
	// intake.css's own comment still points at .run-detail::before for the
	// reasoning - so a future reader finds the argument where it was left,
	// which is why that comment was not rewritten when the rule went.
	for _, sel := range []string{".dropzone::before", ".dropzone::after"} {
		if !hasSelector(live, sel) {
			t.Errorf("no %q rule ships. The corner-stroke technique is not what TOR-232 "+
				"dropped - one component stopped using it, and if the last user has now "+
				"gone too, intake.css's pointer at .run-detail::before needs rewriting "+
				"rather than this check relaxing", sel)
		}
	}
}

// TestRunDetailB2TokensAppearOnceAndPatchScaffoldingIsGone is criterion 6, and
// the same shape as TestRunTableA1TokensAppearOnceAndPatchScaffoldingIsGone
// (runtablea1_test.go) applied to the last patch of the batch.
//
// This one declares NO new token: all three its :root block carries -
// --highlight, --plate-ink and --rule-lit - landed with earlier patches in the
// same handoff, and each patch declares the ones it needs so it can be judged
// standalone. So what is checked is that folding it in did not add a second
// copy of any of them, plus the two things every patch in this batch has to
// have stripped as it lands.
func TestRunDetailB2TokensAppearOnceAndPatchScaffoldingIsGone(t *testing.T) {
	css := stylesheet(t)

	for _, tok := range []string{"--highlight", "--plate-ink", "--rule-lit", "--warn", "--mono"} {
		re := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(tok) + `:`)
		if n := len(re.FindAllString(css, -1)); n != 1 {
			t.Errorf("%s is declared %d times in the served stylesheet, want exactly 1 - the "+
				"patch's own :root block re-declares the tokens it uses so it can be judged "+
				"standalone, and folding that in as well is how a second copy arrives", tok, n)
		}
	}

	detail, err := embedded.ReadFile("assets/detail.css")
	if err != nil {
		t.Fatalf("reading the embedded detail.css: %v", err)
	}
	sheet := string(detail)

	// THE DOUBLED SELECTOR. `.run-detail.run-detail` exists only so the
	// patch's own file wins in the design system's preview host, which injects
	// its stylesheets AFTER any sheet a page links; inside detail.css a single
	// class is correct, and the doubled form would silently outrank rules that
	// are meant to override it.
	if strings.Contains(sheet, ".run-detail.run-detail") {
		t.Error("detail.css still contains a doubled .run-detail.run-detail selector - that " +
			"exists only so docs/templates/rundetail-b2/rundetail-b2.css wins in the " +
			"preview host's own <head>, and inside detail.css a single class is correct")
	}
	// AND THE WEBFONT @import, which must not be replaced by anything either:
	// both families ship as local woff2 subsets in the binary (TOR-225), and
	// the reason for having no network font is stated in tokens.css - headless
	// on a seedbox behind somebody's proxy, where fonts.googleapis.com is the
	// one part of the UI that fails.
	if strings.Contains(sheet, "@import") {
		t.Error("detail.css contains an @import - the patch carries a webfont one for its " +
			"own preview, and torpeek ships both families as local subsets")
	}
	// THE RESERVED FONT NAME. Share Tech Mono is released with Reserved Font
	// Name 'Share' and torpeek ships a subset, which is a Modified Version, so
	// OFL clause 3 forbids the name. The served face is Torpeek Tech Mono and
	// var(--mono) is how it is reached.
	if strings.Contains(sheet, "Share Tech Mono") {
		t.Error("detail.css names 'Share Tech Mono' - the patch writes the family out, and " +
			"the served stylesheet may not: reach it through var(--mono). See " +
			"docs/licensing.md")
	}

	// AND THE PATCH'S CSS-ONLY REORDER, which is the one piece of it that was
	// deliberately NOT folded in. `order` on .run-detail's children moves what
	// the eye sees and leaves DOM order alone, so carrying it alongside the
	// real reorder would be a second, silent answer to the same question - and
	// the two could disagree without anything failing.
	live := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(sheet, "")
	if regexp.MustCompile(`(?m)^\s*order:`).MatchString(live) {
		t.Error("detail.css declares an `order` - the patch reorders .run-detail's blocks " +
			"that way and TOR-232 did it in the markup instead, so a keyboard gets the " +
			"same sequence the eye does. Carrying both is two answers to one question")
	}
}

// TestTheExportCarriesTheRunsLedger is the walk TOR-227 learned to write the
// hard way, pointed at this ticket's markup.
//
// That ticket named three call sites for a rename, was wrong twice, and a
// fourth file - the React bridge - silently kept the old name. So this takes
// no list from anywhere: it walks the export tree for every file that draws a
// .run-again, and requires each of them to carry the disclosure this ticket
// wrapped it in. A new card, or a bridge that starts writing this markup
// itself, is caught by the walk rather than by somebody remembering.
//
// Today the walk finds exactly one, and it is .html: the bridge renders a bare
// <run-detail> and lets the element write its own markup. The floor below is
// what stops a broken walk from passing as "nothing to check".
//
// The walk itself is walkExportMarkup (exportwalk_test.go) - TOR-236 pulled
// it out after finding this file, coststrip_test.go and
// exportruntablegrid_test.go had each grown a near-identical copy of it
// independently.
func TestTheExportCarriesTheRunsLedger(t *testing.T) {
	type carrier struct{ path, attr, page string }
	var carriers []carrier
	walkExportMarkup(t, func(path, attr, page string) {
		if strings.Contains(page, "run-again") {
			carriers = append(carriers, carrier{path, attr, page})
		}
	})
	if len(carriers) < 1 {
		t.Fatalf("no export file draws a .run-again: %v. RunDetail's card is the one that "+
			"shows a settled run's offer, so a shorter answer means the walk broke rather "+
			"than that the markup moved", carriers)
	}

	for _, c := range carriers {
		path, attr, page := c.path, c.attr, c.page

		sections := strings.Count(page, attr+`="run-again"`)
		if sections == 0 {
			t.Errorf("%s names a run-again but not as %s=\"run-again\" - this check cannot "+
				"pair its sections with their parts", path, attr)
			continue
		}
		// Every part the disclosure needs, once per section. A card drawing the
		// old flat block would have the section and none of these.
		for _, part := range []string{
			"run-again-title", "run-again-toggle", "run-again-mark", "run-again-teaser",
			"run-again-body", "run-ledger",
		} {
			if n := strings.Count(page, attr+`="`+part); n != sections {
				t.Errorf("%s draws %d %s=\"run-again\" section(s) and %d %s=\"%s\" - since "+
					"TOR-232 the offer is a disclosure with a ledger in it, and a card "+
					"drawing the section without them shows a design torpeek does not serve",
					path, sections, attr, n, attr, part)
			}
		}

		// AND THE CARD RUNS NO SCRIPT, so what the Accordion writes at mount
		// has to be in the markup or the card shows a disclosure that says
		// nothing about its own state. (The chevron's own class is checked by
		// TestTheExportDrawsAChevronOnEveryDisclosureItNames, which walks for
		// every disclosure part on the page rather than for this one.)
		for _, written := range []string{
			`aria-expanded=`, `data-accordion=`, `data-accordion-level=`,
		} {
			if !strings.Contains(page, written) {
				t.Errorf("%s carries a run-again disclosure with no %s. The component writes "+
					"that at construction and this card runs no script, so without it the "+
					"card shows a toggle that never says whether it is open", path, written)
			}
		}

		// AND SEND MOVED INTO THE PINNED GROUP. A card still drawing it under
		// the summary is a card showing the arrangement this ticket replaced.
		save := strings.Index(page, attr+`="torrent-save"`)
		send := strings.Index(page, `"torrent-send"`)
		cancel := strings.Index(page, attr+`="run-detail-cancel"`)
		if save < 0 || send < 0 || cancel < 0 {
			continue
		}
		if !(save < send && send < cancel) {
			t.Errorf("%s draws the pinned group in the order save=%d send=%d cancel=%d - "+
				"Send joined Save and Cancel in TOR-232, between them, and Cancel stays "+
				"last where TOR-169 pinned it", path, save, send, cancel)
		}
	}
}
