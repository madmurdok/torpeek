// Puts the page into the state a visual check needs: two open run rows, and
// the first video file's detail open inside each. Written for TOR-238's
// before/after pair; the "both arms" comparison it was measured for is no
// longer current practice - 1.6.2 put four of the controls that census
// demoted back on the accent (see tokens.css's --accent comment) - but the
// state itself is
// still a reasonable one for any check that wants open rows and an open
// file detail on screen.
const sleep = (ms) => new Promise(r => setTimeout(r, ms));
const out = {steps: []};

const byName = (n) => [...document.querySelectorAll(".run-row")]
  .find(r => (r.querySelector(".run-name")?.textContent || "").startsWith(n));

for (const name of ["Sintel", "Big.Buck"]) {
  let row = byName(name);
  if (!row) { out.steps.push("no row " + name); continue; }
  if (row.dataset.expanded !== "true") row.click();
  await sleep(1500);
  row = byName(name);
  const group = row.closest(".run-row-group");
  const opens = [...group.querySelectorAll(".picker-open")]
    .filter(o => o.getAttribute("aria-expanded") !== null);
  if (opens.length && opens[0].getAttribute("aria-expanded") !== "true") {
    opens[0].click();
    await sleep(1200);
  }
  const again = [...byName(name).closest(".run-row-group").querySelectorAll(".picker-open")]
    .filter(o => o.getAttribute("aria-expanded") !== null);
  out.steps.push(name + ": row=" + byName(name).dataset.expanded +
    " file=" + (again[0] && again[0].getAttribute("aria-expanded")));
}
await sleep(800);
window.scrollTo(0, 0);
await sleep(400);
const vis = (sel) => [...document.querySelectorAll(sel)].filter(e => e.getBoundingClientRect().width > 0).length;
out.visibleThumbs = vis(".thumb");
out.visibleReachBlocks = vis(".reach-block");
out.allReachBlocks = document.querySelectorAll(".reach-block").length;
out.badges = [...document.querySelectorAll(".run-badge")].map(b => b.dataset.state);
out.scrollHeight = document.documentElement.scrollHeight;
return JSON.stringify(out, null, 1);
