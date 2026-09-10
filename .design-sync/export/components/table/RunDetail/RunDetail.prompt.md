# RunDetail

What a torrent's expanded row says about **the run**: its badge and name, its
`.torrent`, and - once it has finished, behind a disclosure under the file
list - what finishing it properly would cost.

```jsx
{/* In real use <run-table> hands out the cell and app.js mounts one of these
    in it. Standalone, it renders empty and fills itself from an entry: */}
<RunDetail entry={entry} />
```

## What a design consumer is given, and why

**A FIXED SAMPLE, in the card - and there is no alternative.**

This element writes its own markup. `build()` runs
`this.innerHTML = '<div class="run-detail">' + DETAIL + '</div>'` on connect,
because there is one detail per torrent and `index.html` has never held it. Two
consequences a design has to know:

- **An empty shell shows nothing.** Every line of it is filled from a run
  entry by `syncDetail()`; with nothing bound, it is a blank block.
- **Children written in JSX are destroyed.** That `innerHTML` is the first
  thing the element does. Only `<run-table>`, `<compare-dialog>` and
  `<frame-panel>` keep their markup declarative and can take children.

**A PARENT MOUNTS IT IN REAL USE.** `<run-table>`'s `newRow()` hands out a
colspanned `detailCell` and app.js mounts one of these there; nothing puts a
`<run-detail>` anywhere else. That matters for more than tidiness - see the
next section.

**The sample is a SETTLED run**, so the top-up offer is on screen. That is the
substantial half of this component and it exists only on a row that has
finished. On a live row it is the other way round: no `.run-again` at all, and
Cancel visible instead of `data-idle`.

**And the card shows it OPEN**, which is not its default. The offer is behind a
disclosure (below), and a collapsed card would be a single row - so the sample
is drawn expanded and the closed state is the one to picture.

## The order of the blocks, and why it is markup rather than `order`

Reading down: the header and its pinned group, the run's error, the note a send
leaves, **the caption**, **the files**, **the run's own offer**.

The caption (`.torrent-summary`) says what the torrent *is* - release title, and
for a parked row what it holds - which is a heading for the list of those files
and nothing else, so it sits immediately above them. The offer is about the run
as a whole, and the files are what the row is mostly read for, so it is last.

**Both of those are the MARKUP's order, not an `order` in the stylesheet**, and
that is a rule rather than an implementation detail: `order` moves what the eye
sees and leaves DOM order alone, so a keyboard would reach *Top up* before the
files it is about and the two orders would disagree. Measured in Chrome by
tabbing: Save .torrent, Send to my client, the three files' disclosures, then
the run's toggle. A mock that reorders with `order` is not this component.

## The stylesheets, and where the area split does not match

- **detail.css** draws this component: the header's fixed action order, the
  error line, the caption, the offer's disclosure and its ledger.
  **No corner brackets** - the detail used to draw two, diagonally, and they
  came off: the top-left one sat a few pixels from the cell's accent rail and
  the two read as one bent shape rather than as a corner and an edge. The
  detail is told apart by its own ground and that rail.
- **table.css** draws two things inside it. `.run-badge` and all nine of its
  `[data-state]` colours are the TABLE's file, and this header wears the same
  badge; and `.run-table` itself is what the detail is mounted in.
- **detail.css's own `.run-table .run-detail-cell`** is the reverse case: a
  rule about a cell `<run-table>` builds, living in the detail's file, with the
  table's class *required* in the selector (`.run-table td` sets the shared
  padding at (0,1,1), so a bare `.run-detail-cell` would lose to it).

**So this component cannot be drawn standalone and look right.** Its ground -
one rung up from the page - and the accent rail continuing from the open row
above it both come from `.run-detail-cell`'s own rule, so a `<run-detail>`
that is not inside one floats on the page ground with no rail.

That rule needs no ancestor. It used to read `.run-table .run-detail-cell`,
because `.run-table td` set a shared padding that a bare single class would
have lost to silently; TOR-215 replaced that with `.run-grid-head, .run-cell`,
which the detail cell wears neither of. So what a mock has to carry is the
`.run-detail-row > .run-detail-cell` pair, NOT a `<table class="run-table">` -
that class has had no rule at all since TOR-215, and wrapping a mock in one
buys nothing.

- **filelist.css** draws the nested `<file-list>` (see FileList).
- **intake.css** carries the bare `select, button` and `button:disabled` rules
  that Cancel, Send to my client, Top up and Retry all inherit.

## Top up and Retry are two jobs that look like one button

