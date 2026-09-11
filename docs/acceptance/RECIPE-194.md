# Browser recipe for TOR-194's acceptance criterion

> **This file was moved into the repository by TOR-244**, from a session
> scratchpad where it had survived four rounds of corrections untracked - and
> where any cleanup would have removed all of them silently. It keeps its
> original name because nine comments in `internal/web/columns_test.go` cite it
> by that name, and those citations are true; renaming for tidiness would have
> cost nine accurate references and bought nothing.
>
> `docs/acceptance/cdp233.py` beside it is the stdlib CDP driver TOR-233 wrote
> when the browser extension failed in a way a fresh tab does NOT clear (see
> the TOR-233 section at the end). It is code rather than prose, which is why
> it has a file of its own rather than being pasted into a section here: pasted
> code rots quietly, and this driver is the fallback the checks depend on when
> the extension will not answer.
>
> **The corrections at the end are the point of this file.** Each was paid for
> with real time by a task that ran these checks against markup the recipe no
> longer described. Read them before trusting anything above them - the older
> a paragraph is here, the more likely a later section has already corrected it.

Puts a LIVE run, a QUEUED run, a DONE run and DISK rows on one screen at
once, and holds them there for ~41 seconds. Measured, not estimated.

## 1. Seed three torrents (throwaway worktree, never the main checkout)

> **SUPERSEDED - read "Corrections from TOR-207" below before running this
> step.** The harness this step invokes (`TestZZHarness194`) was deleted with
> the worktree it lived in and has not existed since TOR-207.
> `docs/acceptance/seed.go` replaces it. This step is kept rather than
> rewritten because the shape of what it produces - three magnets, their
> loopback peers, an `arms.json` - is still what the later steps consume.

    W=<scratchpad>/harness-194            # git worktree --detach off release-1.4.0
    cd $W && TORPEEK_HARNESS_194=1 TORPEEK_HARNESS_OUT=<scratchpad> \
      TORPEEK_HARNESS_HOLD=45m \
      go test ./internal/core/ -run TestZZHarness194 -count=1 -v -timeout 60m

Writes <scratchpad>/arms.json with three magnets and their loopback peers.
Renders 20s/40s/60s clips at 1280x720 with ffmpeg, builds a torrent over each
and seeds it fully verified. The hold is a deadline on purpose: it exits on
its own instead of leaking three torrent clients for the rest of the session.

## 2. Serve, with the disk fixture already in the out dir

    OUT=<scratchpad>/out194
    mkdir -p $OUT && cp -R <scratchpad>/browserout/aabbccdd... $OUT/
    PEERS=<the three peers, comma-separated>
    torpeek -web -web-port 8823 -headless -dht=false \
            -max-active-torrents 1 -peer "$PEERS" -out $OUT -n 200

  - `-max-active-torrents 1` is what makes anything queue at all.
  - `-dht=false` keeps it off the public network; the magnets carry a dead
    loopback tracker only because the privacy routing refuses a trackerless
    magnet unless DHT is allowed.
  - `-n 200` is what makes the window wide. At the default -n 20 the whole
    run finishes in ~10s and the four states coexist for 7.6s; at 200 one run
    takes ~41s and the window is the same 41s. Loopback seeding is nearly
    instant, so a run's length is frame extraction, not fetching.
  - The out dir must already hold the disk fixture, or there is no disk row.
    Its params directory must be exactly 16 lower-case hex characters
    (validParams) - `browserpass` is NOT valid and /compare refuses it while
    /compare/sets lists it happily.

## 3. Drive it

    POST /runs {"source": <clip-0 magnet>}      # the short one
    wait ~41s until it reads done
    POST /runs {"source": <clip-2 magnet>}      # the long one: this one runs
    POST /runs {"source": <clip-1 magnet>}      # this one queues behind it

Then: done + running + queued + two disk rows, for ~41s.

## What to look at while it holds

  - ABSENT IS NOT ZERO on every live figure of the QUEUED row: it has no
    client, so peers/seeds/rates/availability must read as absent (an em
    dash), never 0. A queued row showing "0 peers" and "0 KB/s" is
    indistinguishable from a running torrent that found nobody, and those are
    opposite situations. The queued row also has no NAME yet (GET /runs
    returns null for it), which is its own case.
  - The disk rows have no client either, so the same rule applies to them.
  - The running row is the only one whose figures are real.
  - Sorting: click each header and check the sort survives the 1.5s poll
    rewriting the rows.
  - A column drag, and a drag that loses its pointer (TOR-165): press on a
    border, drag outside the window, release there, then move the mouse back
    over the table - every later hover must NOT resize.

