# Torpeek → HUD rework — handoff

Seven components, all accepted. Each folder holds a patch, a design verified
against torpeek's real classes, and its own readme with the reasoning and the
cost of every decision. This file is the order of work and the list of things
that are **not** stylesheet edits.

Nothing here reaches the repo by itself. Torpeek is synced, read-only source in
this project and the next `/design-sync` overwrites anything written into it.
The repo is the source of truth: fold these in there and a re-sync brings them
back down. Until then the design system's own cards keep showing current code,
which is correct — they read the same stylesheets.

## Apply in this order

| # | patch | folder |
|---|---|---|
| 1 | **Accordion — the mark and the scale** | `accordion-scale/` |
| 2 | **FramePanel — HUD type A** | `framepanel-hud-a/` |
| 3 | **CompareDialog — HUD type A** | `compare-hud-a/` |
| 4 | **FileList — direction C** | `filelist-c/` |
| 5 | **FileDetail — direction A** | `filedetail-plate/` |
| 6 | **RunTable — A1** | `runtable-a1/` |
| 7 | **RunDetail — B2** | `rundetail-b2/` |

The order is not arbitrary:

- **1 first.** It owns `.disclosure-mark` in `base.css` — one chevron for all
  three depths — and the open-state rail as a function of
  `data-accordion-level`. Later patches assume both and draw neither.
- **3 needs 2.** The compare dialog's close cross reuses `.lightbox-close`
  from `framepanel.css`. Alone, patch 3 leaves a round-cornered × on a
  chamfered panel.
- **4 before 5 and 7.** `filelist-c/` owns every `.picker-*` rule. Three
  patches originally touched that file; its readme carries the merge table, and
  the superseded block has already been removed from `filedetail-plate/` with a
  pointer left in its place.

## What goes into which file

| target | from |
|---|---|
| `base.css` | 1 — `.disclosure-mark` |
| `tokens.css` | 1, 2, 4, 6 — the new tokens below |
| `framepanel.css` | 2 — the panel; **5** — the frame grid, the reach strip, the swarm chip |
| `compare.css` | 3 |
| `filelist.css` | 4 — all `.picker-*`; **5** — the slot, the metadata header, the specs, the tracks, the regen row |
| `table.css` | 6 |
| `detail.css` | 7 |

Two files take rules from two patches, and that is torpeek's own area split
rather than a mistake: `framepanel.css` is "seeing the frames a run captured"
and `filelist.css` is "picking which files to capture from", while
`<file-detail>` does both.

### New tokens, all in `tokens.css`, declared once

    --highlight    #E8FF52   the gradient's far end, a filled control's hover,
                             and the Metadata label. Not a fourth semantic.
    --rule-lit     rgba(34,224,232,.22)   the run table's lit row separator.
                             --rule itself is untouched.
    --plate-ink    #06090A   ink on a filled accent strip.
    --edge-gradient, --cut, --cut-in, --frame-glow, --scanlines
                             the type A panel edge; shared by 2 and 3.
    --data-grid, --data-grid-size, --hatch
                             the parameter ground and the empty-cell ground.

Every patch declares the ones it needs so it can be judged standalone. Keep one
copy when folding them in.

## Three edits to make in every patch as you fold it in

1. **Drop the doubled selectors** (`.x.x`). This project's preview host injects
   the design system's stylesheets *after* any sheet a page links, so the file
   being patched lands in `<head>` twice and a single class silently loses.
   Inside the real stylesheet the rules replace their counterparts and single
   classes are correct. (This bit once: in `rundetail-b2/` block 3 the chevron
   appeared while the rail and the radius stayed, because only the competing
   rules lost.)
2. **Drop the webfont `@import`, and do not replace it with anything.**
   `tokens.css` states torpeek's reason for having no network font — headless
   on a seedbox behind somebody's proxy, where `fonts.googleapis.com` is the
   one part of the UI that fails. Both families now ship as local `woff2`
   subsets in the binary (TOR-225), so a patch needs no font machinery at all:
   `var(--sans)` is Chakra Petch and `var(--mono)` is Share Tech Mono already.
   Two things that patch CSS gets wrong and must be corrected as you fold it
   in:
   - **Never write the literal `'Share Tech Mono'` in the served stylesheet.**
     That family is released `with Reserved Font Name 'Share'`, and torpeek
     ships a subset, which is a Modified Version, so OFL clause 3 forbids the
     name. The served face is called **Torpeek Tech Mono**; reach it through
     `var(--mono)` and the question does not arise. (`"Chakra Petch"` written
     out is fine — that family reserves nothing. See `docs/licensing.md`.)
   - **The mono has one weight.** Share Tech Mono ships only a 400 cut, so a
     `font-weight` above 400 on anything mono gets a synthesised bold rather
     than a face. `internal/web`'s weight guard fails on it. No patch here asks
     for one, so this is only a hazard when adapting a rule by hand.
