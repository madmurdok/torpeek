// TOR-256 (kept by TOR-265): computed-style + placement census of every element under ARG.root.
// Runs inside an async function with ARG bound (see render.py).
const PROPS = [
  "display", "position", "visibility", "opacity",
  "color", "background-color", "background-image", "background-size",
  "border-top-width", "border-right-width", "border-bottom-width", "border-left-width",
  "border-top-style", "border-right-style", "border-bottom-style", "border-left-style",
  "border-top-color", "border-right-color", "border-bottom-color", "border-left-color",
  "border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius",
  "box-shadow", "outline-style", "outline-width", "outline-color", "outline-offset",
  "clip-path", "filter", "text-shadow", "text-decoration-line", "text-decoration-color",
  "font-family", "font-size", "font-weight", "font-style", "letter-spacing", "text-transform", "line-height",
  "text-align", "white-space",
  "padding-top", "padding-right", "padding-bottom", "padding-left",
  "margin-top", "margin-right", "margin-bottom", "margin-left",
  "gap", "row-gap", "column-gap", "flex-direction", "align-items", "justify-content", "order",
  "transform", "cursor", "fill", "stroke", "accent-color", "appearance",
  "grid-template-columns",
];
const ATTRS = ["data-state", "data-health", "data-expanded", "data-live", "data-arm", "data-tick",
  "data-video", "data-detail", "data-parked", "data-armed", "data-absent", "data-known", "data-zoom",
  "data-gap", "data-idle", "aria-expanded", "type", "role"];

const ctxRoot = document.querySelector(ARG.ctxRoot || ARG.root);
const roots = [...document.querySelectorAll(ARG.root)];
if (!roots.length) return { error: "no root " + ARG.root, els: [] };

const STATE_ATTRS = ["data-state", "data-health", "data-live", "data-arm", "data-parked", "data-armed", "data-known", "data-gap", "data-zoom"];
function key(el) { return clsKey(el); }
function sattrs(el) {
  let k = STATE_ATTRS.filter(a => el.hasAttribute(a)).map(a => `[${a}=${el.getAttribute(a)}]`).join("");
  if (el.tagName === "INPUT") k += (el.checked ? ":checked" : "") + (el.disabled ? ":disabled" : "");
  return k;
}
function allAttrs(el) {
  const o = {};
  for (const a of el.attributes) if (a.name.startsWith("data-") || a.name.startsWith("aria-") || ["type", "role", "hidden", "disabled", "tabindex"].includes(a.name)) o[a.name] = a.value;
  return o;
}
function clsKey(el) {
  const cls = [...el.classList].sort().join(".");
  return el.tagName.toLowerCase() + (cls ? "." + cls : "");
}
// Context: the state-bearing ancestors that decide which rules apply.
function context(el) {
  const parts = [];
  const row = el.closest(".run-row");
  if (row) {
    const b = row.querySelector(".run-badge");
    parts.push("row:" + (b ? b.dataset.state : "?") + (row.dataset.expanded === "true" ? "+open" : ""));
  }
  const item = el.closest(".picker-item");
  if (item) { const op = item.querySelector(".picker-open"); parts.push("item:" + ["video", "tick", "detail"].map(a => item.dataset[a] || "-").join("/") + "/" + (op && op.getAttribute("aria-expanded") === "true" ? "open" : "-")); }
  const picker = el.closest(".picker");
  if (picker && picker.dataset.parked) parts.push("parked:" + picker.dataset.parked);
  const thumb = el.closest(".thumb");
  if (thumb) parts.push("thumb:" + [...thumb.classList].filter(c => c !== "thumb").join("."));
  const arm = el.closest(".compare-arm");
  if (arm) parts.push("arm-live:" + arm.dataset.live);
  const chip = el.closest(".avail-swarm");
  if (chip) parts.push("health:" + chip.dataset.health);
  const ra = el.closest(".run-again");
  if (ra) { const t = ra.querySelector(".run-again-toggle"); parts.push("run-again:" + (t ? t.getAttribute("aria-expanded") : "?")); }
  const meta = el.closest(".meta");
  if (meta) { const t = meta.querySelector(".meta-toggle"); parts.push("meta:" + (t ? t.getAttribute("aria-expanded") : "?")); }
  return parts.join(" ");
}
function props(cs) {
  const o = {};
  for (const p of PROPS) o[p] = cs.getPropertyValue(p);
  return o;
}
function visible(el) {
  const r = el.getBoundingClientRect();
  const cs = getComputedStyle(el);
  return !(cs.display === "none" || (r.width === 0 && r.height === 0 && cs.position !== "absolute")) && !el.closest("[hidden]");
}
const out = [];
let n = 0;
for (const root of roots) {
  const all = [root, ...root.querySelectorAll("*")];
  for (const el of all) {
    if (["SCRIPT", "STYLE", "TEMPLATE", "OPTION", "BR"].includes(el.tagName)) continue;
    const cs = getComputedStyle(el);
    const r = el.getBoundingClientRect();
    const parent = el.parentElement;
    const sibs = parent ? [...parent.children].filter(c => !["SCRIPT", "STYLE", "TEMPLATE"].includes(c.tagName)) : [];
    const chain = [];
    for (let p = el.parentElement; p && p !== document.body && chain.length < 8; p = p.parentElement) {
      chain.push(clsKey(p));
      if (ctxRoot && p === ctxRoot) break;
    }
    const txt = [...el.childNodes].filter(c => c.nodeType === 3).map(c => c.textContent).join("").trim().replace(/\s+/g, " ").slice(0, 60);
    const rec = {
      i: n++, key: key(el), cls: clsKey(el), sattrs: sattrs(el), attrs: allAttrs(el), ctx: context(el), text: txt,
      parent: parent ? clsKey(parent) : null, chain,
      sibIndex: sibs.indexOf(el), sibKeys: sibs.map(clsKey),
      w: Math.round(r.width * 10) / 10, h: Math.round(r.height * 10) / 10,
      x: Math.round(r.left), y: Math.round(r.top + scrollY),
      visible: visible(el), empty: el.children.length === 0 && !txt,
      p: props(cs),
    };
    for (const pe of ["::before", "::after", "::marker", "::placeholder"]) {
      if (pe === "::marker" && cs.display !== "list-item") continue;
      if (pe === "::placeholder" && el.tagName !== "INPUT") continue;
      const ps = getComputedStyle(el, pe);
      const content = ps.getPropertyValue("content");
      if ((pe === "::before" || pe === "::after") && (content === "none" || content === "normal")) continue;
      rec[pe] = Object.assign({ content, width: ps.width, height: ps.height, top: ps.top, left: ps.left, right: ps.right, bottom: ps.bottom, inset: ps.inset, "mask-image": ps.getPropertyValue("mask-image") }, props(ps));
    }
    out.push(rec);
  }
}
return { url: location.href, root: ARG.root, state: ARG.state || null, count: out.length, els: out };
