# Fixture UI rig (docs/acceptance/fixtureui)

Serves the real torpeek web UI - embedded assets, the real server, core's own
replay path - over a fixture results tree with fixed timestamps, so a browser
can be put into the states a visual check needs without seeding a real
torrent: open run rows, open file details, all four frame-cell states, and
(with `-live`) the swarm chip in ok/warn/bad beside a disk row's unknown.
`main.go`'s own header comment has the full rationale (why RECIPE-194's real
torrents are unreliable for this, why timestamps are fixed); this file is
just how to run it and what each piece leaves on screen. TOR-255 brought the
rig in from TOR-238 by path (not merge) - see that task and tokens.css's own
`--accent` comment for why the scripts' wording talks about a "budget" that
no longer covers every control on the page.

## Command and flags

```
go run docs/acceptance/fixtureui/main.go -root <dir> [-addr 127.0.0.1:PORT] [-live]
```

- `-root` - fixture output root, created if missing. Use a fresh scratch
  directory per run if you care about reproducibility (see below); reusing
  one across runs is fine otherwise, since the fixture data it writes is the
  same every time for a given `-live` setting.
- `-addr` - listen address, default `127.0.0.1:8238`. Pick your own (see
  Ports below) - don't rely on the default if anything else might be using
  it.
- `-live` - also starts four scripted live runs (`live-ok`, `live-warn`,
  `live-bad`, `live-pend`), needed for the swarm-chip healths and the
  `pending` frame-cell state. Without it you get the three fixture torrents
  alone (`Sintel`, `Tears.of.Steel`, `Big.Buck.Bunny`) - state marks and the
  three non-pending cell states, no swarm chips.

It prints `READY <url>` on stdout once listening, then blocks on
SIGINT/SIGTERM.

## Ports

Check what's listening before you pick one:

```
lsof -nP -iTCP -sTCP:LISTEN
```

**Never query, bind, or kill anything on the owner's own ports: 8765 (their
fixture server) and 9333 (their Chrome CDP debugging port).** Those may be in
active use outside this task; a rig session has no business touching them.
Pick different ports for both the fixture server's `-addr` and Chrome's
`--remote-debugging-port` - anything free at the time you check. This pass
used `18238` and `19333`.

## The scripts, and what state each leaves

Drive it with `docs/acceptance/cdp233.py` (below). All three read the DOM
after driving it into a state and return a JSON summary - useful on its own
as a quick check, and worth reading before trusting a screenshot.

- **`setup.js`** - opens the `Sintel` and `Big.Buck` run rows and the first
  video file's detail inside each. Leaves two rows expanded with a frame
  strip and metadata panel visible in each.
- **`states.js`** - opens the four live rows (`live-ok`, `live-warn`,
  `live-bad`, `live-pend`) and `Sintel`, each with its first file's detail
  open. This is the one that gets you all four frame-cell states
  (exact/shifted/failed/pending) and all four swarm-chip healths
  (ok/warn/bad/unknown) on screen at once.
- **`measure.js`** - not a state-setter; it reads whatever state the page is
  already in and counts every element painting `--accent`/`--accent-dim`, by
  kind and area. Run it after `setup.js` or `states.js`, not instead of them.

**Order matters, because these scripts drive the real replay path, not a
mock.** Opening a `disk`-state row (`Big.Buck.Bunny`, which has only 1 of its
2 videos captured) calls the real `core.Engine.Replay`, and a replayed
partial run's badge reads `partial`, not `disk`. So running `setup.js` before
`states.js` on the same server leaves `Big.Buck.Bunny`'s badge and the page's
`scrollHeight` different from running `states.js` alone on a fresh server -
confirmed this pass (`disk` + `scrollHeight: 3878` fresh vs `partial` +
`scrollHeight: 4669` after `setup.js` ran first). Neither reading is wrong;
they're just not the same state. For a reproducibility comparison, run the
identical script sequence on both arms, not "some setup script or other."

## "N of M frames" beside the Metadata disclosure is not a bug (TOR-266)