## Note on the browser tooling timing out

CDP `Runtime.evaluate` timed out after 45s against this very page while the
machine sat at load 38 on 8 cores (a third-party security agent at 99.5%, plus
npm, ffmpeg and the server itself). It is a LOAD artifact, not something about
who is driving: the same tooling answered instantly on the same page earlier at
load ~8. Two delegated agents hit this and it was mis-attributed to subagents
in general - the cause is the machine being busy, which it is whenever another
agent is running a test suite.

So: take a browser pass on a calm machine, and check `uptime` first. The
accessibility-tree reader (read_page) is the cheaper fallback when the script
bridge will not answer.

## Taking a before/after comparison fairly

The baseline must come from the PRE-change code, but it does not have to be
taken before the change lands - `git worktree add --detach <path> <commit>`
gives the old tree back at any time. Taking both measurements close together
on a calm machine is better than taking the baseline early on a busy one,
because the figures then differ by the code and not by the load.

## Corrections from TOR-207

This recipe's own harness (step 1, `TestZZHarness194`) is GONE - it lived in
a worktree removed after TOR-194 and was never tracked in this repository.
Its replacement is `docs/acceptance/seed.go`, a standalone seeder tracked here
since TOR-244 (its own header carries the reasoning): it builds a `.torrent`
over a payload directory and seeds it on loopback with no tracker and no DHT.

    go run docs/acceptance/seed.go -dir <payload-dir> -torrent <out.torrent> [-rate-bps N]

