# RunDetail → HUD direction B2 — accepted

The ledger direction, revised: file list first, the run behind a collapsed
disclosure, the ceiling caveat moved above the arithmetic. Fifth accepted
patch; shared folding rules are in `templates/readme.md`.

## Files

- `rundetail-b2.css` — the rework, in three blocks by target file:
  `detail.css` (the panel, the ledger) and `filelist.css` (the affordance and
  the tick). `--highlight` goes to `tokens.css`.
- `RunDetailB2.dc.html` — the design on torpeek's real classes, inside a
  one-row `.run-table` (without that ancestor the detail has neither its
  ground nor its rail — `detail.css`'s cell rule requires `.run-table`).
- `ds-base.js` — loads torpeek's stylesheets + bundle for the preview.

`templates/rundetail-variants/` keeps the four compared directions;
`templates/rundetail-bd/` keeps the B2/D2 revision pair.

## Most of this direction is not CSS

Three of the four changes need markup or a line of JS. Pretending otherwise
would hand the repo a patch that silently does half the job.

**Files first** wants one line moved in `run-detail.js`'s own `DETAIL` string
— the `<file-list>` above the `.run-again` section. The CSS-only route is
written in the patch (`display: flex` plus `order` on the children) and it
works, but it reorders only what the eye sees: DOM order still puts the offer
first, so a keyboard reaches **Top up** before the file it is about and a
screen reader reads the old order. Prefer the reorder; the CSS is the fallback
if the string is frozen.

**The run behind a disclosure** needs a toggle and a region — the same shape
the file's Metadata already has, wired to the same shared `Accordion`, which
already writes `aria-expanded`, `region.hidden` and
`summary.dataset.expanded` in one place.

**The collapsed summary must carry the ceiling figure.** `top up 384.0 MB`
lives in the toggle itself, or a settled run's only action is hidden behind a
row that does not say it is there. That is a new element for `syncDetail()` to
write, beside the figures it already puts in `.run-again-cost`.

## The correction that matters most

The first draft put the ceiling sentence last, in small text, under the
ledger. That is the one thing this component's rules forbid: the figure is a
ceiling sized to finish in one press, **not** an estimate of what it will
cost, and a ledger showing the number first and the caveat last reads as a
price. It is now amber, full size, on its own line, **above** the arithmetic
(`order: -1` on `.run-again-cost`).

## Send to my client moves into the header group

It was never beside `Save .torrent` in torpeek — `detail.css` keeps two
separate blocks, `.run-detail-header-actions` (Cancel and Save, a pinned group
in fixed order) and `.torrent-actions` (the Send button plus its note). The
sketches grouped it by meaning; the real classes put it a block lower.

Moved, on request. That is **a line moved in `DETAIL`**, not a CSS trick: the
button has a different parent, so `order` cannot reach it. The group becomes
**Cancel · Send · Save** — the two things you can do *with* the `.torrent` end
up adjacent, and Cancel keeps the position it had.

`.torrent-note` stays below, alone. It is a status sentence rather than a
control, and it is the only confirmation there can be: nothing on this page can
watch a torrent client pick a file up.

**Hidden with `display: none`, not `visibility`** — and the difference from
Cancel standing right next to it is what makes that safe. Cancel toggles at
runtime (a run stops being cancellable while you are looking at it), so
`[data-idle]` keeps its box and Save cannot slide sideways under the cursor. A
missing watch directory is fixed for the life of the page: the group reflows
once, before anyone has looked at it, and never again. Reserving a permanent
gap for a button that can never appear would be the worse of the two.

## The summary becomes the file list's caption

`Tears of Steel (2012) 1080p · 4 file(s), 3 video · 1.5 GB` was a line adrift
in the middle of the block. It says what the torrent *is* — release title, how
many files, how many of them video, the size — which is a heading for the list
of those files and nothing else. So it now sits directly above them, set as a
caption (mono, small, wide-tracked, hard against the list).

Done with `order`, and the mock's DOM order matches, so a keyboard and a screen
reader get the caption immediately before the list it captions. In `DETAIL`
this is the same single reorder that puts the files first.

## The sent-confirmation line

`sent — your client should pick it up from the watch directory` is gone from
the design, but **not deleted** — it is hidden while empty
(`.torrent-note:empty`), the same device `.run-again-line` and its siblings
already carry.

The distinction matters: that sentence is not standing text. `syncDetail()`
writes it only after a Send, and it is the only confirmation this page can
give, because nothing here can watch a torrent client pick a file up. It
looked like furniture because the card always displays it. Empty-hidden, it
costs nothing and still answers "did that work?" at the one moment anyone
asks.

If it should be gone even then, the confirmation has to move into the button —
label swapped to `sent` for a beat — and that is a change in `run-detail.js`,
not in the stylesheet. Say the word.

## A trap this patch nearly walked into

Collapse in torpeek is the `hidden` attribute **and only that**: no rule in any
of its stylesheets sets `display` on a disclosure region, because a class
selector declaring `display` beats the UA's own `[hidden] { display: none }` at
equal specificity, and the region would then never leave the screen while every
state flag said it had. One file has paid for that six times.

This patch adds a region of its own — `.run-again-body` — and the first draft
gave it a bare `display: flex`, which would have been the seventh. It is now
`.run-again-body:not([hidden])`, so the rule simply does not match while the
region is hidden.

## An open decision — two patches disagree

Both this patch and the accepted FileDetail one touch `.picker-file`, and they
do not agree about what an **open file row** looks like:

- `filedetail-plate/` makes it a **filled accent plate** (solid cyan, ink in
  the void).
- this patch marks it with the **chevron and underline only**, having taken
  the rail off (see the section above).

Mechanically they merge — this patch's block 3 only adds a chevron, an
underline and the tick, and removes a rail. Visually they cannot both stand.
Recommendation: keep this patch's reading and drop the filled plate, so the
accent stays with the table row and the detail rail, and nesting reads quieter
as it goes deeper. That is one line in the FileDetail patch, and it is yours to
approve — the plate is what you signed off on earlier.

## Colour moves, and why

**The brackets are gone, and it is the rail they lost to.** torpeek draws two
diagonally — top-left and bottom-right, HUD type A's own geometry — and an
earlier draft only restyled them (3px `--highlight` instead of 2px `--accent`)
to get them off the accent, which the rail needs. But the top-left bracket
sits a few pixels from that rail, and at 3px the two read as one bent neon
shape rather than as a corner and an edge. A bracket that merges with its
neighbour has stopped being a bracket.

Nothing is lost: the detail is already told apart by its own ground and by the
accent rail continuing down from the open row above it. The frame was a third
statement of the same fact — and dropping it settles the three-accent-marks
problem outright. The rail keeps the accent alone; the badge keeps
`table.css`'s state palette.

**Top up** is the block's one filled control and it is filled with amber, not
the accent: the accent is the rail's, and spending traffic is a decision that
wants attention. **Retry** stays outline — it raises nothing and must not read
as the same weight.

## The open file row loses its rail — and that settles the open decision

`filelist.css` marks an open file with `inset 2px 0 0 var(--accent)`, which
lands immediately left of the chevron this patch adds: two marks, touching,
saying the one thing. The chevron is the better of the two — it says which way
the row will go, not only that it went — so the rail comes off, and
`.picker-file`'s `.3rem` radius goes with it (the kit's radius is 0; its only
softening is a chamfer on a panel edge or a control).

That answers the question the first draft of this readme left open. Three
accent weights for "where you are" — tinted row plus rail in the table, a
solid plate on the file, a rail again in the detail — was too many. With the
file row marked by its chevron and underline instead, the **accent belongs to
the table row and the detail rail only**, and depth reads quieter as it goes
in, not louder. When merging with `filedetail-plate/`, prefer this: drop the
filled cyan plate on the open file row.

## The tick is the kit's second invented pattern

Chamfering a checkbox needs `appearance: none`, which means drawing the mark
ourselves — `clip-path` on a native checkbox clips each engine's own rendering
differently. Same situation as CompareDialog's select: HUD has no pattern, so
this is new. A settled run's ticks are disabled and dim only lightly (.7), so
they read as "these were the files chosen" rather than as dead controls.

## What did NOT change

No second title line inside the detail — the row above carries the name, and
TOR-182 removed the same duplicate one level down. `Cancel` keeps
`visibility: hidden` via `[data-idle]`; replacing it with `hidden` would let
Save .torrent slide into the gap the moment a run stops being cancellable. No
confirmation step on Top up: the figure is read before the press, and this
page has no confirmation dialogs anywhere.
