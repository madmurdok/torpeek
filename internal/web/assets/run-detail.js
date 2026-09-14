// THE RUN'S DETAIL, as a custom element (TOR-195), and the outermost of the
// three this ticket nests.
//
// It follows the three elements before it rather than inventing anything:
// light DOM, parts found with this.querySelector after the markup exists with
// a loud throw naming any that is missing, and one method per thing the
// outside is allowed to ask for. frame-panel.js's header carries the full
// reasoning for no shadow DOM; compare-dialog.js's carries the setServices
// shape this file also needs; run-table.js's says where the table/detail line
// falls, which is the line this element sits on the far side of.
//
// WHAT IT IS: everything a torrent's expanded row says about THE RUN. The
// header (badge, name, Save .torrent, Send to my client, Cancel), the error
// line, the note a send leaves, the confirmed name under it as the file list's
// caption (TOR-73, TOR-169, TOR-232), and - last in the pane, behind a
// disclosure of its own - the top-up/retry offer with the price the server
// computed, as a ledger (TOR-152, TOR-232). One instance per torrent, mounted
// in the cell the table hands out.
//
// ---------------------------------------------------------------------------
// THE MARKUP IS A TEMPLATE HERE, NOT DECLARATIVE IN index.html, and that is
// the one place these three elements depart from the three before them - so
// it is stated rather than left to be noticed.
//
// The panel, the compare dialog and the table are each ONE thing on the page,
// so their structure could stay in index.html and be WRAPPED, which is what
// keeps each comment next to the markup it explains. A run's detail is not
// one thing: there is one per torrent, built when the torrent appears and
// destroyed with it, and index.html has never held it - app.js built it from
// exactly this string, with exactly these comments, before this ticket. So
// the choice here was not "declarative markup or a template literal"; it was
// "the template literal it already is, or a <template> in index.html cloned
// per row". The literal wins on the same ground the wrapping won on: the
// comments explaining the header's fixed order, why .torrent-actions did not
// follow Save up into the header, and why the top-up offer sits above the
// list all stay exactly where they are, next to the markup they are about.
// Moving them into index.html would move them AWAY from the module that owns
// the behaviour they constrain.
//
// NO CUSTOM ELEMENT INSIDE THE TEMPLATE. The file list is created with
// document.createElement and appended below, not written into the string. Two
// reasons: a custom element written inside a template string is a boundary a
// reader cannot see, and an element parsed out of innerHTML is upgraded by a
// REACTION rather than synchronously, so its methods are not there to be
// called in the same breath. createElement constructs it on the spot.
// ---------------------------------------------------------------------------
//
// WHY THERE IS NO disconnectedCallback, and this is the trap this ticket paid
// for. run-table.js's syncRow ENDS WITH A RE-SORT, and reorderRuns moves both
// of a run's <tr>s with `this.list.append(...)` - which for a node already in
// the table is a REMOVE followed by an INSERT. So every element inside the
// detail row, this one included, is disconnected and reconnected on every
// redraw of every row: dozens of times a second on a live run.
//
// A disconnectedCallback that took this element's listeners off would
// therefore take them off on the first event after the page loads, and
// connectedCallback would have to put every one of them back on every event
// after that. Neither is needed, and the first is a page whose Cancel, Top up
// and Retry stop working silently. run-table.js's own rule is what settles
// it: a listener on a node THIS ELEMENT CREATED INSIDE ITSELF goes when the
// DOM goes, and only a listener on something that outlives the element -
// `window`, `document`, a timer - has to be a field and be removed. This
// element has none of those. So the listeners are added once, at build time,
// and nothing is torn down.
//
// That is also why build() is idempotent rather than trusting
// connectedCallback to run once. It runs every time the table re-sorts, and a
// second `this.innerHTML = ...` would throw away the file list, every frame
// grid and every open disclosure inside it.

import {
  FINAL,
  badgeLabel,
  badgeState,
  bytesLabel,
  cancellable,
  claimReopenedRun,
  displayName,
  nextDetailId,
  state,
} from "./state.js";
// Imported for its side effect - the module's last statement defines
// <file-list> - and for nothing else: the list's whole API is the methods on
// the instance this element creates. Importing it here rather than from
// app.js is what guarantees the definition exists before the first
// createElement("file-list") below, since a module's imports evaluate before
// its own body does.
import "./file-list.js";
// The page's disclosure, and this element's fourth use of it (TOR-232). The
// run's own ledger sits behind one, and it is the SAME class the torrent's
// line, a video file's block and its Metadata header apply through - which is
// what TOR-222 rebuilt it as a wrapper for. It writes aria-expanded, the
// region's `hidden` and the chevron in one place; the open state stays out
// here, on the record, exactly as it does at the other three.
import { Accordion } from "./accordion.js";

// THE SIX SERVICES THE PAGE INJECTS, in the shape events.js's setView,
// compare-dialog.js's and run-table.js's setServices already use, and for the
// same reason: each is something only app.js's bootstrap can do, and a missing
// name has to fail while the wiring is being written rather than at the first
// press of Top up.
//
//   url        resolves a path against document.baseURI and attaches the
//              access token (REQUIREMENTS.md 3.3 - the UI has to work under
//              an arbitrary base path). Every request this element makes
//              goes through it.
//   post       the one place a POST is sent, with its error shape.
//   log        one activity-log line, tagged with which torrent it is about
//              (app.js's logFor).
//   showError  the page's own error line, above the table.
//   redraw     one whole row redrawn, row half and detail half (app.js's
//              syncEntry). refreshAgain needs it: the answer to its request
//              lands asynchronously, and what it changes is read by the row
//              as well as by this element.
//   cancelRun  the ✕ this element's header carries. A POST, and deliberately
//              the SAME function the table's own ✕ and an un-tick mid-fetch
//              reach, so there is one place a cancel is sent from.
//
// Undefined until setServices runs, which is checked there rather than at each
// call site.
let url = null;
let post = null;
let log = null;
let showError = null;
let redraw = null;
let cancelRun = null;

const SERVICES = ["url", "post", "log", "showError", "redraw", "cancelRun"];

function setServices(services) {
  for (const name of SERVICES) {
    if (typeof services[name] !== "function") {
      throw new Error("run-detail: setServices needs a " + name + "() function");
    }
  }
  ({ url, post, log, showError, redraw, cancelRun } = services);
}