Run it from inside a torpeek worktree so `go run` resolves anacrolix/torrent
against the project's module. It prints `TORRENT <path>`, `PEER
127.0.0.1:<port>`, `FILES <n>`, `READY`, then seeds until killed.

Post the resulting `.torrent` FILE PATH (not a magnet) to
`POST /runs {"source": "<path>"}` - this works and avoids the trap below.
Do NOT post a bare magnet with `-dht=false`: the privacy routing refuses a
trackerless magnet ("magnet has no trackers and DHT is disabled"), which is
why a magnet built by hand needs a dead loopback tracker to pass at all. A
`.torrent` file path has no such problem since there is no magnet to refuse.

**The clips do not differ by duration.** `fx-200k.mkv`, `fx-4000k.mkv`,
`fx-20000k.mkv` and `fx-lossless.mkv` are all 30.000000s (`ffprobe -show_entries
format=duration`) - the number in the name is bitrate/quality, not length.
"the short one" / "the long one" language for picking a clip does not
produce a timing difference; what governs a run's length is `-n` (frames
sampled, hence ffmpeg decode work) and, for the download half, the SEED's
own transfer rate - not which clip file was chosen.

**Check 1's positive case cannot be reached by an unthrottled loopback run,
and this is why TOR-194 never actually verified it.** A 200KB-2MB clip
transfers over loopback in well under a second on a calm machine - faster
than any HTTP-polling round trip in this session's tooling could observe. In
every unthrottled attempt this session ran (single-file torrents, default
seed.go), `GET /runs` read `peers: 0, seeds: 0` for the run's ENTIRE
observable "running" window; the download was over before the first poll
after POST, and the remaining ~15-30s of "running" was ffmpeg frame
extraction with the swarm already idle (peers legitimately read 0 once a
torrent is fully downloaded - there is nothing left to exchange). This is
not a bug in the page: it means the recipe as originally written cannot
demonstrate a LIVE row's real peers/seeds/rates at all, regardless of how
long the run's total wall-clock time is.

The fix: seed.go now takes a `-rate-bps N` flag (an anacrolix
`cfg.UploadRateLimiter` on the SEED's own upload, `golang.org/x/time/rate`),
which holds a transfer open long enough to poll. At `-rate-bps 40000` against
a 1.98MB clip, `GET /runs` read
`"live":{"peers":1,"seeds":1,"download_bps":39323.92,"upload_bps":0,...}`
for tens of seconds, and the page's own DOM showed PEERS 1, SEEDS 1, DOWN
ramping through the 20-40 KB/s range, matching the cap. Pick a rate that
gives the window you need: `payload_bytes / rate_bps` seconds of observable
transfer. 20000-40000 bytes/sec against a 1.5-2MB clip gives roughly
40-100s, comfortably longer than a few browser round trips.

**A QUEUED torrent carries no metadata at all - confirmed both by
file-list.js's own comment ("a queued one, whose metadata has not been
fetched... choosing what to fetch cannot be offered before the torrent has
said what it holds") and by direct observation: `GET /runs` on a queued
entry reads `files: 0`, no name, and its expanded detail panel shows only a
"QUEUED" badge and a Cancel button - no file list, no checkboxes.** This
matters for TOR-197's "narrow" verdict (file-list.js's `untick === "narrow"`
case), which needs a torrent that is genuinely queued AND has files ticked
(asked for). The two cannot happen in the order you'd guess:

  - Posting a MULTI-FILE torrent while the one active slot is free reaches
    `state: "needs-action"` ("CHOOSE FILES" badge) immediately, with its
    metadata already known and a real file picker on screen - a
    needs-action row is parked, not fetching, and consumes no active slot.
  - Posting a SECOND (ideally `-rate-bps`-throttled, to hold the slot open)
    torrent right after takes the one active slot instead, since the first
    row's needs-action pause never claimed it.
  - THEN ticking the first row's file checkboxes (e.g. via `Select all` then
    the confirm button, or clicking each `input[type=checkbox]` directly)
    asks for those files while the row is still waiting its turn: it flips
    to a genuine `state: "queued"` with a "QUEUED" badge, a real queue
    position, and - unlike a torrent that arrives at "queued" by being
    posted while something else was already running - a file list that
    stays on screen with both boxes checked. That is the only way this
    session found to make the "narrow" verdict's title text appear for
    real: "this torrent is waiting to start and has not been handed to the
    engine yet - un-tick to take this file out of the pass it will start
    with. The other N stay, and nothing has been fetched or deleted."

Posting the SAME multi-file torrent a second time (e.g. after cancelling and
re-adding) while something else is already running does NOT reproduce this:
it lands directly in `state: "queued"` with no metadata and no picker, same
as any other queued row. The needs-action window only exists the first time,
while the slot is free.

**Restarting torpeek is required to add a newly-seeded torrent's peer
address** - `-peer` is fixed at process startup (`cfg.Swarm.Peers`), not
settable per-request, so a session juggling several seeded torrents in
sequence needs to seed first, capture every `PEER` line it will want, then
start (or restart) torpeek once with the full comma-separated list. A
restart drops all in-memory run/queue state (but not already-written frame
results on disk), so anything mid-flight across a restart must be re-POSTed
afterward.

**`DELETE /runs/{id}` is not a route** (405 Method Not Allowed). Cancelling a
run from a script is `POST /runs/cancel` with a `{"id": "<run-id>"}` JSON
body (`Server.handleCancelRun`), the same call the row's own X button makes.

## Corrections from TOR-216

TOR-215 replaced the `<table>` with a CSS grid (`div#run-table.run-grid` /
`div#run-list.run-grid-rows`, each run a `div.run-row-group` holding
`.run-row` and `.run-detail-row` as siblings). Everything in this recipe
about POST order, `-rate-bps`, and the queued/needs-action ordering trap
still applies unchanged - TOR-215 was a markup and stylesheet change, not a
behaviour one - but a few details this recipe got wrong or left out:

- **The live-figure cell classes are `.run-cell-down`/`.run-cell-up`**, not
  `.run-cell-download_bps`/`.run-cell-upload_bps` - the JSON field names
  (`download_bps`, `upload_bps`) are longer than the CSS classes, which have
  always been the short form. A DOM query built off the field name finds
  nothing.

- **A dedup trap when reusing a payload/params combo that already has a
  complete result on disk**: reposting a torrent whose infohash+params
  already has a fully-captured directory in the `-out` tree reaches
  `state: "done"` in well under three seconds, with no observable
  downloading window at all - the engine skips straight to what is already
  on disk. Check 1's positive case (and anything else that needs to watch a
  torrent actually transfer) needs a payload directory NEVER seeded under
  that exact out dir before - reusing TOR-207's own tor207-clip-a against a
  copy of its own out207 hit this immediately.

