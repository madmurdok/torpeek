# TOR-219: what actually ends a throttled-but-live run at ~60 seconds

Measured 2026-09-10, `docs/TOR-243-tor-219-is-wider-than-its-record` off
`release-1.6.0` at `18c4509`, macOS 26.6.2, Go 1.27.0, ffmpeg/ffprobe 8.1.2.
Load average 2.9-5.9 (1-minute) across the two repro runs below, on a machine
also running other agents' suites (15-minute figure as high as 61 earlier in
the session) - noted because RECIPE-194 records CDP tooling timing out under
that load, but the numbers below come from the server's own timestamps
(`run.json`'s `created_at`, `date` around each `POST`), not from anything
load-sensitive.

## Verdict, in short

**It is a fixed, unconfigurable 60-second per-HTTP-request timeout
(`bridge.Config.RequestTimeout`, `internal/bridge/bridge.go`'s
`DefaultConfig`), not a peer-count heuristic, not the 10-minute run budget,
and not a natural end of the transfer.** It applies to a single read through
the bridge - most likely, per the evidence below, the very first one
(`probe.Inspect`, the ffprobe container probe that runs before `FileStarted`
is even published) - independent of whether the swarm has a live, connected,
fully-available peer. A no-peer swarm is simply the case that always loses
this race; a throttled-but-live swarm loses it too whenever the rate is too
low to satisfy that one request inside 60 seconds, which is exactly TOR-233's
`tor233-live2` reproduction and the two below.

## Why the record was too narrow

TOR-219, as filed from RECIPE-194's "Corrections from TOR-216" section,
described three **no-peer** torrents going `running` -> `done` with
`complete: 0` after 40-70s. That framing invites looking for a "give up
because nobody is here" code path keyed on peer count. There is no such path:
`classifyLiveStall`/`classifyPointFailure` (`internal/core/events.go`) turn
"zero peers" into the `no_peers` **label** shown on a stalled row, but neither
they nor anything else in `internal/core` starts a clock keyed on peer count
that ends a run. TOR-233's own acceptance pass then reproduced the same
`done`/`complete: 0`/`partial: true` shape on `tor233-live2` - a peer present,
`-rate-bps 8000`, `peers: 1, seeds: 1` read live - which is the direct proof
the "no peers" framing was never the actual condition, only the easiest way
to trigger it.

## The reproduction

A payload never seeded before (avoids the TOR-216 dedup trap), a `.torrent`
file path POSTed (avoids the no-DHT magnet trap), read immediately after
`POST` (avoids the "read too late, state already moved on" trap) - all three
per RECIPE-194's own corrections.

    ffmpeg -f lavfi -i "testsrc=duration=30:size=640x360:rate=25" \
      -c:v libx264 -b:v 420k payload/clip.mkv         # 1,183,731 bytes

    go run docs/acceptance/seed.go -dir payload -torrent clip.torrent -rate-bps 8000
    # PEER 127.0.0.1:54807

    torpeek -web -web-port 8831 -headless -dht=false \
            -peer 127.0.0.1:54807 -out out3 -n 20

    curl -X POST http://127.0.0.1:8831/runs -d '{"source":"<abs path>/clip.torrent"}'

At `-rate-bps 8000` a 1,183,731-byte payload is ~148s of transfer if the
whole file had to move - it did not need to, and did not get the chance to
matter either way.

Two independent runs (fresh `-out` directory and fresh server instance each
time, to rule out anything but the mechanism itself):

| run | POST (local) | `run.json` `created_at` (local) | elapsed | peers/seeds throughout | `downloaded` throughout | final |
| --- | --- | --- | --- | --- | --- | --- |
| A | 22:11:37 | 22:12:37.151858 | ~60.1s | 1 / 1 | reported 0 every 5s tick | `done`, `complete: 0`, `selected: 1`, `partial: true` |
| B | 22:13:53 | 22:14:53.792823 | ~60.8s | 1 / 1 | reported 0 every 5s tick | `done`, `complete: 0`, `selected: 1`, `partial: true` |

Both land within a second of exactly **60s + the run's own ~0.9s startup
overhead** (queueing, metadata fetch - the `metadata_ready` event on run B's
own WebSocket capture arrived at t=0.88s). `bridge.Config.RequestTimeout`
defaults to 60s and is not exposed by any CLI flag
(`grep -rn RequestTimeout internal/cli internal/web` finds nothing that sets
it). This is a tight enough match, repeated twice, to name the mechanism
rather than merely correlate with it.

`swarm.SwarmAvailability` on every tick read `copies_per_piece: 1,
unavailable: 0, pieces: 10` - the peer genuinely held the whole file
available, not a partial or unreachable one. `downloaded` and `download_bps`
read `0` on every 5-second heartbeat for the full run, including the last one
at t=55.88s. Neither run ever published a `file_started` event (captured on
run B's WebSocket stream in full up to its own connection drop at t=55.88s;
`internal/web`'s `metadata_ready` and repeated `progress` events are the only
non-`run_state` messages that arrived) - `FileStarted` only fires after
`probe.Inspect` succeeds and a capture plan is built
(`internal/core/engine.go`'s `processFile`), so its absence here places the
failure at or before that first read, not at a later capture point.

(The WebSocket connection itself closing at t=55.88s is an artefact of the
capture script, not a server signal: `internal/web/handlers.go`'s
`pongWait`/`pingPeriod` are 60s/30s, and the script never sent a Pong, so the
server dropped it on its own unrelated 60-second clock. Coincidentally the
same round number as `RequestTimeout`, which is worth flagging so a future
reader doesn't mistake one 60-second timer for the other - the run's own
`done` timing above is read from `run.json`'s and `GET /runs`' own
timestamps, never from when this script's socket dropped.)

## What was ruled out

- **Not the run's own budget.** `DefaultBudget`'s `MaxTime` is 10 minutes
  (`internal/core/budget.go`); both runs above ended at ~60s, an order of
  magnitude under it. `-rate-bps 8000` over ~60s is at most ~480,000 bytes,
  nowhere near the byte ceiling either.
- **Not a natural end of a real transfer.** 8000 B/s over 1,183,731 bytes is
  ~148s if the whole file needed to move; both runs ended at ~60s having
  reported zero bytes downloaded the entire time.
- **Not a peer-count give-up heuristic.** No code path in `internal/core`
  starts a timer keyed on `peers == 0`; `no_peers` is a reporting label
  (`classifyLiveStall`/`classifyPointFailure`), never an enforcement
  mechanism. A live, fully-available peer (as measured here) is not exempt
  from the same 60-second wall the label's name would suggest is only about
  absent peers.

## What was not settled

The exact error text ffprobe/the bridge produced for this file was not
captured - the run's own event/error detail is only visible over the
`GET /events` WebSocket while a run is live, and both attempts to capture it
here lost the tail of the stream to the script's own Pong bug (see above)
before the terminal event arrived. What is settled instead is timing and
absence: elapsed time pins the 60-second bridge `RequestTimeout` as the
mechanism to within ~1%, and the missing `file_started` event pins the
failing read to `probe.Inspect` (or earlier) rather than to a specific later
capture point. Confirming the literal error string - and whether a later
capture point can independently hit the same wall once a file *has* started -
would need a repeat with a Pong-capable client (or a server-side log line at
the point `processFile` returns its error) and is left to whoever picks up
TOR-219's actual fix.

## What the fix has to satisfy

Whatever TOR-219 changes - a longer or throughput-scaled bridge timeout, a
retry, a different completion test for "nothing captured" - **must be
checked against a throttled-but-live run (this recipe, `-rate-bps` in the
8000-40000 range per RECIPE-194's own notes on what stays observable) in
addition to a no-peer one.** A fix that only special-cases `peers == 0` will
leave this reachable, since peer count was never the actual condition -
request-vs-throughput was.
