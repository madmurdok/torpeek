/* RunDetail - everything a torrent's expanded row says about THE RUN.
 *
 * A BRIDGE, NOT AN IMPLEMENTATION - the rule FramePanel.jsx states at length
 * and this file does not repeat. The behaviour (the header, the error line,
 * the confirmed name, sending the .torrent to a watch directory, and the
 * top-up/retry offer with the price the server computed) lives in
 * run-detail.js beside this file, which is torpeek's own shipped source,
 * verbatim.
 *
 * THE IMPORT BELOW IS THE WHOLE MECHANISM: the platform COMPILES the bundle
 * from these sources, so the element's code has to arrive through this import
 * to be in it. Importing for the side effect is enough - run-detail.js ends
 * in customElements.define("run-detail", RunDetail). That import also brings
 * <file-list> and, through it, <file-detail>: this element creates a
 * <file-list> in its own build() and appends it, so the whole three-deep tree
 * arrives with this one line.
 *
 * ---------------------------------------------------------------------------
 * THIS ELEMENT TAKES NO CHILDREN, and that is the difference between the two
 * halves of this export rather than an omission here.
 *
 * <run-table>, <compare-dialog> and <frame-panel> keep their markup
 * declarative in index.html, so a design may compose children in JSX and they
 * survive. This element does not: build() runs
 *
 *     this.innerHTML = '<div class="run-detail">' + DETAIL + "</div>";
 *
 * on connect, because there is one detail per torrent and index.html has
 * never held it. Anything passed as a child is destroyed by that line. So
 * this component renders the element EMPTY and lets it fill itself, and the
 * fixed sample of what it fills itself with is RunDetail.html beside this
 * file - which is also the markup a design should copy.
 *
 * IN REAL USE A PARENT MOUNTS THIS. <run-table>'s newRow() hands out the
 * `.run-detail-row`'s own `.run-detail-cell` and app.js mounts one of these
 * in it; nothing on the page puts a <run-detail> anywhere else. There is no
 * colspan and, since TOR-221, not even a `grid-column` - TOR-215 first
 * replaced the table with a grid and had the detail span it with
 * `grid-column: 1 / -1`, then TOR-221 moved the tracks onto each row, so the
 * row's own grid ends at the row and the detail is an ordinary block, as wide
 * as the wrapper it sits in. Rendered on its own it is a detail with no row
 * above it and no `.run-row-group` around it - which does NOT cost it its own
 * ground and accent rail: `.run-detail-cell` sets those itself and needs no
 * ancestor class to win them (TOR-215 dropped the `.run-table td` rule the
 * old `.run-table .run-detail-cell` selector existed only to outrank; detail.css's
 * own comment records it). The card carries that ancestry only because it is
 * the actual box a mounted detail sits in, not because the rule depends on it.
 * ---------------------------------------------------------------------------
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
import "../../../modules/run-detail.js";
import { useEffect, useRef } from "react";

export function RunDetail({ entry }) {
  const host = useRef(null);

  // The one door there is, and it needs torpeek's own run entry: bind(entry)
  // hands the record to this element and to the file list inside it, and
  // syncDetail() draws every line of it from state. An entry is assembled out
  // of state.js's newRunState, <run-table>'s row parts and app.js's detail
  // half, so a design cannot mint one - leave `entry` undefined and the
  // element stays the empty shell it builds, which is what it looks like
  // before its torrent has said anything.
  //
  // Six services (url, post, log, showError, redraw, cancelRun) must have
  // been injected by run-detail.js's setServices() before this runs;
  // syncDetail() ends in refreshAgain(), which is a GET against a torpeek
  // server.
  useEffect(() => {
    const el = host.current;
    if (!el || !entry) return;
    el.bind(entry);
    el.syncDetail();
  }, [entry]);

  return <run-detail ref={host}></run-detail>;
}

export default RunDetail;
