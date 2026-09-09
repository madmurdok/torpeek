# FileDetail → HUD direction A ("plate headers") — accepted

Chosen out of the four directions in `templates/filedetail-variants/`, which
stay in the project as the record of what was compared.

## Files

- `filedetail-plate.css` — the rework, split into three blocks by the repo
  file each one belongs to (see the header comment).
- `FileDetailPlate.dc.html` — the accepted design on torpeek's real markup and
  real class names.
- `ds-base.js` — loads torpeek's stylesheets + bundle for the preview.

## Why the mock is static, unlike the frame panel's

`<frame-panel>` could be driven live from a design; `<file-detail>` cannot.
`mount(entry, index, row)` takes a bundle of live elements `<file-list>` built,
and the element is two-stage: `build()` replaces whatever is inside it with an
empty hidden div the moment it upgrades. The first draft of the mock **did**
wrap the markup in `<file-detail>` and the element wiped it on load — so the
tag is deliberately absent here and this file is a picture of the mounted
state, class for class.

## Landing it in the repo

Three things to drop while folding it in, all local to this project and all
flagged in the CSS header: the doubled selectors, the webfont `@import`, and
the `--highlight` declaration if the frame panel's patch landed first (both
patches introduce it; it belongs in `tokens.css` once).

## The scope decision A forces

A carries hierarchy on filled plates, and the topmost plate is the file's
name — which since TOR-182 **is the row**, not a line inside the slot. So
accepting A commits a change to FileList's `.picker-file` too. That block is
separated at the end of the CSS and can be taken or left on its own; without
it the detail keeps its own Metadata plate and the row stays a hover strip.

## Two corrections made after the first render

- **The row's radius is gone.** `filelist.css` gives every row `.3rem`, right
  for a soft list and wrong here: the kit's radius is 0, and the only
  softening it allows is a chamfer on a panel edge or a control.
- **The tick is 18px square**, up from the bare-checkbox size it had. Not 44 —
  the kit's 44 minimum is a *hit target*, and the hit target is already the
  whole row (the input sits in a `<label for>` spanning it). Growing the box
  to 44 would let the smallest control set a dense list's rhythm.

## What did NOT change, and is not a style variable

The four cell states stay spent unevenly: `exact` unmarked, `shifted` a plain
thumbnail plus one warn foot, `failed` the only bordered state and the only one
with text inside, `pending` the quietest. A border in this grid means *nothing
was captured here* and nothing else. Captions stay timecodes, never frame
indices. The swarm chip keeps a semantic colour and its own box — it is a
torrent-wide figure and must never look like a fill on this file's axis.

One kit rule is deliberately not followed: HUD asks for 16:10 media, and these
stay **16/9**, the source's own ratio. 16:10 would crop real frames.

## Known-good next candidates

`CompareDialog` (type A across two frames) or `RunTable` (type C, stepped tab).