Before TOR-260, running `states.js` and looking at `live-pend`'s file
(`episode.mkv`) showed `3 of 6 frames` on its row while the `> METADATA`
disclosure right below sat closed - which read, at a glance, as "frames were
captured before this file's probe results existed". They were not, and this
rig cannot produce that: `main.go`'s live runner publishes
`core.MetadataReady`, then `core.FileStarted` (carrying the full probe
`Media` - codec, resolution, duration, tracks, everything the Metadata panel
draws from), and only then the
`core.FrameReady`/`core.FrameSkipped`/`core.Progress` events for that file
(main.go:326-387) - the same order `internal/core/engine.go`'s `processFile`
and `internal/core/cached.go`'s `cacheHit.publish` enforce for a real run and
a real replay (`TestFileStartedAlwaysPrecedesThatFilesFrames-
AndProgress` and `TestReplayPublishesFileStartedBeforeThatFilesFrames`,
`internal/core/engine_test.go` and `cached_test.go`, are TOR-266's guards on
exactly this).

What was actually on screen at the time: the Metadata panel was fully
populated (specs and both track groups) the moment `file_started` arrived,
just collapsed by default (`file-detail.js`'s `setMetaExpanded`, TOR-71:
every file started with its Metadata closed, no auto-expand exception) - so a
frame count next to a closed Metadata toggle was the normal shape of the
page, not evidence metadata was missing.

**That default is gone.** TOR-260 found the owner reporting "no metadata"
against exactly this collapsed-by-default panel and matched
`docs/templates/filedetail-plate`'s own initial state instead
(`meta-toggle aria-expanded="true"`, `.meta-body` undressed of `hidden`):
`setMetaExpanded` now opens every file's Metadata unconditionally at mount,
so `episode.mkv`'s specs and tracks are on screen without a click. The event
ordering TOR-266 guards is unrelated to the disclosure's default state and
still holds regardless - it is what makes the panel's CONTENT trustworthy the
instant it opens, whether that is at mount or on a later click.

## Driving it with cdp233.py

Start a dedicated headless Chrome, pointed at the fixture server, with its
own profile and debugging port (never the owner's 9333):

```
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
  --headless=new --disable-gpu --hide-scrollbars \
  --remote-debugging-port=<your CDP port> --remote-allow-origins='*' \
  --user-data-dir=<scratch dir>/chromeprof --window-size=1600,1400 \
  "http://127.0.0.1:<your fixture server port>/"
```

Then, with `CDP_PORT` set to that same debugging port:

```
CDP_PORT=<port> python3 docs/acceptance/cdp233.py js   <script.js>       # runs a script, prints its JSON return
CDP_PORT=<port> python3 docs/acceptance/cdp233.py shot <out.png> full    # whole-page screenshot
```

(`cdp233.py`'s own docstring calls the first subcommand `eval`; the code
actually dispatches on `js` - use `js`.) `CDP_PORT` defaults to `9333`, which
is the owner's port - always set it explicitly rather than relying on the
default.

Give the page a moment to load before the first `js` call
(`docs/acceptance/RECIPE-194.md`'s CDP section has the fuller list of gotchas
around the script bridge timing out; none of them are specific to this rig).

## Reproducibility

Measured this pass: two completely fresh runs (new `-root` directory, new
Chrome `--user-data-dir`, same ports reused after full teardown) driven with
the identical script (`states.js` alone, nothing run before it) produced
byte-identical screenshots - same sha256. The fixed timestamps in `main.go`
are what make this hold: nothing about the fixture output depends on
wall-clock time or on ordering that isn't scripted.

## Teardown

Kill the fixture server and Chrome by the actual PID you captured when you
started them (a backgrounded shell's `$!` from a subshell is not the real
PID - capture it from the same shell that launched the process), then
confirm both ports are free:

```
kill -TERM <fixtureui-pid> <chrome-pid>
lsof -nP -iTCP -sTCP:LISTEN | grep -E "<fixture-port>|<cdp-port>"   # should print nothing
```

Never send a signal to, or query, the owner's 8765 or 9333 while doing this -
teardown only ever targets the PIDs and ports this rig itself started.
