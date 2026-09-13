// Counts every element on the page painting --accent or --accent-dim, by
// kind and painted area. Written for TOR-238's accent census, which counted
// two builds against each other under one rule. That rule still lives in
// tokens.css's own --accent comment, but 1.6.2 reversed four of TOR-238's
// own verdicts under it: Regenerate and Compare (TOR-250), Take frames (TOR-251)
// and the ticked checkbox (TOR-252) are back on the accent as the accepted
// design's colour, outside the four-object budget that still caps STATE
// marks alone (where you are, what is live). This script still answers "what
// paints the accent right now, and how much" against current code - it is
// not itself an ongoing census, and a count above four is not by itself a
// violation unless what is newly accented says "live" or "where you are".
//
// An element is an ACCENT OBJECT when it paints --accent (#22E0E8) or
// --accent-dim (#093A40) as a background, a border, an inset rail, a
// drop/box glow, or as the colour of its OWN text. Painted area counts only
// what is actually painted in the accent:
//   background-color   -> the whole box
//   gradient fill      -> the box times its own --fill (the reach block's rule)
//   border             -> the perimeter times the border width, per side
//   inset box-shadow   -> the rail's own width times the element's height
//   own text           -> the bounding rect of that element's own text nodes
// --accent-dim is counted as an accent OBJECT but its area is reported apart,
// so the two readings can be compared either way.
const ACCENT = "rgb(34, 224, 232)";
const DIM = "rgb(9, 58, 64)";

const has = (s, needle) => typeof s === "string" && s.includes(needle);

function ownTextRect(el) {
  const range = document.createRange();
  let area = 0;
  for (const node of el.childNodes) {
    if (node.nodeType !== 3) continue;
    if (!node.textContent.trim()) continue;
    range.selectNodeContents(node);
    for (const r of range.getClientRects()) area += r.width * r.height;
  }
  return area;
}

function borderArea(cs, w, h) {
  let area = 0;
  const sides = [["Top", w], ["Bottom", w], ["Left", h], ["Right", h]];
  for (const [side, len] of sides) {
    const col = cs["border" + side + "Color"];
    const wid = parseFloat(cs["border" + side + "Width"]) || 0;
    if ((col === ACCENT || col === DIM) && wid > 0) area += len * wid;
  }
  return area;
}

function shadowRail(cs, h) {
  const s = cs.boxShadow || "";
  if (!has(s, ACCENT) && !has(s, DIM)) return 0;
  // "rgb(34, 224, 232) 3px 0px 0px 0px inset" - the rail's width is the third
  // length when spread is 0; take the largest length as its thickness.
  const nums = (s.match(/-?[\d.]+px/g) || []).map(parseFloat).filter(n => n > 0);
  const thickness = nums.length ? Math.max(...nums) : 0;
  return thickness * h;
}

function kindOf(el) {
  const cls = [...el.classList].join(".");
  let key = el.tagName.toLowerCase() + (cls ? "." + cls : "");
  if (el.dataset.expanded) key += "[data-expanded]";
  if (el.dataset.state) key += '[data-state="' + el.dataset.state + '"]';
  if (el.matches("input:checked")) key += ":checked";
  return key;
}

const kinds = new Map();
let total = 0, totalDim = 0;

for (const el of document.querySelectorAll("*")) {
  const rect = el.getBoundingClientRect();
  if (rect.width === 0 || rect.height === 0) continue;
  const cs = getComputedStyle(el);
  const w = rect.width, h = rect.height;

  let area = 0, dimArea = 0, how = [];

  if (cs.backgroundColor === ACCENT) { area += w * h; how.push("fill"); }
  else if (cs.backgroundColor === DIM) { dimArea += w * h; how.push("dim fill"); }

  if (has(cs.backgroundImage, ACCENT)) {
    const fill = parseFloat(el.style.getPropertyValue("--fill"));
    area += w * h * (isNaN(fill) ? 1 : fill);
    how.push("gradient");
  } else if (has(cs.backgroundImage, DIM)) { dimArea += w * h; how.push("dim gradient"); }

  const ba = borderArea(cs, w, h);
  if (ba > 0) {
    const accentBorder = [cs.borderTopColor, cs.borderRightColor, cs.borderBottomColor, cs.borderLeftColor].includes(ACCENT);
    if (accentBorder) { area += ba; how.push("border"); } else { dimArea += ba; how.push("dim border"); }
  }

  const rail = shadowRail(cs, h);
  if (rail > 0) {
    if (has(cs.boxShadow, ACCENT)) { area += rail; how.push("rail/glow"); }
    else { dimArea += rail; how.push("dim rail"); }
  }

  if (cs.color === ACCENT) {
    const t = ownTextRect(el);
    if (t > 0) { area += t; how.push("text"); }
  }

  // An element whose rule NAMES the accent but paints none of it (a reach
  // block at --fill: 0) is still declared, and is counted apart from the ones
  // actually painting - TOR-233 counted the rendered elements, so both are
  // reported rather than one standing in for the other.
  const declared = how.length > 0 ||
    has(cs.backgroundImage, ACCENT) || has(cs.backgroundImage, DIM) ||
    (cs.color === ACCENT && el.textContent.trim() !== "");
  if (!declared) continue;

  const key = kindOf(el);
  if (!kinds.has(key)) kinds.set(key, {kind: key, n: 0, declared: 0, area: 0, dim: 0, how: how.join("+")});
  const k = kinds.get(key);
  k.declared++;
  if (area > 0 || dimArea > 0) { k.n++; if (!k.how) k.how = how.join("+"); }
  k.area += area; k.dim += dimArea;
  total += area; totalDim += dimArea;
}

const list = [...kinds.values()].sort((a, b) => b.area - a.area)
  .map(k => ({kind: k.kind, painted: k.n, declared: k.declared, how: k.how,
              area: Math.round(k.area), dim: Math.round(k.dim),
              pct: total ? +(100 * k.area / total).toFixed(1) : 0}));

return JSON.stringify({
  viewport: [document.documentElement.clientWidth, document.documentElement.clientHeight],
  scrollHeight: document.documentElement.scrollHeight,
  kindCount: list.length,
  paintedElements: list.reduce((s, k) => s + k.painted, 0),
  declaredElements: list.reduce((s, k) => s + k.declared, 0),
  totalArea: Math.round(total),
  totalDimArea: Math.round(totalDim),
  kinds: list,
}, null, 1);