// DETAIL is the run's own half of an expanded row, and every comment in it is
// about the markup on the line beside it (see this module's header for why it
// is a string rather than markup in index.html).
//
// The file list is NOT in here: it is a nested element, created and appended
// by build() below, which is where the note about it being the last block in
// this pane lives.
const DETAIL =
  // A <div>, not a <header> (rundetail-b2.css:24) - the row's badge, name and
  // pinned controls, without the landmark role a real page header carries.
  // .run-detail-title is a <span> for the same reason (rundetail-b2.css:26):
  // detail.css states its own size and weight either way, so nothing here
  // depended on either tag beyond the one it names in its own CSS selector.
  '<div class="run-detail-header">' +
    '<span class="run-badge"></span>' +
    '<span class="run-detail-title"></span>' +
    // THE PINNED GROUP: Save .torrent, Send to my client, Cancel, in that
    // order and no other.
    //
    // The run's own .torrent is offered once the run has announced one
    // (TOR-73), pinned level with the name together with Cancel (TOR-169).
    // It used to sit two blocks down, under the summary, on the strength
    // of being a property of the torrent rather than of any one video
    // file - a property of the torrent belongs, if anything, even more
    // plainly on the torrent's own header than under its summary, so that
    // reasoning is what moved it here rather than what it argued against.
    // Cancel already lived in this header; .run-detail-header-actions
    // (detail.css) is where they sit in a fixed order so none moves when
    // another appears or disappears - see that rule's own comment for why
    // a top-up can put Save and Cancel on screen at once.
    //
    // SEND JOINED THEM IN TOR-232, moved up out of .torrent-actions below:
    // it and Save are the two things you can do WITH the .torrent, and they
    // are adjacent here. It is HIDDEN WITH display: none rather than
    // reserved with visibility - and the difference from Cancel right
    // beside it is exactly what makes that safe. Cancel toggles at RUNTIME
    // (a run stops being cancellable while you are looking at it), so its
    // box is kept and nothing slides sideways under the cursor; a missing
    // watch directory is fixed for the life of the page, so this group
    // reflows once, before anybody has looked at it, and never again.
    // Reserving a permanent gap for a button that can never appear would be
    // the worse of the two.
    //
    // CANCEL STAYS LAST, which is not a detail: it is flush against the
    // header's own right edge, and the group is `position: sticky` there,
    // so putting anything after it would move the one control whose
    // position TOR-169 fixed. (The accepted patch's own card drew the group
    // the other way round, Cancel first - that contradicts its own
    // sentence, "Cancel keeps the position it had", and TOR-169's landed
    // reasoning with it, so the order below is the one the readme argues
    // for rather than the one its mock happened to show.)
    '<span class="run-detail-header-actions">' +
      '<a class="torrent-save" download ' +
        'title="The info dictionary is the one the swarm sent, so this file\'s infohash is the torrent\'s. ' +
        'The wrapper around it is generated: the creation date is when the file was written, and the comment ' +
        'and created-by name the BitTorrent library, not whoever published the torrent.">Save .torrent</a>' +
      '<button type="button" class="torrent-send" hidden>Send to my client</button>' +
      '<button class="run-detail-cancel" type="button" data-idle>Cancel</button>' +
    '</span>' +
  "</div>" +
  '<p class="run-detail-error" hidden></p>' +
  // What is left of .torrent-actions once Send moved up into the header
  // (TOR-232): the note reporting what a send did, alone. It is a status
  // sentence rather than a control, and it is the only confirmation there
  // can be - nothing here can watch a torrent client pick a file up. It is
  // written by sendTorrent() and by nothing else, so it is empty on every
  // row nobody has pressed Send on, and detail.css takes it off screen
  // while it is (`:empty`) rather than the element being deleted: an empty
  // line costs its margins, a deleted one costs Send its whole feedback.
  '<p class="torrent-actions" hidden>' +
    '<span class="torrent-note"></span>' +
  '</p>' +
  // The torrent's own confirmed name, filled in and unhidden by
  // metadata_ready/needs_action (events.js). TOR-178: it used to also state
  // how many of the torrent's video files this run had picked ("N of M ...
  // selected") - that half is gone, so this paragraph carries the name
  // alone now. The torrent's own file count (M) did not go with it; see
  // the "Torrent files" spec renderFileMeta adds to each file's own
  // Metadata disclosure (file-detail.js).
  //
  // AND SINCE TOR-232 IT IS THE FILE LIST'S CAPTION. What it says - the
  // release title, and for a parked row what the torrent holds - is a
  // heading for the list of those files and nothing else, so it sits
  // immediately above them and detail.css sets it as one. build() inserts
  // the <file-list> directly after this paragraph; the two are one block.
  '<p class="torrent-summary" hidden></p>' +
  // <file-list> goes HERE, inserted by build() below - see its own comment
  // for why the element is created rather than written into this string.
  //
  // RUNNING THIS ROW AGAIN (TOR-152), in the detail rather than in the
  // row's own actions cell. Two reasons, and the first is the honest one:
  // .run-cell-actions is 3.8rem wide and nowrap, sized for ✕ and the two
  // queue arrows, so a fourth control there widens the column and squeezes
  // the torrent's name - the same measurement .run-cell-queue's own rule
  // records. The second is that this is where the run's other verbs
  // already are (Save .torrent above, Regenerate and Compare per file
  // below), and where there is room for the sentence that must be read
  // before the button is pressed.
  //
  // IT IS THE LAST BLOCK IN THE PANE SINCE TOR-232, under the files rather
  // than above them. It is still about the RUN rather than about any one
  // video file - which since TOR-195 is structural rather than a matter of
  // order, because the files are in a nested <file-list> and this offer is
  // outside it - but the files are what the row is mostly read for, and an
  // offer about the whole run reads better after them than before.
  //
  // THE REORDER IS IN THIS MARKUP, not in `order` in detail.css. The
  // accepted patch offers the CSS route and it works for the eye alone: DOM
  // order would still put Top up before the files it is about, so a
  // keyboard would reach the offer first and the two orders would disagree.
  //
  // AND THE BLOCK IS A DISCLOSURE. A settled run's ledger is four figures,
  // a caveat and a note, which is a lot of standing text on a row that is
  // finished - so it collapses, and .run-again-teaser is what makes that
  // honest: the toggle itself carries what pressing the button would spend.
  // Without it a settled run's only action would be hidden behind a row
  // that does not say it is there. The disclosure itself is the shared
  // Accordion, built in build() below.
  '<section class="run-again" hidden>' +
    '<h3 class="run-again-title">' +
      '<button type="button" class="run-again-toggle" aria-expanded="false">' +
        // The chevron's own box. The class that DRAWS it (.disclosure-mark,
        // base.css - the one rule all four of the page's disclosures share)
        // is put on by the Accordion at construction, so it is not written
        // here; this span exists because the mark must be a child of the
        // toggle rather than the toggle itself, or base.css's .7em box
        // would fight this button's own full-width flex row.
        '<span class="run-again-mark" aria-hidden="true"></span>' +
        '<span class="run-again-label">The run</span>' +
        '<span class="run-again-teaser"></span>' +
      '</button>' +
    '</h3>' +
    '<div class="run-again-body" hidden>' +
      '<p class="run-again-line"></p>' +
      '<p class="run-again-cost"></p>' +
      '<dl class="run-ledger"></dl>' +
      '<p class="run-again-note"></p>' +
      '<p class="run-again-foot">' +
        '<button type="button" class="run-again-go" hidden>Top up</button>' +
        '<button type="button" class="run-again-retry" hidden>Retry</button>' +
      '</p>' +
    '</div>' +
  '</section>';

