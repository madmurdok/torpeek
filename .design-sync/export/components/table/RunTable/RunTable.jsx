/* RunTable - torpeek's torrent table, and the accordion each row opens.
 *
 * A BRIDGE, NOT AN IMPLEMENTATION - the same rule FramePanel.jsx states at
 * length and this file does not repeat. The behaviour (nine columns,
 * client-side sorting, drag-a-border column widths, the one-second stall
 * ticker, the accordion) lives in run-table.js beside this file, which is
 * torpeek's own shipped source, verbatim.
 *
 * THE IMPORT BELOW IS THE WHOLE MECHANISM: the platform COMPILES the bundle
 * from these sources, so the element's code has to arrive through this import
 * to be in it. Importing for the side effect is enough - run-table.js ends in
 * customElements.define("run-table", RunTable).
 *
 * THERE IS NO EFFECT IN THIS WRAPPER, and that is a decision rather than an
 * omission. The element's API is entry-shaped - newRow(), bindRow(entry),
 * syncRow(entry), setRunExpanded(entry, expanded) - and an entry is torpeek's
 * own run record, assembled out of state.js's newRunState, this element's own
 * row parts and app.js's detail half, in that order. A wrapper cannot mint
 * one, and one that faked a subset would be a second app.js free to drift
 * from the first. So `hostRef` is the whole door for a live page, and a design
 * that wants the picture uses the markup in the card beside this file.
 *
 * The four services (toggleRun, cancelRun, setPriority, detailShown) must be
 * injected by setServices() before a row is bound; each is a POST against a
 * torpeek server, so nothing here can supply them.
 *
 * ---------------------------------------------------------------------------
 * WHY THIS SHELL HAS FOUR COLUMN HEADERS AND THE COMPONENT HAS TEN, and it is
 * the one thing to get right in this file.
 *
 * index.html ships THREE labelled headers plus the unlabelled actions one.
 * The other six - Peers, Seeds, Down, Up, Avail, Queue - are built by the
 * element itself, in connectedCallback, from run-table.js's LIVE_COLUMNS
 * (buildLiveColumnHeaders inserts them before the actions header). Nine of
 * the ten are sortable and resizable; the tenth is the actions column, which
 * carries no data-sort and never drags.
 *
 * So this markup must NOT write the six out: a shell that carried all of them
 * would give the header band sixteen cells - buildLiveColumnHeaders() inserts
 * the six live ones unconditionally, it does not check for ones already
 * there - over rows still built for ten (tokens.css's --run-tracks).
 *
 * The CARD beside this file does carry all ten, and for the opposite reason -
 * a preview card runs no scripts, so nothing builds them there. The two files
 * disagree on purpose, and this is the note that says so.
 * ---------------------------------------------------------------------------
 *
 * CHILDREN ARE THE ROWS, and this element is one of the three that can take
 * them: <run-table>, <compare-dialog> and <frame-panel> keep their markup
 * declarative in index.html and never overwrite their own subtree, so a
 * design may compose static `.run-row-group`s in JSX and they survive. The
 * other three elements of this export (<run-detail>, <file-list>,
 * <file-detail>) build their own markup with innerHTML and would destroy
 * anything passed in - see their own bridges.
 *
 * Do not mix: static children AND live rows from the element's own newRow()
 * in one #run-list is React and the element reconciling the same node list.
 */
// The module is imported from ../../../modules/ rather than from beside this
// file, and that path is load-bearing (TOR-208). Claude Design's checker takes
// every UPPERCASE-initial export of a module it finds under components/ as a
// COMPONENT. state.js has to travel with every element - each one imports
// ./state.js - and its five uppercase exports (ABSENT, FINAL and the three
// PRIORITY_* levels) are constants, not components: PRIORITY_HIGH is the
// number 1. Shipped inside the component folders they became five entries a
// design agent is offered and can do nothing with. Nothing outside
// components/ is scanned - the project's own templates/ carries .js files and
// none of them is indexed - so one shared modules/ folder keeps the index
// honest AND ships one copy of each module instead of state.js five times.
import "../../../modules/run-table.js";

export function RunTable({ hostRef, empty = true, children }) {
  return (
    <run-table ref={hostRef}>
      <section id="runs" className="runs">
        <h2 className="runs-title">Torrents</h2>
        <div className="run-table-wrap">
        <div id="run-table" className="run-grid">
          <div className="run-grid-head-row">
          <div className="run-grid-head" scope="col" data-sort="name" tabIndex={0} role="button" aria-sort="none"><span className="run-th-label">Name</span><span className="col-resizer" aria-hidden="true"></span></div>
          <div className="run-grid-head" scope="col" data-sort="when" tabIndex={0} role="button" aria-sort="descending"><span className="run-th-label">Added</span><span className="col-resizer" aria-hidden="true"></span></div>
          <div className="run-grid-head" scope="col" data-sort="status" tabIndex={0} role="button" aria-sort="none"><span className="run-th-label">Status</span><span className="col-resizer" aria-hidden="true"></span></div>
            {/* The six live columns are inserted between these two by
                buildLiveColumnHeaders() - see this file's own heading. */}
            <div className="run-grid-head run-actions-header" scope="col" aria-hidden="true"></div>
          </div>
          <div id="run-list">{children}</div>
        </div>
        </div>
        {/* The one genuinely empty state: no torrents at all. The element
            hides it the moment newRow() appends a first row. */}
        <p id="run-list-empty" className="run-list-empty" hidden={!empty}>Nothing yet - paste a magnet link to start.</p>
      </section>
    </run-table>
  );
}

export default RunTable;