- **Posting the multi-file torrent while something else already holds the
  active slot skips `needs-action` entirely** and lands straight in
  `queued` with NO metadata (`files: 0`, no picker) - the same shape as an
  ordinary queued row, useless for TOR-197's narrow-verdict check. The
  multi-file torrent must be the FIRST thing posted after the server starts
  (while the slot is provably free), exactly as the TOR-207 correction above
  already says - this is not a new rule, just a new way to get it wrong if
  a live check (e.g. check 1) is set up first and left occupying the slot.

- **A synthetic pointer drag on a `.col-resizer` must dispatch `pointerup`
  on the HANDLE itself, not on `document` or `window`.**
  `wireColumnResizers` calls `handle.setPointerCapture(event.pointerId)` on
  `pointerdown` and listens for `pointerup` on the handle; a real drag's
  capture would redirect a `document`-level pointerup back to the handle,
  but a script-dispatched `PointerEvent` does not go through that redirection
  - it only reaches a listener on the exact target it was dispatched on. A
  drag that fires `pointerdown`/`pointermove` on the handle but `pointerup`
  on `document` visibly resizes the column (the move handler runs) but never
  calls `saveColumnWidths` - `localStorage` stays untouched and the resize is
  lost on reload, which looks like a real defect until the event target is
  fixed.

- **The stall ticker's interval now lives on the `<run-table>` custom
  element itself** (`document.querySelector("run-table").stallTimer`), one
  timer for the whole table rather than per row - unchanged in effect from
  TOR-207's finding, just worth knowing which element to read.

- **An incidental finding, not about the grid**: three separate no-peer
  torrents (one of them a reused, never-connectable payload from TOR-207;
  two freshly seeded) each transitioned on their own from `running`
  (`stall.code: "no_peers"`, `since_ms` climbing) to `state: "done"` with
  `complete: 0` after roughly 40-70 seconds, with nothing ever downloaded.
  Filed as TOR-219 rather than corrected here, since it is an engine
  question and this recipe is about driving the page.

## Corrections from TOR-223

TOR-221 (per-row grids) and TOR-222 (the accordion as a wrapper) both landed
after TOR-216's corrections above, and the "Corrections from TOR-216"
section's own markup description is now stale in two places - not wrong
about anything this recipe tells you to DO, only about what the DOM looks
like if you go reading it directly, which this recipe's own JS snippets do.

- **The grid TOR-216 described - one shared `div#run-table.run-grid` with
  `subgrid` rows - is gone.** `#run-table` is a plain block now; the ten
  header cells live inside a new `.run-grid-head-row` band (the sticky moved
  there with them); `#run-list` lost `.run-grid-rows` and its
  `display: contents`; and `.run-row-group`/`.run-detail-row` are plain
  blocks, not subgrids - each `.run-row` is its OWN grid over one shared
  `--run-tracks` value on `:root`. None of this changes what this recipe
  tells you to click or read: `.run-row`, `.run-row-main`, `.run-cell-*`,
  `.picker-item`, `.file-detail`, `#run-detail-N` are all unchanged class
  names in unchanged places, still confirmed working this pass. What DOES
  change is any script computing alignment or a header's own rect off
  `#run-table`'s children - the ten headers are under `.run-grid-head-row`
  now, not directly under `.run-grid`.

- **`data-expanded` moved from the file's CONTAINER to its SUMMARY.**
  TOR-207's and TOR-216's own records both read
  `.picker-item.dataset.expanded` to check whether a file's detail was open.
  That is wrong now: TOR-222 moved the attribute to `label.picker-file`
  (the summary), because the rail was always painted on the summary, not the
  box. A script written against the old spelling silently reads `undefined`
  forever rather than failing loudly - checked directly this pass: on an
  open file, `row.querySelector('.picker-item').dataset.expanded` is
  `undefined` while `row.querySelector('label.picker-file').dataset.expanded`
  is `"true"`. Read the label, not the item.

- **The column-resizer pointer-capture trap TOR-216 found (`pointerup` must
  land on `.col-resizer` itself, never `document`) is unchanged and still
  the one thing that makes check 4 lie if missed** - reconfirmed this pass
  with a real `PointerEvent` sequence against the per-row grid: the drag
  saved to `localStorage` and survived a reload exactly as TOR-216 recorded.