Which one a row offers is decided by what the row **is**, never by asking the
person to know the difference:

- **Top up** finishes a run that produced something and stopped at a ceiling.
  Offered only on a settled row with a priced answer and points still missing.
- **Retry** runs one that produced nothing again - `failed`, or `cancelled`.
  Same source, same files, same ceiling, and deliberately no raise.

**The figures are the server's arithmetic**, priced off the manifest on disk,
and they are a **ledger** (`.run-ledger`, a `<dl>`): frames taken, the ceiling
asked, what is still missing, what stopped it. The second row states the
multiplication (`8 × 3 file(s) = 24`) because that is the trap: `-n` is frames
*per video file*, so the ceiling a person meets is the per-file figure times
the files selected.

**A row with no reading is not drawn at all** rather than drawn against a
blank - a run nothing stopped has no "Stopped by" answer, and that is a
different fact from a reading of zero.

The traffic figure is a **ceiling sized to finish in one press, not an estimate
of what it will cost** - the sentence says so, it sits **above** the ledger
rather than under it (a ledger showing the number first and the caveat last
reads as a price), and a design must not shorten it into a price.

## The offer is behind a disclosure, and the toggle carries the figure

`.run-again` is a disclosure - the page's own (see Accordion), at level 2, the
depth it sits at. Collapsed by default: a settled run's ledger is four figures,
a caveat and a note, which is a lot of standing text on a row that is finished.

**`.run-again-teaser` is what makes that honest.** The toggle itself says what
pressing the button would spend - `top up 384.0 MB` - because otherwise a
settled run's only action is hidden behind a row that does not say it is there.
It says something true on every path, not only the one with a figure:

| the row | the toggle says |
|---|---|
| a top up with a raise | `top up 384.0 MB` |
| a top up with no raise, or an offer of zero | `top up at the ordinary ceiling` |
| a refusal, nothing to retry | `nothing to top up` |
| a retry, with or without a refusal beside it | `retry · nothing to top up` |

**Zero is not nothing.** `offer_bytes: 0` means *the ordinary ceiling* on this
endpoint rather than "no traffic", so it must never render as `top up 0 B` -
which would be a promise of nothing on the one control that spends somebody's
allowance.

Three different ceilings can stop a run and the offer says which, because only
one of them is helped by more traffic:

| limit | the sentence | does a raise help |
|---|---|---|
| `traffic` | stopped at this run's own traffic ceiling | yes |
| `time` | stopped at this run's own time limit | no |
| `roof` | stopped at the client-wide traffic roof | no |

## Cancel is `visibility: hidden`, never `display: none`

`data-idle` keeps Cancel's box in the flow. `[hidden]`'s `display: none` would
let Save .torrent slide sideways into the gap the instant the run stops being
cancellable - the same "control that jumps under the cursor" the queue arrows
are disabled rather than hidden to avoid. **Do not replace `data-idle` with
`hidden`.**

## What a design must not do with it

- **Do not draw a second title line inside it.** The row above already carries
  the name; TOR-182 removed the file-level one for exactly this reason and the
  same argument applies here.
- **Do not put the top-up offer inside the file list.** It is about the run,
  and since TOR-195 that is structural: the files are in a nested
  `<file-list>` and this offer is outside it.
- **Do not add a second confirmation to Top up.** The figure is read before the
  press; this page has no confirmation dialogs anywhere, deliberately.
- **Do not show `Send to my client` unconditionally.** It needs a watch
  directory on the host (`-watch-dir`); without one the button is hidden rather
  than offering one that cannot work. It sits in the pinned header group, next
  to Save .torrent - the two things you can do *with* the `.torrent` - and it
  is hidden with `display: none` rather than reserved, because a missing watch
  directory is fixed for the life of the page: the group reflows once, before
  anyone has looked at it. **Cancel stays last** in that group whatever else is
  in it.
- **Do not draw `.torrent-note` as standing text.** It is written only after a
  send, and it is hidden while empty. A mock that always shows the sentence is
  what made it look like furniture.
- **Do not hand-roll the offer's disclosure.** It is the shared Accordion, and
  the open state lives on the run's record rather than inside the component -
  the table moves a row's whole element on every redraw.

## `setServices` is not a component

The checker lists it, because it is one of this module's two named exports and
the checker indexes named exports as components. It is the function app.js's
bootstrap calls to inject `url`, `post`, `log`, `showError`, `redraw` and
`cancelRun`. There is nothing to render.

## The dark ground is the only ground

There is no light theme and no `prefers-color-scheme` in any of torpeek's
stylesheets. A light mock is not a variant.
