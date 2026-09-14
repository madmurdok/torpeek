package web

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TOR-248: WHAT THE ROW SAYS BETWEEN A TICK AND THE FIRST THING THE SWARM
// REPORTS.
//
// The complaint was "я вроде файл выбрал, но закачка не пошла. Или же пошла но
// я не вижу" - a file was ticked and nothing visibly began - and the two
// halves of it have opposite fixes. It was settled by driving a real magnet
// through the real page rather than by reading the code: the tick DID start
// the run (POST /runs/decide returned in 1.8ms and the run_state carrying
// state:"running" and fetching:[0] arrived in the same millisecond as the
// click), and then the page changed NOT ONE CHARACTER for sixty seconds,
// ending on `no_metadata: metadata not received after 1m0s`. The defect is the
// silence, not the start.
//
// WHY THE SILENCE WAS SIXTY SECONDS LONG AND NOT A BUG IN ITSELF, because that
// is the part that looked impossible: a file picker cannot be drawn without
// metadata, and a run cannot fail `no_metadata` if metadata arrived. Both were
// true at once because THE PICKER'S METADATA IS NOT THE RUN'S. The picker
// comes from core.Engine.List, which ends on `defer attachment.Detach()` -
// swarm.Attachment.Detach drops the torrent out of the client and discards its
// pieces - so the run a tick starts calls pool.Attach again and waits for the
// metadata again, bounded by swarm.Config.MetadataTimeout, however long after
// the picker was drawn the person took to decide. Measured on a switchable
// tracker: the listing's announce was answered with one peer at 08:55:17.632,
// the picker was on screen at 08:55:17.638, the tick landed at 08:56:07.964,
// and the RUN'S OWN announce went out 6ms later - a second announce, fifty
// seconds after the first - and was answered with none.
//
// WHAT THE OLD RULE GOT WRONG, which is the one line this ticket changed:
// state.js decided "this run has no metadata yet" from `!entry.name`. On the
// intake-line path that is sound, because the name and the metadata arrive in
// the same metadata_ready. On the TICK path it is false and always was: the
// row has had a confirmed name since needs_action, out of the listing. So the
// one line on the page that would have spoken during the wait was switched off
// on exactly the path that needed it.
//
// THE TWO TESTS BELOW ARE THE TWO ARMS, and they are written to be told apart.
// Put `!entry.name` back into startupWait and TestATickedRowSpeaksWhileItWaits
// fails while TestAnIntakeRunStillSpeaksWhileItWaits stays green - which is
// what makes the pair evidence about the tick path specifically, rather than a
// pair of tests that both go red whenever anything at all is wrong.
//
// IT RUNS THE SHIPPED MODULES. state.js and events.js are read out of the
// embedded FS and driven through the real apply() with real wire messages,
// for the reason eventstate_test.go's own opening note gives: this is a
// wrong-answer trap, not a missing-text one. A rule that reads the wrong field
// still contains every substring a text guard could look for.

// tickFeedbackSample is one reading of what the row would show at one instant:
// the phase state.js says it is in, plus the two strings the status cell and
// its tooltip actually get.
type tickFeedbackSample struct {
	Tag     string `json:"tag"`
	Phase   string `json:"phase"`
	Label   string `json:"label"`
	Title   string `json:"title"`
	Name    string `json:"name"`
	Amber   bool   `json:"amber"`
	HasLive bool   `json:"hasLive"`
}

// tickFeedbackDriver replays a scripted list of wire messages through the real
// apply(), sampling metaLabel/metaTitle/startupWait at scripted instants.
//
// Date.now is stubbed so both of startupWait's clocks are stamped at instants
// this test chooses. That is not a convenience: the second phase's whole
// correctness claim is that it counts from metadata_ready rather than from the
// start of the run, and a real clock cannot tell a correct 2s from an
// incorrect one that happens to be small.
const tickFeedbackDriver = `
import * as S from "./state.js";
import * as E from "./events.js";
import { readFileSync } from "node:fs";

const view = {};
for (const hook of E.VIEW_HOOKS) {
  view[hook] = () => (hook === "socketURL" ? "ws://example.invalid/events" : undefined);
}
E.setView(view);

let clock = 0;
Date.now = () => clock;

const script = JSON.parse(readFileSync(process.argv[2], "utf8"));
const samples = [];

for (const step of script.steps) {
  clock = step.at;
  if (step.message) E.apply(step.message);
  if (step.sample) {
    const entry = S.state.runs.get(script.run);
    const phase = S.startupWait(entry);
    samples.push({
      tag: step.sample,
      phase,
      label: S.metaLabel(entry, step.at),
      title: S.metaTitle(entry, step.at),
      name: entry.name || "",
      // run-table.js's syncRow computes exactly this for the amber styling
      // hook, so the test reads the rule rather than a copy of it.
      amber: !!entry.stall || phase !== "",
      hasLive: S.hasLive(entry),
    });
  }
}

process.stdout.write(JSON.stringify({ samples }));
`