// ---------------------------------------------------------------------------
// RUNNING A ROW AGAIN (TOR-152). Two jobs that look like one button and are
// not: TOP UP finishes a run that produced something and stopped at a
// ceiling, RETRY runs one that produced nothing again. Which of them a row
// offers is decided by what the row actually is, never by asking the person
// to know the difference.

// LIMIT_LEVER is the sentence for each ceiling a run can stop at, and it is
// the whole of TOR-152's second question: which lever is the right one.
//
// A per-run traffic raise only ever helps the first of these. The other two
// are recorded distinctly all the way from core (StopBudget, StopTime and
// StopRoof are three separate reasons since TOR-161 - see TopUp.Limit), so
// the page can say which one it was instead of offering more traffic to a
// run that never ran out of any.
const LIMIT_LEVER = {
  traffic: "stopped at this run's own traffic ceiling",
  time: "stopped at this run's own time limit",
  roof: "stopped at the client-wide traffic roof",
};

const LIMIT_NOTE = {
  time: "This run ran out of TIME, not traffic - a bigger traffic allowance would " +
      "change nothing. The run's own clock is -max-time.",
  roof: "The CLIENT-WIDE traffic roof stopped this, not this run's own ceiling, so " +
      "raising this run's allowance would change nothing: the roof is shared with " +
      "every other run and is set with -max-client-bytes. This runs again at the " +
      "ordinary ceiling, which is worth doing if whatever filled the roof has since gone.",
};

// WHAT RETRY DOES, WRITTEN ONCE (TOR-240). renderAgain reaches Retry from
// three directions - a failed run, a cancelled one, and since TOR-240 a
// cancelled one the ledger can also price - and each states the same promise
// with its own lead-in. It was already written twice before this ticket and
// adding a third copy is how a sentence starts drifting from itself, which is
// the defect TOR-178 and TOR-239 both removed from this very block of prose.
// The lead-ins differ because they say something different; the promise does
// not, so it lives here and the branches supply their own opening.
const RETRY_SAME_THING =
  "asks for the same thing again: the same source, the same files, the same ceiling.";

class RunDetail extends HTMLElement {
  constructor() {
    super();

    // The record this detail belongs to, set by bind() once the entry exists.
    // Null until then, which is a window of exactly two statements in app.js's
    // newRunEntry - the DOM has to exist before the entry that names it can.
    this.entry = null;
    // The nested file list, created by build(). Null until then.
    this.files = null;
  }

  connectedCallback() {
    this.build();
  }

