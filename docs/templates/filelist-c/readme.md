# FileList → HUD direction C — accepted

The cost strip, with one correction that makes it defensible. Sixth accepted
patch; shared folding rules are in `templates/readme.md`.

## Files

- `filelist-c.css` — the rework. All of it goes into `filelist.css`;
  `--highlight` belongs in `tokens.css`.
- `FileListC.dc.html` — the design on torpeek's real classes: a parked list
  with `Select all` armed, and a settled one.
- `ds-base.js` — loads torpeek's stylesheets + bundle for the preview.

`templates/filelist-variants/` keeps the four compared directions.

## It supersedes the `.picker-*` rules in two earlier patches

Three accepted patches touch `filelist.css`, and they must not be pasted in
sequence:

| patch | its `.picker-*` block | status |
|---|---|---|
| `filedetail-plate/` | open row as a filled accent plate | **dropped** |
| `rundetail-b2/` | chevron, tick, alignment, no rail | **kept**, restated here |
| this one | head as a cost strip, rows shortened | new |

The FileDetail patch's other blocks — the slot, the metadata plate, the specs,
the grid, the reach strip — are untouched and still apply.

**The open-row question is settled**, the way `rundetail-b2/`'s readme
recommended: an open file is marked by its chevron and its underline, not by a
filled cyan plate and not by a rail. The accent then belongs to the table row
and the detail rail only, so nesting reads quieter as it goes in rather than
louder.

## Why C is defensible — and it is not the argument I first made

I objected that the rule requires a tick's price to sit where the box that
spends it is, so nobody ticks something expensive without having read the cost.
Reading `filelist.css` and the component's own notes changes that:

`-n` is frames **per video file**, so every tickable row's figure is *the same
number* — `8 frames`, repeated once per row, differing never. What differs
between a 4.2 GB 2160p and a 256 MB 480p is **traffic**, which this figure does
not report and never did. A column of identical numbers is not a price at the
point of spending; it is one sentence printed N times.

**So the strip has to state the unit, not only the total** — and that is the one
content change this direction needs in `file-list.js`: the title reads
`… tick a file to start it · each tick takes 8 frames`, so the cost of one
gesture is on screen for every row at once. **Without that line the patch does
break the rule** and the per-row figure has to come back — which is one deleted
line here, since `.picker-cost` is hidden rather than removed and `syncFileRow()`
keeps writing it.

## The head becomes the strip — with one new element after all

`.picker-head` already holds three of the four things a cost strip needs: the
title, the armed sentence and `Select all`. The fourth is the **figure**, and
without it this is a tinted head rather than a cost strip — the first build of
this patch dropped it to keep the markup untouched, which quietly removed the
thing that made direction C itself.

So `.picker-total` is the direction's second new element (the first is the
per-tick unit in the title): one number, set as the kit's metric, said once for
the whole list. `file-list.js` already computes it — the same arithmetic that
fills `.picker-armed` — so this is a write, not a calculation. It is glowed,
which is inside the kit's rule rather than an exception to it: one layer, on a
neon colour, on a figure. Amber, because the number is what a press would
spend. `:empty` keeps it out of a settled list, which spends nothing.

The band itself is full-bleed inside the panel, with its own ground and a rule
under it, tinted `--warn-dim` when the list is parked so "this wants something
from you" is legible before any text is read.

`Select all` armed now **fills** with `--warn` instead of only colouring its
border. That is still one colour carrier out of three (the label names the
total, the sentence states the arithmetic, the fill is the colour), and the
most expensive click on the page has earned the weight.

## One place the kit is deliberately not followed

`.picker-title` stays prose. It carries the `stop` verdict's single on-screen
sentence — a hover title cannot be read on a touch screen — and now the per-tick
unit as well. The kit's LABEL setting is 11px caps at `.28em`; a 90-character
sentence in that setting is unreadable.

## What is not a variable, and stayed

A non-video file has **no checkbox** — an em dash sits where it would be, at
the same width so the name column stays a column — and the reason is in the
row's `title`. Three carriers, one of them a colour. The server validates a
tick against the video list, and offering one it would refuse is a control that
lies.

The page's **one disabled ticked box** is the `empty` verdict: an earlier pass
took this file's frames, so there is nothing to stop and nothing yet to clear.
It dims only lightly (.7) so it reads as "this was taken" rather than as a dead
control.

`Clear frames` keeps `--bad`, keeps its figure in the label, and never turns
cyan on hover — the accent means "live, or where you are", and a destructive
control is neither. It also declares no `display`, deliberately, so app.js's
`hidden` can never lose to it.

The five verdicts behind an un-tick have no styling at all: four of the six row
states are the same live checkbox, and the sentence in the row's `title` is the
mechanism. That is the component's hardest decision and it is not ours to
restyle.
