# FramePanel → HUD popup type A — accepted

Status: **accepted as the reworked design** for torpeek's frame viewer.
Verified against the real `<frame-panel>` from `_ds_bundle.js`, not a mockup:
open, click-to-100%, arrow pan and Escape all exercised.

## Files

- `framepanel-hud-a.css` — the rework. Replaces `framepanel.css`'s appearance
  rules; the layout arithmetic (`--lb-pad`/`--lb-bar`/`--lb-keys`/`--lb-gap`
  and `.lightbox-view`'s `max-*` math) is untouched and still owns sizing.
- `FramePanelHudA.dc.html` — the live proof, and the reference for what
  "correct" looks like.
- `ds-base.js` — loads torpeek's stylesheets + bundle for the preview.

## Landing it in the repo

The rework cannot be applied here: torpeek is synced, read-only source in this
project, and the next `/design-sync` overwrites anything written into it. Fold
`framepanel-hud-a.css` into `framepanel.css` in the repo instead — the repo is
the source of truth, so a re-sync restores this project from it, never the
other way round.

Drop two things while folding it in (both flagged in the CSS header):

1. **The doubled selectors** (`.lightbox.lightbox`). Not design — this
   project's preview host injects the design system's stylesheets *after* any
   sheet a page links, so `framepanel.css` lands in `<head>` twice, once either
   side of the rework, and at equal specificity the later copy silently wins.
   Inside `framepanel.css` these rules replace their counterparts outright and
   single classes are correct.
2. **The webfont `@import`.** `tokens.css` gives torpeek's reason for having no
   webfont — headless on a seedbox behind somebody's proxy, where a fetch from
   `fonts.googleapis.com` is the one part of the UI that fails — and that
   reason still holds. Type A needs Chakra Petch and Share Tech Mono as local
   `woff2`: torpeek's first binary assets, and its own decision to take.

## What changed in the design

Three corner brackets and the chamfer stroke are gone; type A's edge *is* the
frame, and brackets over a gradient hairline read as a second frame. In their
place: the top-left and bottom-right corners chamfered at 26px, a 2px gradient
hairline (`--accent` → `--ok` → `--highlight`, 115deg), a scanline wash, and
the glow carried by `filter: drop-shadow` because `clip-path` clips a
`box-shadow` away. `tokens.css` already had that argument written down — it
ships `--glow` and `--stroke-glow` for exactly this reason.

New token: `--highlight: #E8FF52`, the gradient's far end and the hover state
of a filled control. Not a fourth semantic colour.

## The one structural note

Type A is two nested elements — a gradient layer and a solid panel 2px
smaller. `<dialog class="lightbox">` has no such wrapper, so the dialog became
the gradient layer and `.lightbox-marks` became the solid plate at
`inset: 2px`, behind the content. That span used to carry the two bracket
corners the dialog's own pseudo-elements could not reach; its old job left with
the brackets and its shape fit the new one exactly, so **no markup changed**.

Rename it `.lightbox-plate` in the repo — `marks` no longer describes it, and
`index.html`, `frame-panel.js`'s part lookup and `FramePanel.html`'s card all
name it in one place each.

`--lb-pad` rises .65rem → 1.15rem because the chamfers eat into the label
strips. Safe by construction: `.lightbox-view`'s `max-height` subtracts the
tokens and `app.js` reads the resolved box back off the element, so the
arithmetic follows the token rather than holding a copy of it.

## Known-good next candidates

- `CompareDialog` — type A across two frames side by side.
- `RunTable` — type C (stepped tab header, data grid) is the closer fit.