  // build puts this element's own markup inside it, finds its parts and wires
  // its controls - ONCE, however many times this element is connected.
  //
  // The guard is not defensive tidiness: see this module's header. A run's two
  // rows are MOVED by the table's re-sort on every redraw, which disconnects
  // and reconnects everything inside them, and a second innerHTML would throw
  // away the file list, every frame grid and every open disclosure in it.
  //
  // Public rather than private because the element that creates one calls it
  // before appending it: createElement constructs a custom element
  // synchronously, but connectedCallback is a reaction, and the id the row's
  // toggle has to name (regionId) is read in the same turn.
  build() {
    if (this.detailEl) return;

    this.innerHTML = '<div class="run-detail">' + DETAIL + "</div>";

    // Found inside THIS element rather than by document id, so one torrent's
    // detail cannot pick up another's parts - which is the whole reason the
    // page can hold several open at once.
    this.detailEl = this.querySelector(".run-detail");
    // The id the row's disclosure names in aria-controls. Minted from the one
    // counter all three detail levels share (state.js's nextDetailId), so it
    // is unique across the document rather than only within this prefix.
    this.detailEl.id = nextDetailId("run-detail-");

    this.detailBadge = this.querySelector(".run-detail-header .run-badge");
    this.detailTitle = this.querySelector(".run-detail-title");
    this.detailCancel = this.querySelector(".run-detail-cancel");
    this.detailError = this.querySelector(".run-detail-error");
    this.torrentSummary = this.querySelector(".torrent-summary");
    this.torrentActions = this.querySelector(".torrent-actions");
    this.torrentSave = this.querySelector(".torrent-save");
    this.torrentSend = this.querySelector(".torrent-send");
    this.torrentNote = this.querySelector(".torrent-note");
    this.againEl = this.querySelector(".run-again");
    this.againTitle = this.querySelector(".run-again-title");
    this.againToggle = this.querySelector(".run-again-toggle");
    this.againMark = this.querySelector(".run-again-mark");
    this.againTeaser = this.querySelector(".run-again-teaser");
    this.againBody = this.querySelector(".run-again-body");
    this.againLedger = this.querySelector(".run-ledger");
    this.againLine = this.querySelector(".run-again-line");
    this.againGo = this.querySelector(".run-again-go");
    this.againRetry = this.querySelector(".run-again-retry");
    this.againCost = this.querySelector(".run-again-cost");
    this.againNote = this.querySelector(".run-again-note");

    // A missing part is a wiring error, not a state to degrade into: every
    // method below dereferences these, so failing here names the part that is
    // absent instead of throwing "cannot read property of null" out of
    // whichever handler happens to fire first. It is worth having even though
    // this element builds its own markup - a class renamed in DETAIL above and
    // not here is exactly the typo it catches, and it is silent otherwise.
    for (const [name, node] of Object.entries({
      detailEl: this.detailEl,
      detailBadge: this.detailBadge,
      detailTitle: this.detailTitle,
      detailCancel: this.detailCancel,
      detailError: this.detailError,
      torrentSummary: this.torrentSummary,
      torrentActions: this.torrentActions,
      torrentSave: this.torrentSave,
      torrentSend: this.torrentSend,
      torrentNote: this.torrentNote,
      againEl: this.againEl,
      againTitle: this.againTitle,
      againToggle: this.againToggle,
      againMark: this.againMark,
      againTeaser: this.againTeaser,
      againBody: this.againBody,
      againLedger: this.againLedger,
      againLine: this.againLine,
      againGo: this.againGo,
      againRetry: this.againRetry,
      againCost: this.againCost,
      againNote: this.againNote,
    })) {
      if (!node) throw new Error("run-detail: no " + name + " inside the element");
    }

    // WHAT THE TORRENT HOLDS (TOR-180), and since that ticket the row's
    // ordinary content rather than a state one run happens to be in: this
    // list is on screen in every state that knows a file list, not only for
    // a torrent parked waiting to be picked from.
    //
    // SINCE TOR-182 EACH FILE'S OWN DETAIL - its metadata, its progress, its
    // frames and its buttons - hangs off that file's own row inside this list
    // rather than in a `<section class="files">` below it, so there is nothing
    // to put between the list and the next block. Since TOR-195 the three are
    // elements rather than three stretches of one file, and this insertion is
    // the second of the three boundaries: everything outside is about the run,
    // everything inside the list is about the files, and this element never
    // learns what went in.
    //
    // INSERTED BEFORE .run-again RATHER THAN APPENDED (TOR-232). It used to be
    // the last block in the pane; the run's own offer is now, under the files
    // instead of above them. Doing it here rather than with `order` in
    // detail.css is the whole point: `order` moves what the eye sees and
    // leaves DOM order alone, so a keyboard would still reach Top up before
    // the files it is about. .run-again is the one block that follows, so the
    // insertion point is named rather than counted.
    //
    // Built before it is inserted rather than left to its own
    // connectedCallback: createElement constructs it synchronously, but
    // connectedCallback is a reaction, and its own build has to have happened
    // before anything reaches its methods. build() is idempotent, so calling
    // it here and again on connect costs one field test.
    this.files = document.createElement("file-list");
    this.files.build();
    this.detailEl.insertBefore(this.files, this.againEl);

    // THE RUN'S LEDGER, BEHIND THE PAGE'S OWN DISCLOSURE (TOR-232), and this
    // is the shared Accordion's first use outside the three it was built from
    // - which is the claim TOR-222 made when it turned the component into a
    // wrapper over a box the caller provides. Nothing here had to be arranged
    // for it: <section class="run-again"> is the box, the <h3> is the header
    // the control lives in, and the body is the header's sibling inside it,
    // which is the shape the constructor CHECKS rather than trusts.
    //
    // LEVEL 2, which is the depth this sits at - one in from the run, the same
    // as a video file's block - and levels are depths rather than component
    // names: what a level decides is how loudly the open state is dressed, and
    // at this depth the answer is "not at all". Level 2's own name in that
    // table is still "file", after the first thing that sat at this depth; it
    // is not a claim that nothing else may.
    //
    // The mark is the span rather than the button, unlike level 2's other
    // caller: .picker-open IS a triangle-sized button, while this toggle is a
    // full-width row with a label and a figure in it, so the .7em box belongs
    // to a child of it.
    this.againAccordion = new Accordion({
      level: 2,
      container: this.againEl,
      summary: this.againTitle,
      toggle: this.againToggle,
      region: this.againBody,
      mark: this.againMark,
    });

    // Every listener is an arrow function, deliberately: a `function`
    // declaration used as a listener is given the LISTENING ELEMENT as its
    // `this`, so `this.entry` inside one would be the button's own missing
    // field rather than this element's record - which is TOR-194's shipped
    // regression (endColumnDrag) in the one shape a text check cannot see.
    //
    // They read this.entry when they fire, which is why binding an entry is
    // one assignment rather than four closures: the DOM has to exist before
    // the entry that names it can, and a handler that reads the field at click
    // time does not care which came first.
    this.detailCancel.addEventListener("click", () => cancelRun(this.entry.id));
    // The disclosure's own listener sits on the toggle, the way the Metadata
    // block's does one level in: this control opens a region that is its
    // SIBLING, so there is no click inside the region that could reach it, and
    // none of the exceptions the run and file levels need applies here.
    this.againToggle.addEventListener("click", () => {
      this.setAgainExpanded(!this.entry.againExpanded);
    });
    this.torrentSend.addEventListener("click", () => this.sendTorrent());
    this.againGo.addEventListener("click", () => this.topUpRun());
    this.againRetry.addEventListener("click", () => this.retryRun());
  }

  // regionId is the id the row's own disclosure button has to name in
  // aria-controls, and the one thing about this element the TABLE's half of
  // the row needs. run-table.js sets aria-expanded (the row's own state) and
  // the page sets aria-controls (the id only the detail can mint) - one
  // attribute each, on the same button, which is the line TOR-194 drew.
  get regionId() {
    this.build();
    return this.detailEl.id;
  }

  // bind hands this element the record it draws from. One assignment, and it
  // is separate from build() for the reason run-table.js's newRow and bindRow
  // are separate: the entry does not exist when the DOM is built, because it
  // is assembled OUT OF the DOM (state.js's newRunState, the table's row parts
  // and this element).
  bind(entry) {
    this.entry = entry;
    this.files.bind(entry);
  }

