// FramePanelHudA's card shows its panel closed; open it through the element's
// own open(), as the card's button does. The frame is a data: URI so the
// render needs no network for it (the origins do not depend on the picture).
const sleep = (ms) => new Promise(r => setTimeout(r, ms));
for (let k = 0; k < 40 && !customElements.get("frame-panel"); k++) await sleep(250);
const el = document.querySelector("frame-panel");
if (!el || typeof el.open !== "function") return "frame-panel not upgraded";
el.open("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' width='1600' height='900'><rect width='1600' height='900' fill='%23334'/></svg>", "forest.mkv at 00:07:00");
await sleep(2000);
const d = document.querySelector("dialog.lightbox");
return { open: d.open, zoom: d.dataset.zoom };
