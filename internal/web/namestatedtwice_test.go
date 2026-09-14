package web

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TOR-239: TOR-232 turned .torrent-summary into the file list's caption
// (rundetailb2_test.go's own header explains that move), drawn wherever
// entry.summaryLine is non-empty. For a parked row that sentence earns its
// place - it appends the video count and "none captured yet", which
// span.run-detail-title does not say - but for a settled run summaryLine
// IS the bare confirmed name (events.js's applyMetadataReady; TOR-178 took
// the only other thing it used to say, the selection count, back out of it
// a run ago). So the caption ended up repeating the heading verbatim, 40px
// below it, on every settled run.
//
// THIS IS A RESTYLE BUG, NOT A CONTENT BUG - the CAUSE is TOR-232 deciding
// this line should always be drawn, not events.js writing the wrong text -
// which is exactly what makes a text guard on today's exact strings the
// wrong shape of guard (this file's own header, and stylesheet_test.go's,
// both make the same point about a different restyle). So this drives the
// REAL event layer (state.js + events.js, unmodified, imported from the
// embedded FS - eventstate_test.go's own pattern) into both a settled run
// and a parked row exactly as the socket would, mounts the REAL run-detail.js
// element over the DOM shim rundetailb2_test.go already built and proved
// out, and reads back what the two elements actually rendered - not what the
// source merely says they should.
const nameStatedTwiceDriver = `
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
    return {
      add: (...cs) => { for (const c of cs) s.add(c); },
      contains: (c) => s.has(c),
      // syncDetail's own toggle(class, provisional) - a boolean force, not
      // the no-argument flip form, so DOM's own contract (present iff force
      // is truthy) is all this needs.
      toggle: (c, force) => { if (force) s.add(c); else s.delete(c); },
    };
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
  contains(other) {
    for (let n = other; n; n = n.parent) if (n === this) return true;
    return false;
  }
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
const S = await import("./state.js");
const E = await import("./events.js");

setServices({
  url: (p) => ({ searchParams: { set() {} }, toString: () => p }),
  post: async () => ({}),
  log() {},
  showError() {},
  redraw() {},
  cancelRun() {},
});

const view = {};
for (const hook of E.VIEW_HOOKS) view[hook] = () => {};
E.setView(view);

// read() mounts the SHIPPED <run-detail> - the same build()/bind()/syncDetail()
// a real page runs on every event - over a real entry the real event layer
// just wrote, and reports back the two things a person reads: the heading
// and the caption underneath it.
function read(entry) {
  const el = new RunDetail();
  el.build();
  el.bind(entry);
  el.syncDetail();
  return {
    title: el.detailTitle.textContent,
    captionHidden: el.torrentSummary.hidden,
    captionText: el.torrentSummary.textContent,
  };
}

// A SETTLED RUN: the real applyMetadataReady, driven exactly as a socket
// replay would - queued, then confirmed, with a selection already made.
E.apply({
  type: "run_state", run: "settled", state: "queued", infohash: "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1",
  arrival: 1, queue_position: 0, priority: 0, tickable: true,
});
E.apply({
  type: "metadata_ready", run: "settled", name: "Big Buck Bunny (2008)",
  infohash: "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1",
  videos: [{ index: 0, path: "Big Buck Bunny (2008)/movie.mkv" }],
  files: [
    { index: 0, path: "Big Buck Bunny (2008)/movie.mkv" },
    { index: 1, path: "Big Buck Bunny (2008)/movie.nfo" },
  ],
  selected: [0],
});
const settled = read(S.state.runs.get("settled"));

// A PARKED ROW: the real applyNeedsAction, unchanged by this ticket - its
// summaryLine still appends the video count and "none captured yet", which
// the heading does not say, so its caption still draws.
E.apply({
  type: "run_state", run: "parked", state: "needs-action", infohash: "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2",
  arrival: 2, queue_position: 0, priority: 0, tickable: true,
});
E.apply({
  type: "needs_action", run: "parked", name: "Some Release Pack",
  infohash: "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2",
  videos: [
    { index: 0, path: "Some Release Pack/disc1.mkv" },
    { index: 1, path: "Some Release Pack/disc2.mkv" },
  ],
  files: [
    { index: 0, path: "Some Release Pack/disc1.mkv" },
    { index: 1, path: "Some Release Pack/disc2.mkv" },
    { index: 2, path: "Some Release Pack/readme.nfo" },
  ],
});
const parked = read(S.state.runs.get("parked"));

process.stdout.write(JSON.stringify({ settled, parked }));
`