  // syncDetail is the detail half of one redraw of one torrent - the half
  // app.js's syncEntry calls after the table has redrawn the row (which is
  // where the order lives, not here).
  //
  // THE TWO HALVES DO NOT SHARE A COMPUTATION, deliberately, even though both
  // need displayName(entry): each reads it from state itself rather than one
  // handing the other its answer. That is the same rule the whole split rests
  // on - a renderer reads state, never another renderer's leftovers - and the
  // price is one call to a pure derivation.
  syncDetail() {
    const entry = this.entry;

    const shown = displayName(entry);
    this.detailBadge.textContent = badgeLabel(entry);
    this.detailBadge.dataset.state = badgeState(entry);
    this.detailTitle.textContent = shown.text;
    this.detailTitle.classList.toggle("run-name-provisional", shown.provisional);
    // The sentence under the header, from entry.summaryLine - which
    // metadata_ready and needs_action each write their own version of
    // (events.js). Drawn here, on every event, rather than by those two
    // handlers reaching in: that is the whole of "rendering reads from state
    // rather than from whatever the last handler left in scope".
    this.renderSummaryLine();
    // data-idle, not .hidden: Save .torrent sits right next to Cancel in
    // .run-detail-header-actions (TOR-169), and [hidden]'s display: none would
    // let Save slide over to fill the gap the instant Cancel is not
    // cancellable - the same "control that jumps sideways" .run-priority-up/
    // -down are disabled rather than hidden at the ends of their band to
    // avoid. data-idle keeps Cancel's box in the flow (see its own rule in
    // detail.css) so Save's position never depends on it.
    this.detailCancel.toggleAttribute("data-idle", entry.disk || !cancellable(entry.state));
    this.detailError.hidden = !entry.error;
    this.detailError.textContent = entry.error || "";
    // The file list, and which of its controls this row's state earns
    // (TOR-180). This used to be one rule reading `state === "needs-action"`,
    // which is what made the list a state rather than the row's content.
    this.files.syncFileList();
    // TOR-152, in this order on purpose: draw whatever answer this row already
    // has, then ask for a newer one if the row has moved on. Drawing first is
    // what keeps the section from flickering empty on every event between two
    // answers.
    this.renderAgain();
    this.refreshAgain();
  }

  // resetView takes off screen everything resetRunState (state.js) took out of
  // the entry - what a run_state "reset" means for the DOM: this run's own
  // history is starting over (a fresh start, or a reconnecting page about to
  // replay it from the beginning), not "every torrent on the page is gone".
  //
  // TWO FUNCTIONS RATHER THAN ONE (TOR-191), and not for tidiness. Every field
  // the state half clears is something the replayed history is about to state
  // again; a renderer keeping its own copy of one of them would be a second
  // place the reset had to be got right, which is exactly how a reconnect comes
  // to leave a stale set behind (TOR-184). So nothing here DECIDES anything -
  // it draws the emptiness the state half already established, which is why
  // every line below calls the one function that may draw the thing it names.
  //
  // events.js calls the two together, in that order, and nowhere else does.
  resetView() {
    // The list's own emptying, which is the file list's to do: since TOR-182
    // the file blocks live INSIDE its rows, so there is no separate container
    // for this element to empty. entry.fileEntries, the only handle on those
    // blocks, was already cleared by resetRunState before this ran.
    this.files.reset();
    // The summary paragraph and the run's own .torrent, both of which read a
    // field the state half emptied rather than being reached into.
    this.renderSummaryLine();
    this.renderTorrent();
  }

  // renderSummaryLine draws the sentence under the header from
  // entry.summaryLine - the torrent's own confirmed name plus its file
  // count, video count and total size for a settled one, or for a parked
  // one the name plus what it holds and that nothing is captured yet.
  //
  // ONE FUNCTION, so the paragraph can never be left visible and empty or
  // filled and hidden: an empty string IS the absence, exactly the rule
  // file-list.js's setFileNote follows for a file's own note one level in. The
  // two sentences themselves are written by the two messages that carry a name
  // (events.js's applyMetadataReady and applyNeedsAction); nothing here
  // chooses between them, which is why a parked row's sentence does not change
  // the instant its first tick moves it out of needs-action.
  //
  // TOR-258: a settled run's summaryLine (applyMetadataReady) states all four
  // things rundetail-b2.css's own comment names this caption for - "the
  // release title, how many files, how many of them video, the size" - which
  // is back to stating more than detailTitle, four lines up, already does.
  // TOR-239 (54ed5cc) used to hide this paragraph on a settled run instead,
  // because TOR-178 (f9825c5) had left summaryLine as the bare confirmed
  // name with nothing appended and the caption then repeated the heading
  // verbatim - but the "owner's own call" that comment (and TOR-239's after
  // it) claimed for removing the count was never a quote, which the
  // divergence inventory (TOR-256) went looking for and did not find, so
  // THE RULE puts the template's own text back rather than keeping the
  // suppression. The guard below - "does this line say anything the heading
  // does not" - still holds for both states; a settled run's line simply has
  // something to say again.
  renderSummaryLine() {
    const entry = this.entry;
    const line = entry.summaryLine;
    const caption = line && line !== displayName(entry).text ? line : "";
    this.torrentSummary.textContent = caption;
    this.torrentSummary.hidden = !caption;
  }

  // refreshAgain asks the server what finishing this row would cost, once per
  // answer worth having.
  //
  // ONLY FOR AN OPEN ROW, and that is the same rule loadFileDetail follows one
  // level down: the endpoint reads every selected file's manifest off disk -
  // which is exactly what GET /runs refuses to do for fifty rows at once (see
  // walkRuns) - so it is paid for the row a person is actually looking at, and
  // not before.
  //
  // againKey is what makes calling this from syncDetail safe: syncDetail runs
  // on every event, and without the key a run streaming twenty frames would
  // ask twenty times for an answer that cannot change until it finishes. The
  // key carries the completeness counts as well as the state, so the one
  // moment the answer DOES change - a run ending, having filled some gaps -
  // asks again.
  refreshAgain() {
    const entry = this.entry;
    if (!entry.expanded || !entry.infohash) return;
    if (!entry.disk && !FINAL.has(entry.state)) return;

    const key = [entry.infohash, entry.params, entry.state, entry.complete, entry.selected].join(":");
    if (entry.againKey === key) return;
    entry.againKey = key;

    const target = url("runs/" + entry.infohash + "/topup");
    // The set, when this row knows which one it is. A live row that finished
    // while the page watched does not - run_state carries no params - and the
    // server resolves it from the infohash instead (Server.TopUp), by the very
    // rule that decides whether this row could have merged with a disk record
    // at all.
    if (entry.params) target.searchParams.set("params", entry.params);

    fetch(target)
      .then((response) => (response.ok ? response.json() : null))
      .then((data) => {
        // A 404 is a row with no record on disk - a failed run, most often,
        // which is precisely the row that gets Retry and no top-up. Null
        // rather than a zeroed answer, so renderAgain can tell "nothing to
        // finish" from "nothing was asked".
        entry.topup = (data && data.topup) || null;
        if (entry.topup && entry.topup.params) entry.params = entry.topup.params;
        redraw(entry);
      })
      .catch(() => {});
  }