3. **Keep one copy of each token.**

## Not stylesheet edits

### Markup

- **`compare.css`'s dialog** gains one line: `<span class="compare-plate"
  aria-hidden="true"></span>` as the **last child**. Type A is two nested
  layers and `.compare` has no spare inset element; the no-markup gradient
  border loses its hairline on a chamfer, which is the corner the type is named
  after.
- **`DETAIL` in `run-detail.js`** — one reorder: `<file-list>` and
  `.torrent-summary` above the `.run-again` section. The patch also does it
  with `order`, but that moves only what the eye sees: DOM order would still
  put **Top up** before the files for a keyboard and a screen reader.
- **`.torrent-send` moves** into `.run-detail-header-actions`, making the
  pinned group Cancel · Send · Save. `.torrent-note` stays below on its own.
- **`.run-again` gains a disclosure**: `.run-again-toggle` (button) plus
  `.run-again-body` (region), wired to the shared `Accordion`, which already
  writes `aria-expanded`, `region.hidden` and `data-expanded` in one place.
- **`.run-ledger`** — the `<dl>` of figures inside that body.

### JS

- **`syncDetail()`** writes `.run-again-teaser` — `top up 384.0 MB` — into the
  toggle. Without it a settled run's only action is hidden behind a row that
  does not say it is there.
- **`file-list.js`** writes `.picker-total` (the strip's figure; the same
  arithmetic that fills `.picker-armed`) and adds the per-tick unit to the
  list's title: `… tick a file to start it · each tick takes 8 frames`. **That
  title line is what makes direction C legal** — the rule is that a tick's
  price sits where the box that spends it is, and the per-row figure is hidden.
  Without the unit in the title, put `.picker-cost` back (one deleted line).
- **`syncRow()`** — optional. The run table marks the live row with
  `:has(.run-badge[data-state="running"])`. If `:has()` is not acceptable for
  the browsers torpeek targets, write `data-state` on `.run-row` beside the
  badge it already sets and the selectors become `[data-state="running"]`.

### Docs and tests

- **`Accordion.prompt.md`'s level table**: level 2's rail is now **none**. The
  scale reads 3px → none → none.
- **The Go test** that parses the open-disclosure rules out of the served
  stylesheets: its expected widths have to move with that table. It asserts the
  rails thin with the depth, which still holds — but the middle figure changes.
  Do not land patch 1 without this, or the build goes red on a design decision,
  which is the worst way to find out about one.

### Renames

- `.lightbox-marks` → **`.lightbox-plate`**. It used to carry the bracket
  corners the dialog's pseudo-elements could not reach; under type A it carries
  the panel. Three call sites: `index.html`, the part lookup in
  `frame-panel.js`, `FramePanel.html`. The compare dialog's new span is already
  named `-plate`, so both panels end up carrying the same part under the same
  name.

## Two invented patterns

The kit had no pattern for either, so these are new rather than borrowed. If a
second one appears in torpeek, copy these.

- **The select** (`compare-hud-a/`): hard corners, `--edge` at rest, and the
  chevron drawn as two background gradients so `appearance: none` can take the
  native arrow away.
- **The checkbox** (`filelist-c/`): chamfered 4px, `appearance: none`, and the
  tick as a **background** SVG — an `<input>` is a replaced element,
  pseudo-elements on one are not guaranteed, and the first draft rendered a
  blank cyan box.

## Still open, and not fixable here

The design-system check reports eight export collisions in `modules/*.js` and
`components/**/*.jsx`, which are read-only in this project. Two fixes: drop the
named exports from `modules/*.js` (the `components/` wrappers import them for
the side effect and never use the names) or exclude `modules/` from indexing —
it is a support folder, not components; and for `setServices` × 5, rename per
module or move it to one `modules/services.js` the others re-export.

Consequence while they stand: the bundle resolves `FramePanel` to the
custom-element class from `modules/frame-panel.js` and the React wrapper loses.
Which one survives is undefined and can flip on the next sync, so nothing
should depend on `window.TorpeekUi_*.FramePanel`. The accepted design mounts the
`<frame-panel>` tag instead.

The check's `.lightbox` "theme scope" note is a false positive: `--lb-view-w` /
`--lb-view-h` are local layout vars `layout()` writes at runtime, not theme
tokens.

## Explorations kept as the record

`filedetail-variants/`, `runtable-variants/`, `runtable-a-pair/`,
`rundetail-variants/`, `rundetail-bd/`, `filelist-variants/` — the compared
directions, with the chosen one marked. `cyberpunk-skin/` is the first
token-level probe, superseded by the seven patches but still the clearest
statement of the palette and type mapping.