type nameStatedTwiceCase struct {
	Title         string `json:"title"`
	CaptionHidden bool   `json:"captionHidden"`
	CaptionText   string `json:"captionText"`
}

type nameStatedTwiceResult struct {
	Settled nameStatedTwiceCase `json:"settled"`
	Parked  nameStatedTwiceCase `json:"parked"`
}

// runNameStatedTwiceDriver copies the shipped modules (unmodified, out of the
// embedded FS) into a temp directory beside a package.json declaring
// {"type":"module"} and runs the driver above. Any node failure is reported
// with the FULL stdout and stderr, never a tail of either - this package's
// own standard, since a truncated diagnostic here would hide exactly the kind
// of harness failure (a missing built part, a thrown "no such part") this
// test exists to surface loudly.
func runNameStatedTwiceDriver(t *testing.T) nameStatedTwiceResult {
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
	write("events.js", eventsJS(t))
	write("accordion.js", accordionJS(t))
	write("file-list.js", fileListJS(t))
	write("file-detail.js", fileDetailJS(t))
	write("run-detail.js", runDetailJS(t))
	write("driver.js", nameStatedTwiceDriver)

	cmd := exec.Command(node, filepath.Join(dir, "driver.js"))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("node exited with an error running the shipped run detail against the real event "+
			"layer: %v\n--- stderr ---\n%s\n--- stdout ---\n%s", err, stderr.String(), stdout.String())
	}

	var out nameStatedTwiceResult
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("node's stdout was not the JSON this harness expects: %v\n"+
			"--- stdout ---\n%s\n--- stderr ---\n%s", err, stdout.String(), stderr.String())
	}
	return out
}

// TestASettledRunsCaptionDoesNotRepeatItsOwnHeading is the bug exactly:
// span.run-detail-title and .torrent-summary must never say the same thing on
// a settled run. Checked by comparing the two DRAWN strings against each
// other, not against a literal "Big Buck Bunny (2008)" copied into this
// test - the defect is that TWO PLACES say the same thing, and a test that
// pins one exact string would pass again the moment some other duplicate
// text took its place (a size, an infohash fragment, anything restyled in
// the same way TOR-232 restyled this).
//
// THE GUARD AGAINST THE DEGENERATE FIX, in the same spirit as
// TestWireBailsQuietlyRatherThanThrowingOnAMissingPart's own note in
// settle_test.go: "hide it whenever the state is settled/done/etc." would
// read right in English and still be one rename of a state string away from
// silently regressing, because it does not track WHY the caption is empty.
// This test does not care what decided it - only that whatever the caption
// draws, when it draws at all, is never a verbatim echo of the heading.
func TestASettledRunsCaptionDoesNotRepeatItsOwnHeading(t *testing.T) {
	got := runNameStatedTwiceDriver(t)

	s := got.Settled
	if s.Title == "" {
		t.Fatal("the settled run's heading is empty - the driver did not confirm a name at all, " +
			"which would make the rest of this test meaningless")
	}
	if !s.CaptionHidden {
		t.Errorf("a settled run's .torrent-summary is not hidden (text %q) - its heading already "+
			"reads %q, so a caption that draws at all here has nothing left to say that is not a "+
			"repeat of it", s.CaptionText, s.Title)
	}
	if s.CaptionText == s.Title {
		t.Errorf("a settled run's caption (%q) is exactly its own heading - the torrent's name is "+
			"stated twice, 40px apart, which is TOR-239 exactly", s.CaptionText)
	}
}

// TestAParkedRowsCaptionIsUnchanged is criterion 3: the fix above must not
// have taken the parked row's caption down with it. A parked row's
// summaryLine still says something the heading does not - how many video
// files, and that nothing is captured yet - so its caption still draws, and
// still carries that sentence rather than the bare name.
func TestAParkedRowsCaptionIsUnchanged(t *testing.T) {
	got := runNameStatedTwiceDriver(t)

	p := got.Parked
	if p.CaptionHidden {
		t.Fatalf("a parked row's .torrent-summary is hidden - it has something to say the heading "+
			"does not (%q used to draw under %q), and TOR-239's fix must not have suppressed that "+
			"along with the settled-run duplicate", p.CaptionText, p.Title)
	}
	if p.CaptionText == p.Title {
		t.Errorf("a parked row's caption (%q) is exactly its own heading (%q) - it should still carry "+
			"the video count and \"none captured yet\", which the heading never says", p.CaptionText, p.Title)
	}
	if p.CaptionText == "" {
		t.Error("a parked row's caption is empty text even though it is not hidden - it should still " +
			"read the video count and capture state")
	}
}