  // renderAgain draws whichever of the two verbs this row has, and - for a top
  // up - the traffic it will be allowed BEFORE it is spent.
  //
  // That last part is the requirement, not a nicety. TOR-50's trap is that n is
  // per video file, so the ceiling a person meets is the per-file figure times
  // the files selected rather than the number in the flag's help; this is the
  // second place that trap can bite, so the line states the multiplication
  // (frames × files) and the figure states bytes, both from the server's own
  // arithmetic rather than this page's.
  renderAgain() {
    const entry = this.entry;
    const t = entry.topup;
    // Retry is offered for a run that ENDED WITHOUT A RESULT, which is what
    // failed means (a run-scoped core.Failed) and what cancelled can mean. A
    // disk row is never one: it exists because a run wrote a record, and it
    // has no live entry to run again anyway.
    const canRetry = !entry.disk && (entry.state === "failed" || entry.state === "cancelled");
    // Only on a row that has SETTLED. A row mid-run is not a row with an offer
    // on it: the figure this block states was priced off a manifest the run in
    // flight is rewriting, and the button would ask the server to start a run
    // that is already going (refused, correctly, by Server.again). The whole
    // block goes rather than the buttons alone - what it says stops being true
    // for as long as the run lasts, and refreshAgain brings it back the moment
    // the run reaches a final state.
    const settled = entry.disk || FINAL.has(entry.state);
    const canTopUp = settled && !!t && !t.refused && t.remaining > 0;
    // t.complete is the one refusal that says nothing a person does not
    // already have: the row's own DONE/PARTIAL badge already carries "every
    // frame this run asked for is already on disk" (TOR-178), so that refusal
    // draws no line here at all - the block collapses rather than repeating
    // it. Every other refusal reason is a genuine fact about the record (a
    // stale one, or files missing from disk) and still gets drawn below.
    const showRefusal = settled && !!t && !!t.refused && !t.complete;

    // TOR-242: THE ONE READING THAT OUTLIVES A REFUSAL, computed here rather
    // than inside the canTopUp block alone. t.limit is what absorbCost
    // (runs.go) last read off a file's own manifest, set BEFORE price() ever
    // decides whether a top-up is offered - so a set price() refuses (the
    // roof-floor case: what finishing would cost at the very least is more
    // than the client-wide roof allows) can still carry a genuine "stopped
    // at ..." reading from the run that wrote it. Emptying the whole ledger
    // on every refusal - which is what this used to do - threw that reading
    // away exactly where a zero-frame finish needed it most: canRetry's own
    // branches below say a run "produced nothing" or "was cancelled" without
    // ever saying why. A set with no recorded limit (t.limit === "", or no
    // record at all - t itself null) still reads as "" here, so the row
    // stays dropped there rather than drawn beside a blank - absent-is-not-
    // zero, unchanged from before this ticket.
    const stopped = t && LIMIT_LEVER[t.limit]
      ? LIMIT_LEVER[t.limit] +
          (t.limit === "traffic" && t.ceiling_bytes ? " · " + bytesLabel(t.ceiling_bytes) : "")
      : "";

    this.againRetry.hidden = !canRetry;
    this.againGo.hidden = !canTopUp;
    this.againEl.hidden = !canRetry && !canTopUp && !showRefusal;

    if (canTopUp) {
      const short = t.files.filter((f) => f.captured < f.planned).length;
      const asked = t.count * t.files.length;
      // THE PROSE LINE RESTATES THE LEDGER'S ARITHMETIC AS A SENTENCE
      // (TOR-258), exactly as rundetail-b2.css's own settled-state mock draws
      // it above the ledger: "19 of 24 frames taken — the ceiling asked for
      // was 8 × 3 file(s), and 5 point(s) are still missing across 2
      // file(s)." TOR-232 (c392c65) left this line empty for a pure top-up
      // instead, on the grounds that the sentence and the rows say the same
      // four figures twice - true, and still the reason the ledger is the
      // BETTER of the two (labels left, figures right, tabular, readable
      // against each other) - but "the accepted design's own card kept both"
      // was that commit's own observation about the template, not an
      // owner's word for dropping half of what it draws, and THE RULE (the
      // template is the spec) does not accept the former as the latter. So
      // the sentence is back, built from the same numbers the ledger below
      // renders rather than a second copy of that arithmetic.
      //
      // TOR-240: a cancelled run can also be one the ledger above prices -
      // the record is settled, and settled is all canTopUp asks - so this
      // branch is reached whether or not canRetry is also true. When it is,
      // Retry's own sentence still wins here (that combination is not one
      // rundetail-b2 draws, and the ledger's arithmetic is the top-up's
      // regardless of which sentence sits above it), the same as before this
      // ticket.
      this.againLine.textContent = canRetry
        ? "Retry " + RETRY_SAME_THING
        : t.captured + " of " + asked + " frames taken — the ceiling asked for was " +
            t.count + " × " + t.files.length + " file(s), and " + t.remaining +
            " point(s) are still missing across " + short + " file(s).";
      // TOR-50's trap is stated by the second row rather than left implied: -n
      // is frames PER VIDEO FILE, so the ceiling a person meets is the
      // per-file figure times the files selected.
      this.renderLedger([
        ["Frames taken", String(t.captured)],
        ["Ceiling asked", t.count + " × " + t.files.length + " file(s) = " + asked],
        ["Still missing", t.remaining + " point(s) across " + short + " file(s)"],
        // ABSENT IS NOT ZERO, at the one row where it bites: a set nothing
        // stopped has NO answer here, and renderLedger drops the row rather
        // than drawing a label beside a blank. The three rows above always
        // have one, including a real reading of 0. `stopped` is the reading
        // computed above the branch (TOR-242), so the refused/retry paths
        // below draw the same one instead of a second copy of this logic.
        ["Stopped by", stopped],
      ]);
      // The figure, in the accent each file row's own cost line wears, because
      // it is the same promise: this is what pressing the button spends.
      this.againCost.textContent = t.raise_helps
        ? "up to " + bytesLabel(t.offer_bytes) + " more traffic" +
            (t.roof_capped ? " (all the client-wide roof allows)" : "") +
            " — a ceiling sized to finish in one press, not an estimate of what it will cost"
        : "at the ordinary ceiling — no raise would help";
      this.againCost.title = t.files
        .map((f) => f.path + ": " + f.captured + "/" + f.planned)
        .join("\n");
      // THE TEASER, and it is what earns this block the right to be collapsed
      // at all: everything above is behind a toggle now, so the toggle has to
      // say what pressing the button would spend.
      //
      // ZERO IS READ AS THE TOKEN'S OWN DOC DEFINES IT (runs.go's OfferBytes):
      // "ZERO MEANS THE ORDINARY CEILING rather than nothing". So the figure
      // is shown only when there IS one, and a zero says what a zero means
      // instead of rendering as "top up 0 B" - a promise of nothing, on the
      // one control that spends somebody's allowance.
      // TOR-240: named alongside the top-up rather than only implied by
      // Retry sitting there unexplained - "retry · " matches the separator
      // the refused-and-retry teaser below already wears, so the two offers
      // read the same way wherever they land together.
      this.againTeaser.textContent = (canRetry ? "retry · " : "") +
        (t.raise_helps && t.offer_bytes
          ? "top up " + bytesLabel(t.offer_bytes)
          : "top up at the ordinary ceiling");
      // Said rather than left to be discovered. Pieces are discarded after
      // every run (REQUIREMENTS.md 2.9), so this is not a download resuming
      // where it stopped: the frames come back for free off disk, and the
      // piece data behind the points that are still missing is fetched again.
      // That is what makes a top-up cheap despite the discard, and a person
      // expecting a byte-for-byte continuation would be surprised twice - once
      // by the cost, once by the wait.
      this.againNote.textContent =
        (LIMIT_NOTE[t.limit] ? LIMIT_NOTE[t.limit] + " " : "") +
        "The " + t.captured + " frame(s) already taken are reused off disk. The piece data " +
        "for the " + t.remaining + " point(s) still missing is fetched again - pieces are " +
        "discarded after every run, so only the frames survive, never the download.";
      return;
    }

    // NOTHING TO TOP UP, in every one of the ways there are - and this is the
    // half the teaser has to get right, because a toggle promising a figure
    // over an empty body is a worse interface than the block it replaced.
    // There is no ARITHMETIC to state on any of these paths - no ceiling
    // asked, no traffic figure priced, nothing sized to finish in one press -
    // so the cost line stays empty exactly as before. The ledger is not
    // always empty any more (TOR-242): it still carries `stopped`, computed
    // above, when the record has one. A run that ended having captured
    // nothing used to read the same "nothing to top up" whether it stalled,
    // was refused, was cancelled or genuinely left no record at all - four
    // different facts collapsed into one silence. `stopped` is "" for the
    // last of those (t is null, or t.limit was never set), so the row still
    // drops there - absent-is-not-zero, same rule as the canTopUp branch
    // above, just reached from a path that used to discard it regardless.
    this.renderLedger(stopped ? [["Stopped by", stopped]] : []);
    this.againCost.textContent = "";
    this.againCost.title = "";

    if (showRefusal) {
      this.againLine.textContent = t.refused;
      this.againNote.textContent = "";
      // Retry can be on offer alongside a refusal (a cancelled run whose
      // record is stale), so the teaser names it when it is there rather than
      // saying only what is NOT.
      this.againTeaser.textContent = canRetry
        ? "retry · nothing to top up"
        : "nothing to top up";
      return;
    }

    if (canRetry) {
      this.againLine.textContent = entry.state === "failed"
        ? "This run produced nothing, so there is nothing to top up — retry " + RETRY_SAME_THING
        : "This run was cancelled — retry " + RETRY_SAME_THING;
      this.againNote.textContent = "";
      this.againTeaser.textContent = "retry · nothing to top up";
      return;
    }

    // And the row that offers neither. The section itself is hidden above; the
    // teaser is cleared with the rest so a row that later opens onto one of
    // the branches above cannot inherit a figure from this one.
    this.againLine.textContent = "";
    this.againNote.textContent = "";
    this.againTeaser.textContent = "";
  }

