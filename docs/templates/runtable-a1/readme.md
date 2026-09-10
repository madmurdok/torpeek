# RunTable → HUD direction A1 — accepted

Direction A with the grid-versus-hairlines conflict resolved by dropping the
grid and lighting the row rules. Fourth accepted patch; the shared folding
rules are in `templates/readme.md`.

## Files

- `runtable-a1.css` — the rework. All of it goes into `table.css`, except
  `--rule-lit` and `--highlight`, which belong in `tokens.css`.
- `RunTableA1.dc.html` — the design on torpeek's real classes.
- `ds-base.js` — loads torpeek's stylesheets + bundle for the preview.

`templates/runtable-variants/` keeps the four directions that were compared;
`templates/runtable-a-pair/` keeps A1 next to A2 (grid kept, hairlines
dropped, zebra by translucent lift), which lost.

## It is not a `<table>`

`table.css` builds the rows as a CSS grid — `.run-grid`, `.run-grid-head-row`
and `.run-row`, each reading `grid-template-columns: var(--run-tracks)` from
`tokens.css`. The comparison mocks used a real `<table>` for speed; this file
does not, because a `<table>` mock would send the repo work down the wrong
road. Nine widths stay in their nine tokens, `--run-tracks` stays the one
value every row reads, and column resizing keeps working.

## Two corrections the mock got wrong

Both were found by reading `table.css`, not by looking at the picture.

**The heat I gave the live run was already taken.** The mock tinted the running
row with `--accent-dim` plus an inset 3px accent rail — which is exactly what
`.run-row[data-expanded="true"]` already wears, because the accent means "this
is live or this is where you are" and an open row is where you are. Two rows
tinted identically for different reasons is worse than no tint. The live row is
now heated in `--ok` (acid); the accent stays the open row's alone. A row that
is both gets the accent, and that precedence is stated in the CSS rather than
left to source order, since the two selectors have equal specificity.

**The badges keep every colour they have.** The mock recoloured `running` from
accent to acid to dodge that clash. There is no clash at badge scale: a running
badge inside the status cell *is* "this is live", the accent's documented
meaning, and a chip does not compete with a tint eight columns wide. The badge
palette is decided per state and documented (partial borrows the queue's amber
rather than done's green). This patch changes badge **shape** and nothing else.

## `:has()` instead of a new attribute

The table never marked "live" before — only hover and open. Rather than add an
attribute, the live and failed rows are selected by the badge already inside
them: `.run-row:has(.run-badge[data-state="running"])`. No markup, no JS.

If `:has()` is not acceptable for the browsers torpeek targets, the fallback is
one attribute — `data-state` on `.run-row`, written by `syncRow()` beside the
badge it already sets — and the selectors become
`.run-row[data-state="running"]`.

## No glow on the separators

The kit allows one glow layer per element; a glow on every row rule is one per
row, and on a long list they smear into fog. A lit hairline of the same hue —
`--rule-lit: rgba(34,224,232,.22)` — reads as neon without it.

`--rule` itself is untouched: it still does its quiet job under panels and
inside the detail, and lifting it globally would draw bright lines through
parts of the page that want none.

**One thing to watch:** the lit rule is the accent's hue. At .22 it reads as a
lit rule rather than as the accent, but if it starts competing with the open
row's rail, move `--rule-lit` to a neutral lift
(`rgba(220,239,243,.14)`) — one line, nothing else changes.

## What did NOT change

Absent is never zero — the em dash stays, and each cell keeps its own `title`
saying which kind of absence it is. A provisional `dn=` name stays italic and
muted: it is attacker-controlled text and must not read like a confirmed name.
The progress bar stays on the live row only. `Avail` keeps its second header
line (`copies/piece`) because it is copies per piece, not a percentage.
`Queue` keeps the arrival ordinal as its figure and the queue position as a
marked `#2`.
