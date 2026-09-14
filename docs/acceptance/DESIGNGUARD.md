# The design guard, and its one browser step (TOR-265)

The owner, 2026-09-14: the accepted design templates are the specification of
how torpeek looks, "а не просто как референс". A divergence is a defect unless
he approved that exception in his own words.

This file says what `make check` holds the page to without a browser, what it
cannot, and how to run the one part that needs a browser. It sits beside
[FIXTUREUI.md](FIXTUREUI.md), whose rig conventions (own ports, own Chrome
profile, teardown by PID) apply here unchanged.

## What make check carries

All of it is Go, in `internal/web`, reading the accepted templates named by
`docs/templates/readme.md` ("Apply in this order"):

| test file | criterion | what it fails on |
|---|---|---|
| `designplacement_test.go` | placement | an element a template draws that the served page does not build, builds under a different parent, or also builds somewhere no template draws it |
| `designadherence_test.go` + `designcascade_test.go` | stateless elements, inherited appearance, states | any colour, type or shape property of any element a template draws, at rest or in a state a design rule dresses, where the served stylesheets end on a different value |
| same | exceptions | an owner exception with no verbatim answer, one not quoted at its served rule too, one that no divergence needs any more, or one whose served value is no longer what he approved |

**Placement** parses each template's `.dc.html` and reads the served markup
statically: `index.html`, the HTML strings the custom elements write
(`DETAIL`, `LIST`, `BODY`), and the `createElement`/`className`/`append` calls
that build rows. A node with no class, or with only classes no template
draws (`.run-row-group`), is walked past. Both directions are checked; the
reader's own gaps fail `TestTheServedMarkupGraphResolvesEveryDrawnElement`.

**Appearance** is asked of elements, not selectors. For every element of
every template card, in every state some design rule names, a small cascade
(selector matching over the card's own markup, specificity, sheet order,
inheritance) finds the design declaration that wins and the served one that
wins, and compares them: colours by their colour terms (tokens expanded),
font family/size/weight/style, letter-spacing, text-transform, border-radius,
clip-path and outline-offset as text. The design is two tiers: what the
template's own patch writes, over what its render inherited from the
stylesheets it was drawn on (next section).

What adjusts the design is data in `designadherence_test.go`, each entry with
its source quoted and checked, and each failing when stale:

- `templatePrecedences` - one template owns a rule another also drew
  (`filelist-c/` "owns every `.picker-*` rule"; accordion-scale's chevron
  replaces filelist-c's `.picker-open::before` draft).
- `templateReuses` - "3 needs 2": the compare dialog's close cross is
  framepanel-hud-a's rule.
- `markupRenames` - `.lightbox-marks` → `.lightbox-plate`, as the readme orders.
- `templateIntents` - a declaration the browser does not paint, with the
  template's own words for what it meant and the test that pins the page to
  them (the shifted cell's warn foot: an inset shadow under an `<img>`).
- `ownerExceptions` - the owner's verbatim answers, also quoted at the rule.

Two equivalences are stated in code rather than declared: a literal
`"Chakra Petch"`/`"Share Tech Mono"` before the token that serves that face is
that token (readme: they "have to arrive as local `woff2`"), and a font-weight
compares by the shipped face it selects (CSS Fonts 4 matching; 500 and 400 in
the single-weight Torpeek Tech Mono render the same face, 700 does not).

## Inherited appearance: the choice, and what it costs

A template writes only what it changes. runtable-a1 says of its badges that
"every state's colours are left exactly as table.css sets them", so part of
the design lives only in the render of the day. Criterion 3 offered two ways
to cover it; this guard takes the first:

**The implicit values are made explicit in `docs/templates/inherited/`,
generated from a render of the templates.** For each accepted template, every
compared property whose winning declaration (read from Chrome's matched
styles, not guessed from the old sheets) came from a torpeek stylesheet at
**ace183e** - the commit the templates landed in and were drawn on (TOR-256
established this against Claude Design's drawing-time thumbnails) - is written
out as a rule, with its file and line. States the base render cannot see are
taken from the same sheets and kept only where the render's forced-state
census shows them winning. accordion-scale has no table: its card is a report
drawn in inline styles on no torpeek class.

Where the template renders differently on the stylesheets Claude Design serves
today (**a117202**) the declaration reads two ways, the design does not say
which it means, and it is listed at the end of that folder's file and **not
guarded** (today: 20 declarations - mostly font weights and sizes that the
HUD folds and TOR-225's single-weight fonts changed - and 20 state rules the
render did not confirm, because another rule wins there or the state was not
forced).

Why not compare computed values of the served page: that needs a browser in
`make check`, and this repository has none there.

The cost, stated:

1. **Regenerating the table needs a browser, Claude Design's runtime and the
   network** (`support.js` fetches React from unpkg). It is needed only when an
   accepted template changes, a template is accepted or dropped, or the owner
   settles a two-readings row; the baseline commit itself never moves.
2. **The table is only as good as the render's reach.** A state the render did
   not force, or an element a card does not draw, is not in it.
3. **The static cascade is not a browser.** It does no layout (so geometry -
   padding, gap, size, order among siblings - is not compared at all), skips
   `@media` rules (a floor test forbids a colour hiding in one), and evaluates
   the served sheets against the *template's* markup: a served selector that
   depends on served-only markup does not match there and reads as unset - a
   loud false failure, never a silent pass.
4. **Placement reads JavaScript by pattern**, not by running it. It knows
   `createElement`, `className`, `classList.add/toggle`, the append family,
   `innerHTML` with string constants, `querySelector` into those strings,
   aliases and object-literal properties. Anything else produces no edge, and
   the floor test fails on a drawn class left without a parent.

What the static guard does not see - geometry, a specificity fight only a
browser settles (TOR-258's Cancel hover was found that way), served-only
markup - is what the rendered comparison of `docs/results/design-divergence-inventory.md`
("Method") covers, run by hand when a component is reworked.

## The browser step: regenerate and verify the inherited table

Run from the repository root. Ports: pick your own and check them first
(FIXTUREUI.md, "Ports"); never the owner's 8765, 9333 or 18238. The commands
below use 18391 (static server) and 19390 (Chrome).

1. Lay out the two design roots (`support.js`: sha1
   `2e38395c4a4ac9dd45b360554b9b99ba5a509250`, from the Claude Design project's
   `templates/<folder>/support.js` or a checkout's untracked copy):

   ```
   docs/acceptance/designguard/design-root.sh <scratch>/root <path>/support.js
   ```

2. Serve them and start a dedicated headless Chrome, capturing each real PID
   from the shell that starts it:

   ```
   nohup python3 -m http.server 18391 --bind 127.0.0.1 --directory <scratch>/root > <scratch>/http.log 2>&1 &
   echo $! > <scratch>/http.pid
   nohup "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" --headless=new \
     --remote-debugging-port=19390 --remote-debugging-address=127.0.0.1 \
     --user-data-dir=<scratch>/chromeprof --window-size=1600,1400 about:blank > <scratch>/chrome.log 2>&1 &
   echo $! > <scratch>/chrome.pid
   lsof -nP -iTCP:18391 -iTCP:19390 -sTCP:LISTEN     # the two PIDs above
   ```

3. Render every accepted template on both baselines (a few minutes):

   ```
   DESIGN_HTTP=127.0.0.1:18391 CDP_PORT=19390 docs/acceptance/designguard/render-design.sh <scratch>/root <scratch>/data
   ```

4. Generate, and compare with what is checked in:

   ```
   python3 docs/acceptance/designguard/gen_inherited.py --data <scratch>/data --out <scratch>/inherited
   diff -r <scratch>/inherited docs/templates/inherited
   ```

   An empty diff means the checked-in design still is the render. A non-empty
   one is a design change: read it, copy the files in (`--out
   docs/templates/inherited`), and run `go test ./internal/web/` - every new
   divergence it reports is a served rule to fix or a question for the owner.

5. Tear down by PID and confirm the ports are free:

   ```
   kill -TERM $(cat <scratch>/http.pid) $(cat <scratch>/chrome.pid)
   lsof -nP -iTCP:18391 -iTCP:19390 -sTCP:LISTEN     # prints nothing
   ```

### Last run

2026-09-14, TOR-265, macOS, load averages 3.63 5.29 5.04 at start: a fresh
root laid out by `design-root.sh` (its stylesheets byte-identical to TOR-256's
design-A root), all six components rendered on both baselines by
`render-design.sh` in `real 247.79 user 8.61 sys 2.50` (the time is the
script's settle waits, not work), and `gen_inherited.py` over that render
reproduced `docs/templates/inherited` exactly: `diff -r` empty. Ports 18391
and 19390, torn down by PID, confirmed free.