  // renderLedger draws the <dl> of figures, one <dt>/<dd> pair per row that
  // HAS a reading.
  //
  // A pair whose value is the empty string is not drawn at all, rather than
  // drawn empty, and that is this project's absent-is-not-zero rule rather
  // than tidiness: a label beside a blank reads as a reading that came back
  // with nothing in it, which is a different fact from there being no such
  // reading to take. A genuine 0 arrives here as the string "0" and is drawn.
  //
  // Rebuilt rather than patched, because the set of rows is not fixed - which
  // rows a row HAS is what changes between two answers - and because a <dl>
  // of four pairs is cheaper to write than to diff.
  renderLedger(rows) {
    const out = [];
    for (const [label, value] of rows) {
      if (!value) continue;
      const dt = document.createElement("dt");
      dt.textContent = label;
      const dd = document.createElement("dd");
      dd.textContent = value;
      out.push(dt, dd);
    }
    this.againLedger.replaceChildren(...out);
  }

  // setAgainExpanded is the ONE function that may change whether the run's
  // ledger is on screen - the same discipline setRunExpanded, setFileExpanded
  // and setMetaExpanded keep at the other three depths, and for the same
  // reason: no event arriving for this run may open or close it, so a person's
  // click cannot be undone from under them by a frame landing.
  //
  // THE STATE GOES ON THE RECORD, not into the Accordion, and here that is not
  // a style preference either. This element's DOM is MOVED on every redraw -
  // run-table.js's syncRow ends in a re-sort, and reorderRuns relocates both of
  // a run's rows with append(), which for a node already in the table is a
  // remove followed by an insert. Anything the component remembered would
  // still be there afterwards, so the move alone does not prove it; what does
  // is that entry.againExpanded is where the answer comes from, and the
  // component is told it.
  setAgainExpanded(expanded) {
    this.entry.againExpanded = expanded;
    this.againAccordion.apply(expanded);
  }

