// Criterion 5's page: the four frame-cell states (TOR-110) and the swarm
// chip's four healths (TOR-153), rendered, with a pixel reading of each.
const sleep = (ms) => new Promise(r => setTimeout(r, ms));
const byName = (n) => [...document.querySelectorAll(".run-row")]
  .find(r => (r.querySelector(".run-name")?.textContent || "").includes(n));

for (const name of ["live-ok", "live-warn", "live-bad", "live-pend", "Sintel"]) {
  let row = byName(name);
  if (!row) continue;
  if (row.dataset.expanded !== "true") row.click();
  await sleep(1400);
  row = byName(name);
  const opens = [...row.closest(".run-row-group").querySelectorAll(".picker-open")]
    .filter(o => o.getAttribute("aria-expanded") !== null);
  if (opens.length && opens[0].getAttribute("aria-expanded") !== "true") {
    opens[0].click();
    await sleep(1400);
  }
}
await sleep(1000);
window.scrollTo(0, 0);
await sleep(400);

const vis = (e) => { const r = e.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
const rowOf = (e) => (e.closest(".run-row-group")?.querySelector(".run-name")?.textContent || "").slice(0, 18);

// How each cell state is actually drawn - the computed properties that carry
// the state, read off the element that paints them, not off the stylesheet.
const cells = [];
for (const t of document.querySelectorAll(".thumb")) {
  if (!vis(t)) continue;
  const state = [...t.classList].find(c => c.startsWith("thumb-"));
  const pic = t.querySelector("img, .thumb-box");
  const cs = getComputedStyle(pic);
  cells.push({
    row: rowOf(t), state,
    bg: cs.backgroundColor, border: cs.borderTopStyle + " " + cs.borderTopColor,
    foot: cs.borderBottomWidth + " " + cs.borderBottomColor,
    shadow: cs.boxShadow, code: t.querySelector(".thumb-code")?.textContent || "",
  });
}
const byState = {};
for (const c of cells) {
  const key = c.state + " | bg " + c.bg + " | border " + c.border + " | foot " + c.foot + (c.code ? " | code " + c.code : "");
  byState[key] = (byState[key] || 0) + 1;
}

const chips = [];
for (const c of document.querySelectorAll(".avail-swarm")) {
  if (!vis(c)) continue;
  const cs = getComputedStyle(c);
  const dot = c.querySelector(".avail-swarm-dot");
  const strip = c.closest(".reach-body")?.querySelector(".reach-strip");
  chips.push({
    row: rowOf(c), health: c.dataset.health, text: c.textContent.trim(),
    border: cs.borderTopWidth + " " + cs.borderTopStyle + " " + cs.borderTopColor,
    bg: cs.backgroundColor, dot: dot ? getComputedStyle(dot).backgroundColor : null,
    gapToStrip: strip ? Math.round(c.getBoundingClientRect().left - strip.getBoundingClientRect().right) : null,
    stripBg: strip ? getComputedStyle(strip).backgroundColor : null,
  });
}
return JSON.stringify({cellStates: byState, chips,
  badges: [...document.querySelectorAll(".run-row .run-badge")].map(b => b.dataset.state),
  scrollHeight: document.documentElement.scrollHeight}, null, 1);