// runTickFeedback writes the two shipped modules and the driver into a temp
// dir, hands node the script, and gives back what the row said at each sample.
func runTickFeedback(t *testing.T, run string, steps []map[string]any) []tickFeedbackSample {
	t.Helper()
	node := requireNode(t)
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	write("package.json", `{"type":"module"}`)
	write("state.js", stateJS(t))
	write("events.js", eventsJS(t))
	write("driver.js", tickFeedbackDriver)

	script, err := json.Marshal(map[string]any{"run": run, "steps": steps})
	if err != nil {
		t.Fatalf("encoding the script: %v", err)
	}
	write("script.json", string(script))

	cmd := exec.Command(node, filepath.Join(dir, "driver.js"), filepath.Join(dir, "script.json"))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("node exited with an error replaying the run: %v\n--- stderr ---\n%s\n"+
			"--- stdout ---\n%s", err, stderr.String(), stdout.String())
	}

	var got struct {
		Samples []tickFeedbackSample `json:"samples"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("node's stdout was not JSON: %v\n%s", err, stdout.String())
	}
	return got.Samples
}

// byTag finds one sample, failing rather than returning a zero value: a
// missing tag means the driver did not run the step, and comparing an empty
// struct against an expectation would report that as a wrong string.
func byTag(t *testing.T, samples []tickFeedbackSample, tag string) tickFeedbackSample {
	t.Helper()
	for _, s := range samples {
		if s.Tag == tag {
			return s
		}
	}
	var tags []string
	for _, s := range samples {
		tags = append(tags, s.Tag)
	}
	t.Fatalf("the driver produced no sample tagged %q; it produced: %s", tag, strings.Join(tags, ", "))
	return tickFeedbackSample{}
}

// TestATickedRowSpeaksWhileItWaits replays the recorded reproduction - the
// exact shape the owner's screen was in - and holds the status cell to saying
// something true at every instant between the tick and the swarm's first word.
//
// The messages are the ones the real server actually sent, trimmed to the keys
// this rule reads. The instants are this test's, for the reason the driver's
// own comment gives.
func TestATickedRowSpeaksWhileItWaits(t *testing.T) {
	const run = "1a3c6477517f9622"
	const source = "magnet:?xt=urn:btih:cd4788efc99fea1a1d724468f73278dbf31d3e2b&dn=tor248clip"

	// The clock is this test's own, in milliseconds, and the spacing is the
	// measured one: the picker drawn, fifty seconds while a person reads it,
	// then a tick whose metadata wait runs the full sixty.
	const (
		picked    = 1_000_000
		ticked    = 1_050_000
		metaIn    = ticked + 60_000
		firstRead = metaIn + 2_000
	)

	samples := runTickFeedback(t, run, []map[string]any{
		{"at": picked, "message": map[string]any{
			"type": "needs_action", "run": run, "name": "tor248clip",
			"infohash": "cd4788efc99fea1a1d724468f73278dbf31d3e2b",
			"videos": []map[string]any{
				{"index": 0, "path": "tor248clip/alpha.mkv", "length": 2097152},
				{"index": 1, "path": "tor248clip/beta.mkv", "length": 2097152},
			},
			"files": []map[string]any{
				{"index": 0, "path": "tor248clip/alpha.mkv", "length": 2097152},
				{"index": 1, "path": "tor248clip/beta.mkv", "length": 2097152},
			},
		}},
		{"at": picked, "message": map[string]any{
			"type": "run_state", "run": run, "state": "needs-action", "source": source,
			"name": "tor248clip", "infohash": "cd4788efc99fea1a1d724468f73278dbf31d3e2b",
			"tickable": true,
		}, "sample": "parked"},

		// The tick. Both of these arrived in the same millisecond as the
		// click in the recorded run.
		{"at": ticked, "message": map[string]any{
			"type": "run_state", "run": run, "state": "queued", "source": source,
			"name": "tor248clip", "tickable": true, "ticked": []int{0},
			"narrowable": []int{0}, "queue_position": 1, "count": 3,
		}},
		{"at": ticked, "message": map[string]any{
			"type": "run_state", "run": run, "state": "running", "source": source,
			"name": "tor248clip", "tickable": true, "ticked": []int{0},
			"fetching": []int{0}, "count": 3,
		}, "sample": "just-ticked"},

		// The silence. Nothing is applied here at all - these are the ticker's
		// own redraws, which is the whole point: the row has to keep speaking
		// with no message to prompt it.
		{"at": ticked + 1_000, "sample": "one-second-in"},
		{"at": ticked + 7_000, "sample": "seven-seconds-in"},
		{"at": ticked + 59_000, "sample": "just-before-the-deadline"},

		{"at": metaIn, "message": map[string]any{
			"type": "metadata_ready", "run": run, "name": "tor248clip",
			"infohash": "cd4788efc99fea1a1d724468f73278dbf31d3e2b", "selected": []int{0},
			"videos": []map[string]any{
				{"index": 0, "path": "tor248clip/alpha.mkv", "length": 2097152},
				{"index": 1, "path": "tor248clip/beta.mkv", "length": 2097152},
			},
			"files": []map[string]any{
				{"index": 0, "path": "tor248clip/alpha.mkv", "length": 2097152},
				{"index": 1, "path": "tor248clip/beta.mkv", "length": 2097152},
			},
		}, "sample": "metadata-in"},
		{"at": metaIn + 2_000, "sample": "two-seconds-after-metadata"},

		// The engine's first heartbeat, which is the swarm reporting for
		// itself - peers, seeds, a real availability reading - and the moment
		// this page must stop claiming to be waiting for anything.
		{"at": firstRead, "message": map[string]any{
			"type": "progress", "run": run, "file": 0,
			"frames_done": 0, "frames_total": 0, "downloaded": 0,
			"peers": 2, "seeds": 1, "elapsed_ms": 2000,
			"swarm": map[string]any{"copies_per_piece": 1, "pieces": 32, "unavailable": 0},
		}, "sample": "first-heartbeat"},
	})

	// A PARKED ROW CLAIMS NOTHING. Nothing is fetching; a row waiting for a
	// person is not waiting for the swarm, and saying so would be the same
	// kind of untruth in the other direction.
	parked := byTag(t, samples, "parked")
	if parked.Phase != "" || parked.Label != "" {
		t.Errorf("a needs-action row is in phase %q saying %q - it is waiting for a PERSON, "+
			"and nothing has been asked of the swarm", parked.Phase, parked.Label)
	}

	// THE ROW HAS A CONFIRMED NAME FOR THE WHOLE OF THE WAIT, and that is the
	// trap: it is what the old rule read as proof the metadata had arrived.
	// Asserted rather than assumed, because if needs_action ever stopped
	// carrying the name, this test would go green for a reason that has
	// nothing to do with the rule it is about.
	for _, tag := range []string{"just-ticked", "one-second-in", "just-before-the-deadline"} {
		if got := byTag(t, samples, tag).Name; got != "tor248clip" {
			t.Fatalf("at %s the row's name is %q, not the one needs_action gave it - this test "+
				"only means anything while the name IS on screen during the wait", tag, got)
		}
	}

	// WITHIN A SECOND OF THE TICK the row says a pass has begun, and says it
	// specifically enough to name what is being waited for.
	start := byTag(t, samples, "just-ticked")
	if start.Phase != "metadata" {
		t.Errorf("the instant the tick was accepted the row is in phase %q, want %q - the run "+
			"has taken the slot and is inside pool.Attach, which reports nothing until the "+
			"metadata lands or the deadline does", start.Phase, "metadata")
	}
	if start.Label != "waiting for metadata, 0s" {
		t.Errorf("the status cell reads %q the instant the tick was accepted, want %q",
			start.Label, "waiting for metadata, 0s")
	}
	if !start.Amber {
		t.Error("the status line is not marked for --warn - a wait that reads in the same quiet " +
			"ink as \"4 of 20 frames\" is the silence this ticket is about, one shade lighter")
	}

	// AND IT KEEPS SAYING IT, with a duration that moves. A line that appears
	// once and then stands still is indistinguishable from one that stopped
	// being tracked - refreshStallDurations exists for exactly this and only
	// redraws the phases startupWait names.
	for _, want := range []struct{ tag, label string }{
		{"one-second-in", "waiting for metadata, 1s"},
		{"seven-seconds-in", "waiting for metadata, 7s"},
		{"just-before-the-deadline", "waiting for metadata, 59s"},
	} {
		if got := byTag(t, samples, want.tag).Label; got != want.label {
			t.Errorf("at %s the status cell reads %q, want %q - the duration has to keep "+
				"climbing through a minute in which no message arrives at all",
				want.tag, got, want.label)
		}
	}

	// NOTHING IN ANY OF IT CLAIMS PROGRESS. No peer has answered, so the row
	// must not say anything a person could read as bytes arriving.
	for _, s := range samples {
		if s.Tag == "first-heartbeat" {
			continue
		}
		if s.HasLive {
			t.Errorf("at %s the row already has a live reading - nothing had reported yet", s.Tag)
		}
		for _, banned := range []string{"frames", "peers connected", "%"} {
			if strings.Contains(s.Label, banned) {
				t.Errorf("at %s the status cell reads %q, which contains %q - a run with no "+
					"peers yet must not claim progress", s.Tag, s.Label, banned)
			}
		}
	}

	// THE SECOND PHASE, and its clock is the point. metadata_ready is the
	// first word the swarm has said about this run; what follows it is the
	// engine opening the file, whose own ceiling is a different deadline
	// (bridge.Config.RequestTimeout over probe.Inspect - TOR-219, TOR-243).
	metaIn2 := byTag(t, samples, "metadata-in")
	if metaIn2.Phase != "opening" {
		t.Errorf("the instant metadata_ready arrived the row is in phase %q, want %q",
			metaIn2.Phase, "opening")
	}
	if metaIn2.Label != "metadata in, nothing read yet, 0s" {
		t.Errorf("the status cell reads %q when the metadata lands, want %q",
			metaIn2.Label, "metadata in, nothing read yet, 0s")
	}

	// A SINGLE CLOCK FOR BOTH PHASES IS THE WRONG ANSWER THIS CATCHES. The
	// metadata wait ran sixty seconds; reusing runningSince here would read
	// "1m 02s" and say the first read had been outstanding for a minute when
	// it had been asked for two seconds ago.
	after := byTag(t, samples, "two-seconds-after-metadata")
	if after.Label != "metadata in, nothing read yet, 2s" {
		t.Errorf("two seconds after the metadata landed the status cell reads %q, want %q - "+
			"the second phase counts from metadata_ready, never from the start of the run",
			after.Label, "metadata in, nothing read yet, 2s")
	}
	if strings.Contains(after.Title, "waiting for the torrent's own metadata") {
		t.Errorf("the tooltip still describes the metadata wait after the metadata arrived: %q",
			after.Title)
	}

	// AND IT STANDS DOWN THE MOMENT THE SWARM REPORTS FOR ITSELF. The six live
	// columns and, where there is one, a Stall reading say more than either
	// phrase could, and two things describing the same silence would be one
	// too many.
	live := byTag(t, samples, "first-heartbeat")
	if live.Phase != "" {
		t.Errorf("the row is still in phase %q after a heartbeat carrying peers:2 seeds:1 - "+
			"the wait is over and the live columns are the better answer", live.Phase)
	}
	if !live.HasLive {
		t.Error("the heartbeat did not give the row a live reading, so this arm proves nothing")
	}
}

// TestAnIntakeRunStillSpeaksWhileItWaits is the NEIGHBOURING ARM, and it is
// here to stay green.
//
// A run started from the intake line has no picker, no needs_action and
// therefore no confirmed name until its own metadata_ready - which is the one
// shape the rule TOR-248 replaced got right. Holding it green is what makes
// the test above evidence about the TICK path rather than about the metadata
// wait in general: put `!entry.name` back into startupWait and this one still
// passes while that one fails.
func TestAnIntakeRunStillSpeaksWhileItWaits(t *testing.T) {
	const run = "intake01"
	const source = "magnet:?xt=urn:btih:cd4788efc99fea1a1d724468f73278dbf31d3e2b&dn=tor248clip"
	const started = 2_000_000

	samples := runTickFeedback(t, run, []map[string]any{
		{"at": started, "message": map[string]any{
			"type": "run_state", "run": run, "state": "queued", "source": source,
			"provisional_name": "tor248clip", "queue_position": 1, "reset": true,
		}},
		{"at": started, "message": map[string]any{
			"type": "run_state", "run": run, "state": "running", "source": source,
			"provisional_name": "tor248clip",
		}, "sample": "just-started"},
		{"at": started + 11_000, "sample": "eleven-seconds-in"},
	})

	start := byTag(t, samples, "just-started")
	if start.Name != "" {
		t.Fatalf("the intake row already has a confirmed name (%q) - this arm only tells the "+
			"two paths apart while it does not", start.Name)
	}
	if start.Phase != "metadata" || start.Label != "waiting for metadata, 0s" {
		t.Errorf("an intake run reads phase %q / %q the instant it starts, want %q / %q",
			start.Phase, start.Label, "metadata", "waiting for metadata, 0s")
	}
	if got := byTag(t, samples, "eleven-seconds-in").Label; got != "waiting for metadata, 11s" {
		t.Errorf("eleven seconds into an intake run's metadata wait the status cell reads %q, "+
			"want %q", got, "waiting for metadata, 11s")
	}
}