  // topUpRun asks for the gaps in this row's own result set to be filled.
  //
  // It sends the SET, never a number: the extra traffic was computed by the
  // server, shown on this row, and is recomputed by the server when this lands
  // (Server.TopUpRun). A page that could name its own ceiling would be a page
  // that could spend somebody's allowance by asking.
  //
  // claiming is set before the request, not after it, because the socket races
  // the response: the run this starts can publish its first run_state before
  // the fetch settles, and resolveIncomingRun needs the flag already up to
  // fold that id into this row instead of opening a second one.
  async topUpRun() {
    const entry = this.entry;
    showError("");
    this.againGo.disabled = true;
    entry.claiming = true;
    try {
      const info = await post("runs/topup", {
        infohash: entry.infohash,
        params: entry.params || undefined,
        // The row's own live id, when it has one, so the server can re-arm
        // this very entry rather than mint a second one for one torrent. A
        // disk row sends none - nothing ever minted one for it.
        id: entry.disk ? undefined : entry.id,
      });
      log(entry, "topping up: " + (entry.topup && entry.topup.remaining) + " point(s), up to " +
          bytesLabel((entry.topup && entry.topup.offer_bytes) || 0) + " more traffic");
      claimReopenedRun(entry, info.id);
      // TOR-203: the redraw belongs to the caller, and this one used to be done
      // for it by a call state.js could not make. Without it a re-armed run
      // keeps its old row until the socket's next message.
      redraw(entry);
    } catch (err) {
      entry.claiming = false;
      showError(String(err.message || err));
      log(entry, "could not top up: " + (err.message || err));
    } finally {
      this.againGo.disabled = false;
    }
  }

  // retryRun runs this row's own request again, unchanged.
  //
  // The question the owner actually asked of a torrent whose metadata never
  // arrived - "как теперь его заново запустить?" - had no answer on this page
  // at all: the row sat there and the only way back was to paste the magnet a
  // second time. This is that answer, and it deliberately raises nothing (see
  // Server.RetryRun): a run that never reached a ceiling is not one a bigger
  // ceiling helps.
  async retryRun() {
    const entry = this.entry;
    showError("");
    this.againRetry.disabled = true;
    entry.claiming = true;
    try {
      const info = await post("runs/retry", { id: entry.id });
      log(entry, "retrying");
      claimReopenedRun(entry, info.id);
      // TOR-203: the redraw belongs to the caller, and this one used to be done
      // for it by a call state.js could not make. Without it a re-armed run
      // keeps its old row until the socket's next message.
      redraw(entry);
    } catch (err) {
      entry.claiming = false;
      showError(String(err.message || err));
      log(entry, "could not retry: " + (err.message || err));
    } finally {
      this.againRetry.disabled = false;
    }
  }

  // renderTorrent draws the run's own .torrent - the save link in the header,
  // and where this server has somewhere to send it, the group below it
  // (TOR-169) - from entry.torrentURL.
  //
  // The one thing that decides whether the save link is there is whether the
  // run announced a URL for it, which the server only does when the file is
  // really on disk (server.go's record). So a run captured before torpeek
  // kept one, and a run whose write failed, simply have no link; nothing here
  // guesses at a path, and there is no broken link to press.
  //
  // The anchor carries a bare download attribute rather than a filename: the
  // server sends a Content-Disposition that already names the file after the
  // torrent itself (TOR-170) - or, absent a name, after its infohash - and
  // that server-sent filename is what a browser uses. Putting a name here too
  // would only be a second name that never takes effect.
  //
  // .torrent-actions (Send to my client, and the note reporting what a send
  // did) is a separate decision from the save link's own: it needs both a
  // .torrent AND a watch directory (state.watch) to have anything to show, so
  // it is gated on both rather than mirroring the save link's single
  // condition - see the block's own comment in DETAIL above.
  //
  // IT IS NOT CALLED FROM syncDetail, deliberately, even though it reads
  // nothing but state: it clears entry.torrentNote, and syncDetail runs on
  // every event - so "sent to /path/to/watch" would be wiped a moment after it
  // appeared. Its callers are the two moments the link itself can change (the
  // run's own done event and a reset, both events.js) and app.js's
  // loadDefaults, which is the one moment state.watch itself can change and is
  // before any send can have happened.
  renderTorrent() {
    const entry = this.entry;
    this.torrentSave.hidden = !entry.torrentURL;
    this.torrentNote.textContent = "";
    if (!entry.torrentURL) {
      this.torrentSend.hidden = true;
      this.torrentActions.hidden = true;
      return;
    }
    this.torrentSave.href = url(entry.torrentURL);
    this.torrentSend.hidden = !state.watch;
    this.torrentActions.hidden = !state.watch;
  }

  // sendTorrent asks the server to drop this run's .torrent into the watch
  // directory a torrent client on that host is already reading (TOR-73).
  //
  // It is a separate action from the link beside it, not a fallback for it: the
  // link saves the file where the BROWSER is, which on a seedbox deployment is
  // somebody's laptop, while this one queues the torrent where the UI itself is
  // running. The answer names the file that landed, which is the only
  // confirmation available - nothing here can watch a torrent client pick it up.
  async sendTorrent() {
    const entry = this.entry;
    if (!entry.torrentURL) return;

    this.torrentSend.disabled = true;
    this.torrentNote.textContent = "sending…";
    try {
      const info = await post(entry.torrentURL + "/watch", {});
      this.torrentNote.textContent = "sent to " + (info.path || "the watch directory");
      log(entry, "torrent sent to " + (info.path || "the watch directory"));
    } catch (err) {
      this.torrentNote.textContent = String(err.message || err);
      log(entry, "sending the torrent failed: " + (err.message || err));
    } finally {
      this.torrentSend.disabled = false;
    }
  }
}

// Native, no bundler: this is the whole registration mechanism, and importing
// this module for its side effect is how app.js gets the element defined
// before its own newRunEntry creates the first one.
customElements.define("run-detail", RunDetail);

// THE SURFACE IS THE CLASS PLUS setServices (TOR-209's rule, applied by
// TOR-208). DETAIL, LIMIT_LEVER and LIMIT_NOTE were imported by nobody -
// checked across the whole repository - and detailtree_test.go reads DETAIL
// out of this module's TEXT (jsConst), which needs no export. setServices
// stays because app.js imports it by name and it is point 7 of the element
// pattern. See frame-panel.js's own export block for the full reasoning, and
// for why an extra name here is not free any more.
export { RunDetail, setServices };
