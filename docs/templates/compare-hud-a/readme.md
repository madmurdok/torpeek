# CompareDialog → HUD popup type A — accepted

Full type A, the option that costs one line of markup. Third accepted patch;
the shared rules for folding any of them into the repo are in
`templates/readme.md`.

## Files

- `compare-hud-a.css` — the rework.
- `CompareHudA.dc.html` — the design on torpeek's real `compare.css` classes,
  plus the one added span.
- `ds-base.js` — loads torpeek's stylesheets + bundle for the preview.

## The one line of markup

Add as the **last child** of `<dialog class="compare">`:

```html
<span class="compare-plate" aria-hidden="true"></span>
```

Type A is two nested layers — a gradient edge and a panel 2px smaller. The
frame panel got that for free because `.lightbox-marks` already existed;
`.compare` has no spare inset element. And the no-markup gradient-border trick
(two background layers, one clipped to border-box, one to padding-box) **fails
on a chamfer**: `clip-path` clips every layer alike, so the inner solid runs up
to the diagonal and the hairline vanishes on exactly the two corners the type
is named after.

Safe to add: `compare-dialog.js` finds its parts with `this.querySelector` by
class, and `compare.css` has no direct-child selectors this could sit between.
Named `-plate` from the start, which is the name the frame panel's readme asks
`.lightbox-marks` to be renamed to — both panels then carry the same part under
the same name.

## The rule that overrides the kit

**Nothing may be laid over the stage.** No scanline wash, no glow on its edge,
no tint. This component exists so a person can judge compression artefacts
between two encodes by flipping between them: a texture over the picture
becomes a false artefact, and a glow on the stage's edge changes under the eye
at the moment the eye is holding an afterimage. So the type A wash lives on the
plate, and the stage paints an opaque ground over it — that `background` is
load-bearing, not cosmetic.

## The accent is not available for decoration here

It marks which arm is live, in exactly two places: the numbered key chip and
the live arm's timecode. So **Flip is not a filled accent button**, however
much the kit's primary wants to be one — a third accent object would dilute
the one signal that has to be unambiguous. Flip carries the chamfer instead
(it is the control that does the thing the panel is for) and reaches for
`--highlight` on hover, which says nothing about which arm is on screen.

## Sizes: 36px, not the kit's 44

The kit's 44 is a minimum *hit target*; the bar's four controls sit in a row
that must not grow taller, because a taller bar is a taller dialog and a dialog
that changes height re-centres — which would slide the picture out from under
the eye. The row is the tighter constraint and it wins. Both lines below the
bar keep `compare.css`'s fixed `1.2rem` height and their `nowrap` for the same
reason; the patch restyles the type inside them and touches neither.

## The kit's first select

HUD has no pattern for a `<select>`, so the two set pickers are new rather than
borrowed: hard corners, `--edge` at rest, and the chevron drawn as the kit's
own icon — a 2px corner rotated, inlined as two background gradients so the
native arrow can go. If a second select ever appears in torpeek, this is the
one to copy.

## Dependency: land it with the frame panel's patch

The close cross reuses `.lightbox-close` from `framepanel.css` rather than
declaring its own. Alone, this patch leaves the × round-cornered on a chamfered
panel.

## Two defects found by rendering it, and fixed

- The stacking context this patch introduces (plate at 0, content at 1) let
  `.compare-head` paint **over** the absolutely-positioned close cross. The ×
  now has `z-index: 2`, and the head reserves `2.4rem` on the right so the
  second picker no longer runs under it.
- The chevron gradients were mirrored and drew a caret pointing up.