- **A rate that "comfortably" outlasts a few browser round trips can still
  finish before you read it, if those round trips include opening a fresh
  tab and a few unrelated tool calls first.** This pass's first attempt at
  check 1 used `-rate-bps 40000` against a 1.59MB clip (the same figures
  TOR-207 used) and POSTed it, then spent roughly 60-70s creating a tab,
  navigating, and reading unrelated state before querying the row - by then
  `GET /runs` already read `state: "done"`, and the row's live cells had
  gone back to `data-absent="true"` rather than showing a real zero. The fix
  was not a different rate, it was ordering: **read the row's cells in the
  very next tool call after the POST**, and/or drop to the low end of the
  documented range (`-rate-bps 8000`-`20000`) to widen the margin. A second
  attempt at `-rate-bps 20000` against a 1.98MB clip, read immediately after
  navigating to a page that was POSTed to seconds earlier, caught
  `peers: 1, seeds: 1` cleanly.

- **The CDP script bridge (`Runtime.evaluate`, i.e. `javascript_tool`) can
  time out even on a calm machine, not only under the load TOR-194/TOR-207/
  TOR-216 all recorded.** This pass hit repeated 45s timeouts on trivial
  expressions (`1+1`, `document.title`) with `uptime`'s 1-minute figure
  reading 3.5-10.9 throughout - well under the ~15 threshold the TOR-216
  correction above names as the point retries reliably start working again.
  What actually cleared it here was not waiting for load to drop further (it
  was already calm) but **closing the tab and opening a fresh one, or
  issuing a full `navigate`** - and a lighter read (`get_page_text`) kept
  answering correctly through the same window where `javascript_tool` was
  timing out, confirming the PAGE was fine and it was specifically the
  script-eval bridge that was stuck. So: retry is still right, but if a
  retry or two doesn't clear it and load is already calm, reach for a fresh
  navigate or a new tab before concluding the machine is the cause - and
  `get_page_text`/`read_page` remain the cheaper fallback for confirming the
  page itself is fine while the bridge is stuck.

## Corrections from TOR-233

The 1.5.0 HUD batch (TOR-226 through TOR-232) landed after everything above.
None of it changes what this recipe tells you to DO - the POST order, the
`-rate-bps` throttle, the needs-action/queued ordering trap and the
`.col-resizer` pointer-capture trap all held for a fourth time. Four things
it says are now wrong, and one is a whole section.

- **`data-expanded` is on NEITHER the file's container NOR its summary any
  more, and this is the THIRD spelling of this one lookup.** TOR-207 and
  TOR-216 read `.picker-item.dataset.expanded`; the TOR-223 section above
  corrects that to `label.picker-file`'s. TOR-226 then stopped `accordion.js`
  writing the attribute on `.picker-file` at all, so both readings now return
  `undefined` - silently, the same way the first stale spelling did. Measured
  on an open file: `label.picker-file` has no `data-expanded` attribute and
  its `dataset` is `{}`; `.picker-item`'s dataset holds `{video, tick,
  accordion, accordionLevel, detail}` and no `expanded`.

  **Read the chevron's own `aria-expanded` instead.** The open file row is
  marked by its chevron and its name's underline - `docs/front-end.md`'s last
  section records that as the owner's settled decision, and it is what the
  page actually does:

      const open = row.querySelector(".picker-open");   // "picker-open disclosure-mark"
      open.getAttribute("aria-expanded") === "true"
      // and .picker-name computes text-decoration-line: underline

  This is stable in a way the previous two spellings were not: `aria-expanded`
  is what the disclosure is FOR, and `accordion.js`'s `apply` is its only
  writer at every one of the four levels.

- **`stall` is nested inside `live` in `GET /runs`**, not beside it. Every
  record above quotes it bare as `"stall":{"code":"no_peers","since_ms":...}`,
  which is true of the object and misleading about where to find it. The real
  shape is

      "live": {"peers":0,"seeds":0,"download_bps":0,"upload_bps":0,
               "stall": {"code":"no_peers","since_ms":35000}}

  so a filter on a top-level `stall` finds nothing while the row on screen is
  plainly counting up. A run with no `live` object at all (done, queued, on
  disk) has no stall reading either, which is correct rather than missing.

- **There are FOUR disclosures now, not three.** TOR-232 added `.run-again`
  (the top-up/retry offer) inside the run detail, wired to the same shared
  `Accordion` at level 2. Its mark is `<span class="run-again-mark">`, and the
  `disclosure-mark` class that DRAWS the chevron is added by the Accordion at
  construction rather than written in the markup - so grepping the stylesheets
  for `run-again-mark` finds nothing and that is not a missing rule. All four
  depths render base.css's same 7px square at `rotate(-45deg)` closed and
  `rotate(45deg)` open; verified on the rendered `::before`, not from source.

  Two gotchas when driving it. `.run-again` is `hidden` on a run that finished
  whole - there is nothing to top up - so exercise it on a `partial` or a
  `cancelled` row, never on a `done` one. And `[...rows].find(r =>
  r.textContent.includes(name))` picks the FIRST row with that name, which in
  a session that reposts the same payload is rarely the one you meant: select
  by badge text (`r.querySelector(".run-badge").textContent === "cancelled"`)
  when the state is what you are after.

- **Reading a computed `transform` off a disclosure mark's own element always
  says `none`** - the rotation is on its `::before`. Read
  `getComputedStyle(el, "::before").transform`. And an element that is not
  rendered (inside a collapsed region, or a zero-box) returns `none` for that
  too, so check `getBoundingClientRect()` is non-zero before believing a
  chevron is un-rotated. This pass filed two false alarms against TOR-232
  before checking that, and both dissolved.

### When the extension's script bridge will not come back at all

The TOR-223 correction above says a fresh tab or a full `navigate` clears a
stuck `Runtime.evaluate`. This pass hit a state where it does not: a fresh
tab, a fresh tab GROUP and a full navigate each still timed out at 45s, and
`get_page_text` ("page still loading, waited 45000ms for document_idle") and
`computer screenshot` ("script injection timed out after 5000ms") timed out
with it - so the lighter-read fallback that made TOR-223's diagnosis possible
was gone too. Machine load was 6-12 at the time, and an unrelated pre-existing
Chrome renderer was sitting at 99.9% CPU with 2.9 GB resident, which is the
machine rather than the page.

**Do not spend more turns on it - drive Chrome yourself.** The whole apparatus
is two files and it is more reliable than the extension for a pass this long:

    # headless Chrome with a debugging port and its own profile
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
      --headless=new --disable-gpu --hide-scrollbars \
      --remote-debugging-port=9333 --remote-allow-origins='*' \
      --user-data-dir=<scratchpad>/chromeprof --window-size=1600,1400 \
      "http://127.0.0.1:PORT/"

    python3 docs/acceptance/cdp233.py js  <file.js>       # Runtime.evaluate, awaitPromise
    python3 docs/acceptance/cdp233.py shot <out.png> [full]
    python3 docs/acceptance/cdp233.py navlog <url>        # navigate, console armed first

`cdp233.py` is ~130 lines of stdlib: an RFC 6455 handshake and frame codec
written by hand, because **neither `websockets` nor `websocket-client` is
installed for this machine's python3** and there is no network to install
from. It reads `/json` over HTTP for the page target's
`webSocketDebuggerUrl`, then speaks CDP directly. Three things it earns:

  - a script file is passed by PATH, so it is not squeezed through a tool
    argument and can be as long as the check needs;
  - `navlog` arms `Runtime.enable`/`Log.enable` BEFORE `Page.navigate`, which
    is the only honest way to claim "no console errors across that load";
  - `shot ... full` takes a whole-page capture via `Page.getLayoutMetrics` +
    `captureBeyondViewport`, which the extension has no equivalent for.

**Do NOT use one-shot `--screenshot=` headless for anything about live state.**
It renders before the SSE stream connects: the page's own indicator reads
`connecting` and every row shows its ON DISK badge rather than
running/queued. `--virtual-time-budget` does not fix this. Use the debugging
port and take the shot after the indicator reads `live`.

### Two things about the run table that cost this pass real time

- **A run that ends having captured nothing is common here, and TOR-219 is
  wider than its own record says.** That ticket describes no-peer torrents
  going `running` -> `done` with `complete: 0` after 40-70s. This pass
  reproduced that three more times AND once on a torrent that was genuinely
  transferring: tor233-live2, its seed's peer in `-peer`, `-rate-bps 8000`
  over a 1.59MB payload (so ~199s of expected transfer), read `peers: 1,
  seeds: 1` and then reached `state: "done", complete: 0, partial: true`
  after about 78 seconds. So a throttled live row can evaporate under you
  mid-check for a reason that has nothing to do with the browser. Plan for
  it: take the reading in the same script as the POST, and expect to rebuild
  the live/queued pair more than once across a long pass.

- **A run's `-peer` list is fixed at startup, and a queued row has no name.**
  Both already appear above; what is new is that the Name cell then renders
  the raw SOURCE, which for the `.torrent`-path POST this recipe recommends
  is a long absolute filesystem path. It is truncated with an ellipsis and it
  is harmless, but a script matching rows by name will not find that row by
  the name you gave the payload directory until its metadata arrives.

## Corrections from TOR-243

TOR-219, filed from the "Corrections from TOR-216" section above, described
only the no-peer case. TOR-233's own `tor233-live2` reproduction two sections
up already showed a throttled but genuinely transferring row hitting the same
`done`/`complete: 0`/`partial: true` shape - TOR-243 went looking for why and
found it: a fixed, unconfigurable 60-second per-request timeout
(`bridge.Config.RequestTimeout`), unrelated to peer count. Two repro runs at
`-rate-bps 8000` both ended within a second of 60s + startup overhead, peers
and seeds reading 1/1 throughout. See
`docs/results/tor-219-wider-than-a-no-peer-run.md` for the measurement and
what a fix has to be checked against.

## Corrections from TOR-248

Two things this recipe says, and one it does not say at all, each of which
cost a pass real time on a task about what happens after a tick.

- **THE PICKER'S METADATA IS NOT THE RUN'S, and everything above reads as if
  it were.** A `needs-action` row's file list comes from `core.Engine.List`,
  which ends on `defer attachment.Detach()`: `swarm.Attachment.Detach` drops
  the torrent out of the client and discards its pieces. So the run a TICK
  starts calls `pool.Attach` again and waits for the metadata again, bounded
  by `swarm.Config.MetadataTimeout` - however many minutes after the picker
  was drawn the person took to decide. Two fetches, not one. Measured against
  a tracker that could be switched off between them: the listing's announce
  answered with one peer at 08:55:17.632, the picker was on screen 6ms later,
  the tick landed at 08:56:07.964, and the RUN'S OWN announce went out 6ms
  after THAT and was answered with none. The row then sat in `running` for
  sixty seconds and failed `no_metadata`. A picker on screen is not evidence
  that the run behind it has metadata, and the two can disagree by a whole
  minute.

- **`metadata not received after 1m0s` is NOT `bridge.Config.RequestTimeout`,
  and the two 60-second deadlines are easy to confuse now that both have
  tickets.** This one is `swarm.Config.MetadataTimeout` (`session.go`, and
  `defaultMetadataTimeout` beside it), spent inside `Session.addTo` waiting on
  `t.GotInfo()`, and it ends the run as `failed` with `code: "no_metadata"`.
  TOR-219 and TOR-243's deadline is `bridge.Config.RequestTimeout` over
  `probe.Inspect`, one phase LATER, and it ends the run as `done` with
  `complete: 0`. Same number, different package, different symptom, different
  fix.

- **A `.torrent` FILE PATH CAN NEVER PRODUCE `no_metadata`, so the POST this
  recipe recommends cannot reproduce this class of failure at all.** A
  `.torrent` settles the private flag offline (`Source.Privacy` reads the
  info it already parsed), so a public one goes straight to `attachShared`
  with the info bytes in hand and a private one to `attachAlone`, where
  `AddTorrentFromFile` has closed `GotInfo` before the wait is even reached.
  Either way `addTo`'s metadata wait is satisfied the moment it looks, and
  only a MAGNET can sit in it. Anything about the metadata phase needs a magnet, and
  with `-dht=false` a magnet needs a tracker that answers (`routeFor`:
  no trackers plus no DHT is refused outright as `privacy_unresolvable`).

- **How to make the two fetches disagree on purpose**, since waiting for a
  real swarm to go quiet at the right moment is not a method. Seed a payload
  with `docs/acceptance/seed.go`, build a magnet by hand over that torrent's
  infohash pointing at a one-torrent HTTP tracker of your own, and start
  torpeek with `-dht=false` and NO `-peer` - so the tracker is the only
  introduction there is. Answer the listing's announce with the seeder's
  address, then answer everything after it with an empty peer list. The
  seeder keeps running and keeps listening throughout, which is what makes
  it a controlled arm rather than "the network went away": the only thing
  that changed between the picker and the tick is whether the two are still
  being introduced.
