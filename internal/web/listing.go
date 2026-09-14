package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/madmurdok/torpeek/internal/cache"
	"github.com/madmurdok/torpeek/internal/core"
	"github.com/madmurdok/torpeek/internal/manifest"
	"github.com/madmurdok/torpeek/internal/output"
	"github.com/madmurdok/torpeek/internal/swarm"
)

// RunSummary is one row of GET /runs: enough for a panel to show a run and
// open it, not everything the run produced - that stays a separate, per-run
// request, which is what keeps this listing cheap (see walkRuns).
type RunSummary struct {
	// ID is the registry id (TOR-53) this process minted when the run was
	// accepted. Present only for a run this process still holds live -
	// queued, running, or one of its last ten finished (keepFinishedRuns). A
	// row found only on disk has none: nothing ever minted one for it, and
	// nothing needs one - InfoHash plus Params already says where it lives.
	ID string `json:"id,omitempty"`

	// State is one of RunState's values, present only for a live entry.
	// cache.Run does not record how a run ended - completed, budget-stopped,
	// cancelled - only what it covered, so a disk-only row has no honest
	// state to report here. Files and Complete answer the question a panel
	// actually needs ("is the result whole") without one.
	State string `json:"state,omitempty"`

	Source string `json:"source,omitempty"`
	// Name is the torrent's own confirmed name - a disk record's, or a live
	// entry's own metadata pass (RunInfo.Name, TOR-117) - never a guess.
	// Empty for exactly the states that have not learned it yet: queued,
	// and running before its own metadata has arrived.
	Name string `json:"name,omitempty"`
	// ProvisionalName is a display name read off a magnet's own dn=
	// parameter (TOR-117, swarm.MagnetDisplayName), offered only when there
	// is nothing more trustworthy yet - set here exactly when Name is empty,
	// never alongside it, so a client need not choose between the two
	// itself. It exists for the row a person watches longest in the worst
	// case: a magnet whose metadata is slow, or a torrent with no peers,
	// sits with nothing confirmed for as long as
	// swarm.Config.MetadataTimeout allows, and the row said nothing at all
	// for that whole stretch before this.
	//
	// It is NOT confirmed. A magnet's dn= is whatever the person who made
	// the link typed, not anything the torrent's own metadata has agreed
	// to - the two can disagree, and Name is what wins once it arrives. A
	// client must keep this visibly distinct from Name (app.js's rowName
	// rendering marks it, and logs the correction if the confirmed name
	// turns out to differ) rather than let it silently pass for verified. A
	// .torrent source never has one - MagnetDisplayName only ever answers
	// for a magnet - so this stays empty for one exactly as it always has.
	ProvisionalName string `json:"provisional_name,omitempty"`
	InfoHash        string `json:"infohash,omitempty"`
	// Params is the run's parameters directory name (core.ParamsKey) - the
	// other half of where it lives on disk, alongside InfoHash. Present
	// whenever this row has a disk record behind it, whether disk-only or
	// merged with a live entry; empty for a live entry with no disk record
	// yet.
	Params string `json:"params,omitempty"`

	// Files is how many video files the torrent held, and Complete how many
	// of them came out with a whole frame set - both read straight from
	// run.json's own Videos and Complete. A live entry with no disk record
	// yet reports zero for both: the registry never counts files itself,
	// only the record a run leaves on disk does.
	Files    int `json:"files"`
	Complete int `json:"complete"`
	// Selected is how many files were ever asked for in this directory
	// (cache.Run.SelectedCount) - Partial's denominator, deliberately not
	// Files. A torrent with six files where three were chosen and all three
	// finished has Complete == Selected < Files: that is Done, and comparing
	// against Files instead would call it Partial for no reason a person
	// asked for. Zero alongside a zero Files means the same thing zero Files
	// already means: no disk record merged in yet.
	Selected int `json:"selected"`

	// FramesDone/FramesTotal are a disk record's own "frames landed out of
	// frames planned" (TOR-123's definition, TOR-257's own reason for
	// adding this) - the same figure a live run's own event stream already
	// lets a page compute for itself, frame by frame (events.js's
	// applyFrameProgress), but read here straight off what a finished run
	// wrote to disk, for a row this process never watched live: a page
	// loaded fresh, or one that reconnects after the run it was watching
	// already ended.
	//
	// POINTERS, DELIBERATELY, the same reason Priority above is one: a run
	// whose record predates cache.Run.Plan (Plan.Count reads back 0) or
	// whose Selected/Videos name nothing has genuinely nothing to report,
	// which is a different fact from a run that asked for and captured zero
	// frames. omitempty on a plain 0 would erase the one real "zero frames
	// asked" answer this field could ever have; a nil pointer says "absent"
	// without needing one.
	//
	// PER FILE, EACH SELECTED FILE COUNTS Plan.Count TOWARD FramesTotal, and
	// - for a file in Complete - Plan.Count toward FramesDone too: a file is
	// only ever added to Complete when core.processFile's own count of
	// produced frames equals the full plan (engine.go, "produced ==
	// len(points)"), so a complete file's own manifest never needs opening
	// to know it captured every point it was asked for. A selected file NOT
	// in Complete is read for real (frameCounts, below) rather than assumed
	// to have captured nothing - a run stopped by its own time or traffic
	// ceiling partway through a file still has real frames on disk for it,
	// and reporting zero there would be exactly the "0 of 0" this field
	// exists to avoid guessing.
	FramesDone  *int `json:"frames_done,omitempty"`
	FramesTotal *int `json:"frames_total,omitempty"`

	Err string `json:"error,omitempty"`

	// When orders the list: a live entry's most recent lifecycle timestamp
	// (ended, else started, else queued), or a disk row's created_at.
	When time.Time `json:"when"`

	// Live is this row's most recent live swarm reading - see the Live
	// type's own doc for exactly which rows get one and why "having a
	// client" is judged by more than State alone.
	Live *Live `json:"live,omitempty"`

	// Priority is the level this row waits at (runs.go's Priority, TOR-140),
	// and QueuePosition its 1-based place in the queue as the server
	// actually holds it.
	//
	// A POINTER for the level and a plain int for the position, and the
	// difference is not an accident. PriorityNormal is zero and is a real
	// answer, so omitempty on an int would erase exactly the commonest one -
	// a client could not tell "normal" from "this row has no priority",
	// which is the distinction that decides whether it draws a control at
	// all. Zero is NOT a real position: the queue is 1-based and "not
	// waiting" is the only thing zero can mean, so omitempty says it
	// perfectly.
	//
	// Both are present for exactly the rows whose priority still decides
	// something (RunState.queueable): queued, and parked waiting for a file
	// selection - though a parked row holds no position while it waits, so
	// it carries a level and no place. A running, finished or disk-only row
	// carries neither. That is the same absent-is-not-zero line Live draws,
	// for the same reason: a running torrent reported at "priority normal,
	// position 0" would read as a standing in a queue it has already left.
	//
	// TOR-139's Queue column had to DERIVE this, ranking queued rows by
	// their own reported queued time, because the queue was strict FIFO and
	// no priority existed to report. Reporting it is what lets the derived
	// version be deleted rather than kept alongside - the two would disagree
	// the first time anybody reordered anything.
	Priority      *int `json:"priority,omitempty"`
	QueuePosition int  `json:"queue_position,omitempty"`

	// Arrival is "this was the Nth torrent added to this server", 1-based,
	// and it is the figure the Queue column shows (TOR-156). It is NOT
	// QueuePosition under another name - see runEntry.arrival for the full
	// three-way distinction - and the two are reported side by side here
	// precisely so that nothing downstream has to guess which of them a
	// single number was meant to be. TOR-153 merged two bars that said the
	// same thing; this is the opposite trap, two facts that look like one,
	// and the answer is to name both rather than to ship one number twice.
	//
	// Present for every LIVE row in every state - queued, running, parked,
	// done, failed, cancelled - which is the whole change: before this,
	// the queue column had something to say only about a row still waiting,
	// and at the shipped queue width of 5 (TOR-149) almost nothing ever is.
	//
	// Absent, not zero, for a row found only on disk: the counter is this
	// process's own, so a run from a previous process was never handed one
	// (runEntry.arrival says why per-process is the only honest scope for
	// it). Zero is not a real ordinal - the count is 1-based - so omitempty
	// says "no ordinal" exactly, the same way it does for QueuePosition
	// above and for every other absent-is-not-zero field on this type.
	Arrival int `json:"arrival,omitempty"`
}

// Live is one row's most recent live reading: peers, seeds, both speeds and
// the availability reading, from the run's own core.Progress heartbeats
// (runEntry.applyProgress).
//
// Present only for a row with an actual client that has spoken at least
// once - the run's first heartbeat - and absent, not zeroed, for every row
// without one: a queued or needs-action row has no client yet, a disk-only
// row never will, and a live row still waiting on its first heartbeat has
// nothing to report either (TOR-136). A queued torrent showing 0 peers and
// 0 KB/s would be indistinguishable from a running torrent that found
// nobody, and those are opposite situations - one is waiting its turn, the
// other is the pain a person actually watches for. This project has now
// drawn that same "absent, not zero" line five times: TOR-119 for claimed
// pieces, TOR-111 for reach, TOR-135 for availability, TOR-134 for rates,
// and wire.go's progress event itself (TOR-147) - this is the sixth, at the
// listing rather than the event stream. TOR-179 makes seven, on
// manifest.Frame.ByteRanges - the manifest side of the very field TOR-119
// drew the line for in run.json. TOR-180 makes EIGHT, on the torrent's whole
// file list: cache.Run.Files, core.MetadataReady.Files and the "files" key
// wire.go adds to metadata_ready and server.go to needs_action are all nil
// or absent for "cannot say" and never rendered as an empty array, because a
// replay of a run recorded before that field existed would otherwise report
// a torrent holding no files at all - and no torrent does.
//
// THIS LISTING DELIBERATELY DOES NOT CARRY THAT LIST, which is worth saying
// beside the tally so the next reader does not go looking. RunSummary is one
// row of a fifty-row response and stops at "enough to show a run and open
// it" (see its own doc, and walkRuns): fifty torrents' worth of paths is
// exactly the per-run detail that is paid for on expansion instead. The
// file list reaches a row's detail on the run's own event stream, which
// every state that knows one already publishes - metadata_ready live, the
// replayed metadata_ready a disk row's reopen produces, needs_action for a
// parked one.
//
// Kept as one struct rather than five independent optional fields because
// Peers/Seeds/DownloadBps/UploadBps/Swarm all arrive together on one
// heartbeat (core.Progress): a row either has a reading or it does not, and
// a client should only have to ask once, the same reasoning FileSet.Reach
// groups a claim's fields under one pointer for.
type Live struct {
	Peers int `json:"peers"`
	Seeds int `json:"seeds"`
	// DownloadBps/UploadBps are absent, not zero, before the run's second
	// heartbeat - wire.go's identical field on the progress event follows
	// the identical rule for the identical reason
	// (core.Progress.DownloadRate's own doc): a rate with no interval
	// behind it yet is unknown, not measured at zero.
	DownloadBps *float64 `json:"download_bps,omitempty"`
	UploadBps   *float64 `json:"upload_bps,omitempty"`
	// Swarm is nil until the swarm has answered at all, independently of
	// Peers/Seeds already being known - a connected peer is not yet a peer
	// that has said what it holds (swarm.Torrent.Availability's own doc,
	// core.Progress.Swarm's own doc, wire.go's identical "swarm" key on the
	// progress event added by TOR-147).
	Swarm *Availability `json:"swarm,omitempty"`

	// Stall is why this run is getting nowhere and for how long, or absent
	// when it is progressing (TOR-141). Filled by runEntry.applyProgress
	// from the same heartbeat the rest of Live comes from, so a page that
	// has only just loaded reads it out of GET /runs rather than waiting for
	// the next WebSocket progress event.
	Stall *Stall `json:"stall,omitempty"`
}

// Stall mirrors wire.go's "stall" object on the progress event (TOR-141)
// field for field, the same way Availability mirrors "swarm" - so a client
// reads a stall reading the same way whichever endpoint it came from.
type Stall struct {
	// Code is one of core's own ErrorCode strings (CodeNoPeers,
	// CodeUnavailable, CodeNoMetadata, CodeReadStalled) - the same
	// vocabulary Err above already carries for a failed run, so a client
	// reading this needs no second lookup table.
	Code string `json:"code"`
	// SinceMS is how long - continuously, not merely "as of ever" - this
	// exact code has explained no progress. See core.Progress.Stall's own
	// doc for the rule that keeps it from restarting on every heartbeat that
	// merely repeats the same finding.
	SinceMS int64 `json:"since_ms"`
}

// renderStall turns a core reading into the wire shape, or nil when the run
// is progressing - core.Progress.Stall's own "absent, not zero" rule,
// carried through rather than re-decided here, the same way
// renderAvailability carries Progress.Swarm's identical rule.
func renderStall(s *core.Stall) *Stall {
	if s == nil {
		return nil
	}
	return &Stall{Code: string(s.Code), SinceMS: s.Since.Milliseconds()}
}

// Availability mirrors wire.go's "swarm" object on the progress event
// (TOR-147) field for field, so a client reads copies-per-piece the same way
// whichever endpoint it came from.
type Availability struct {
	// CopiesPerPiece is copies PER PIECE, not a percentage, and commonly
	// exceeds 1.0 - core.SwarmAvailability's own unit, named here the same
	// way so the two endpoints cannot disagree about what the number means.
	CopiesPerPiece float64 `json:"copies_per_piece"`
	Unavailable    int     `json:"unavailable"`
	Pieces         int     `json:"pieces"`
}

// renderAvailability turns a core reading into the wire shape, or nil when
// there is nothing to report yet - core.Progress.Swarm's own "unknown, not
// zero" rule, carried through rather than re-decided here.
func renderAvailability(a *core.SwarmAvailability) *Availability {
	if a == nil {
		return nil
	}
	return &Availability{CopiesPerPiece: a.CopiesPerPiece, Unavailable: a.Unavailable, Pieces: a.NumPieces}
}

// Partial reports whether this row's selection is short of complete - a
// selected file with no frames, not merely a torrent with unselected files
// left over. Judged from counts alone, on purpose (TOR-72): cache.Run does
// not record how a run ended, so there is no run state to ask instead, and a
// disk-only row has no state to invent one for. Zero Selected reads as not
// partial for the same reason it reads as not done: a row with no merged
// disk record yet has nothing here to call either one.
//
// This is the one place that rule is written (TOR-80), by way of partial()
// below, which TOR-87 pulled out so the run_state message a page's socket
// gets when a run finishes (server.go's pump) can ask the identical
// question without a RunSummary to ask it of - carrying it as a second,
// hand-written comparison there would be exactly the two-copies problem
// TOR-80 closed for app.js.
func (r RunSummary) Partial() bool {
	return partial(r.Complete, r.Selected)
}

// partial is Partial()'s comparison, factored out to stay the only place it
// is written even though TOR-87 needs to ask it from outside a RunSummary
// (see that method's doc, and server.go's pump).
func partial(complete, selected int) bool {
	return selected > 0 && complete < selected
}

// MarshalJSON adds a "partial" field to RunSummary's JSON, computed from
// Partial() rather than left for a reader to derive from Selected and
// Complete. That is the whole point of TOR-80: the two counts alone do not
// settle anything, Partial()'s comparison does, and shipping only the counts
// is exactly what let app.js's isPartial() become a second, silently
// driftable copy of that comparison. Aliasing RunSummary rather than adding
// a stored Partial field is deliberate: `alias` has RunSummary's fields and
// struct tags but none of its methods, so encoding it falls through to the
// default struct encoding instead of recursing back into this method, and
// there is no second field for listRuns to remember to keep in sync with
// Selected/Complete - Partial() alone stays the only place the comparison is
// written.
//
// A LIVE ROW CAN NOW ANSWER TRUE HERE, which it could not before TOR-162.
// Selected and Complete are still only ever non-zero once listRuns has
// merged a disk record in, but that merge no longer waits for a final state,
// so a top-up in flight against a half-finished set reports partial: true
// beside state: "running". That is the set's own honest standing - those are
// the very frames the run is reusing - and it does not become a badge:
// app.js reads "partial" only for a row already done (badgeState), so what a
// person sees while a run is going still comes from the run's own state. A
// consumer that branched on partial without reading state beside it was
// already wrong about a disk row, which has no state at all. TOR-80
// left one gap here, closed by TOR-87 in server.go's pump rather than in
// this method: the page also learns of a run's state over the WebSocket
// (run_state records), and until TOR-87 run_state carried neither count, so
// a run that went running -> done while a page was open kept whatever
// "partial" this response had last reported until that page's next
// GET /runs. Closing it here would
// have meant this method reaching into the registry and the filesystem for
// an entry it is never handed - the fix belongs where run_state itself is
// built, once that message's own entry has reached a final state and (per
// this package's normal merge rule) named exactly one disk record.
func (r RunSummary) MarshalJSON() ([]byte, error) {
	type alias RunSummary
	return json.Marshal(struct {
		alias
		Partial bool `json:"partial"`
	}{alias: alias(r), Partial: r.Partial()})
}

// diskRun is one run.json found under OutputRoot, read with cache.LoadRun -
// the same parser a live run's own cache hit uses, so a listing and a cache
// hit never disagree about what counts as a usable record.
type diskRun struct {
	InfoHash, Params, Name, Source string
	Files, Complete, Selected      int
	CreatedAt                      time.Time
	// FramesDone/FramesTotal/FramesOK are frameCounts' own answer for this
	// one paramDir - see RunSummary's own fields for what they mean and why
	// they are not merged, unlike Selected/Complete above, across a
	// torrent's several result sets: a diskRun IS one result set.
	FramesDone, FramesTotal int
	FramesOK                bool
}

// listRuns answers GET /runs: the registry's live and recently finished runs
// (Server.snapshot), plus every run the walk finds under OutputRoot that the
// registry does not already account for - merged so a run that is both live
// and already on disk appears once.
//
// THE MERGE KEY IS THE INFOHASH, AT ANY STATE, and TOR-162 is the ticket that
// took the word "final" out of it. The rule used to be that a live entry
// merged only once it had FINISHED, on the reasoning that a queued or running
// entry has not written a record yet and must never be hidden behind a stale
// one. That was true for as long as a live run always PRECEDED its own
// record. Three things break it, and all three predate the ticket:
//
//   - a TOP-UP (TOR-152) spends its whole life non-final against a directory
//     that already has a record - that is what a top-up IS;
//   - a REGENERATE (TOR-68) is an ordinary run started against a torrent that
//     already has at least one set on disk;
//   - a REOPEN (TOR-55) replays a record that is on disk by definition, and
//     RunReplaying is not final either.
//
// In every one of them the same torrent was listed twice for the duration of
// the run. It is a LATENT BUG rather than a regression: TOR-54's own test
// (the ancestor of TestALiveRunAgainstAnExistingRecordIsStillOneRow) asserted
// the two rows as intended behaviour from the day this function was written,
// and top-up only made the shape easy to hit rather than introducing it.
//
// Dropping finality is safe because the merge has never been a merge of
// EQUALS: everything that identifies the row - id, state, error, the live
// reading, When - is the live entry's, and only Params, the three counts and
// (since this ticket) a name the live entry does not have yet come off disk.
// A merged row cannot hide a live run; it can only tell that live run which
// directory it is filling and what is already in it, which for a top-up is
// exactly the truth a person is watching for.
//
// What it CANNOT do is know which set a non-final entry will write. A live
// entry knows its infohash only after metadata_ready and never knows its
// params at all - this package is a client of the event stream, not a second
// place core.ParamsKey is computed (ARCHITECTURE.md) - so "same torrent, same
// params" is not a key that exists on this side of the join. The considered
// alternative was to have the top-up path MARK its entry with the set it was
// launched against; it was declined because it answers only one of the three
// shapes above (a regenerate and a fresh run have no set to be marked with),
// which would leave the invariant half-held in the listing and half-held in
// the page - the exact split this ticket exists to close. So the one guess
// this makes is that a non-final entry against a torrent with exactly ONE set
// on disk is filling that set. It fails toward one row rather than two, and
// it self-corrects: a run that turns out to have written a sibling set leaves
// two directories behind, and the next listing reports both.
//
// One window stays open and cannot be closed here: an entry that has not
// learned its infohash yet - a fresh run, queued or running before its own
// metadata_ready - has no key at all, so a torrent added a second time from
// scratch is two rows until its metadata arrives. app.js's liveRowFor had the
// identical hole for the identical reason (it skipped any entry with no
// infohash), so nothing was lost by deleting it; closing this one means
// keying on the SOURCE, which two different requests can legitimately share.
//
// When an infohash names more than one directory - different capture plans of
// the same torrent - merging is skipped rather than guessed: the live entry is
// listed without Files or Complete, and every one of those disk directories is
// listed too. That is the one case a run can still show up twice, it is
// TOR-54's own deliberate decision, and listing both is safer than silently
// merging with the wrong one.
//
// consumed also guards the second thing an unconditional key could do: two
// live entries for one infohash (two tabs topping up the same set, say) can
// each want the same record, and only the first - oldest, since s.order is
// oldest-first - takes it. Those are still two rows, because they are two real
// runs; merging live entries with EACH OTHER would hide one, which is a
// different and worse failure than showing both.
func (s *Server) listRuns() []RunSummary {
	live := s.snapshot()
	disk := walkRuns(s.cfg.OutputRoot)

	byHash := make(map[string][]int, len(disk))
	for i, d := range disk {
		byHash[d.InfoHash] = append(byHash[d.InfoHash], i)
	}
	consumed := make([]bool, len(disk))

	out := make([]RunSummary, 0, len(live)+len(disk))
	for _, info := range live {
		row := RunSummary{
			ID: info.ID, State: string(info.State), Source: info.Source,
			Name: info.Name, InfoHash: info.InfoHash, Err: info.Err, When: liveWhen(info),
			// Live comes straight off the registry entry's own last
			// heartbeat (runEntry.applyProgress) - never recomputed here,
			// and never touched by the disk merge below, which only ever
			// fills in Files/Complete/Selected/Params/Name from a finished
			// run's own record. A merged row's Live is still the run's own
			// live reading, exactly as before the merge.
			Live: info.Live,
			// TOR-156: unconditional, where the queue's own two fields below
			// are not. Every live entry has an ordinal and keeps it for as
			// long as this process holds the row; only a disk-only row, which
			// never passed through this loop, goes without.
			Arrival: info.Arrival,
		}
		// TOR-140: the queue's own two fields, on exactly the rows the queue
		// still has something to say about - see RunSummary.Priority for why
		// one of them is a pointer and the other is not.
		if info.State.queueable() {
			level := int(info.Priority)
			row.Priority = &level
			row.QueuePosition = info.QueuePosition
		}
		if info.InfoHash != "" {
			if idxs := byHash[info.InfoHash]; len(idxs) == 1 && !consumed[idxs[0]] {
				d := disk[idxs[0]]
				// The live entry's own confirmed name WINS, where before this
				// ticket the record's always did. Both are confirmed - a disk
				// record's name was written by a completed metadata pass, so
				// neither is a guess (TOR-117's distinction) - but they are
				// two readings of one torrent and the live one is this
				// process's own, taken now. The record still answers for the
				// rows that have nothing: a queued top-up has no name of its
				// own until its metadata arrives, and before this ticket no
				// non-final row ever reached this branch to be given one.
				if row.Name == "" {
					row.Name = d.Name
				}
				row.Params = d.Params
				row.Files, row.Complete, row.Selected = d.Files, d.Complete, d.Selected
				if d.FramesOK {
					done, total := d.FramesDone, d.FramesTotal
					row.FramesDone, row.FramesTotal = &done, &total
				}
				if row.Source == "" {
					row.Source = d.Source
				}
				consumed[idxs[0]] = true
			}
		}
		// TOR-117: whatever is left with nothing confirmed - queued, or
		// running before its own metadata has arrived - gets a magnet's own
		// dn= instead, visibly marked provisional rather than passed off as
		// the row's real Name (see RunSummary.ProvisionalName).
		if row.Name == "" {
			if dn, ok := swarm.MagnetDisplayName(row.Source); ok {
				row.ProvisionalName = dn
			}
		}
		out = append(out, row)
	}

	for i, d := range disk {
		if consumed[i] {
			continue
		}
		row := RunSummary{
			Source: d.Source, Name: d.Name, InfoHash: d.InfoHash, Params: d.Params,
			Files: d.Files, Complete: d.Complete, Selected: d.Selected, When: d.CreatedAt,
		}
		if d.FramesOK {
			done, total := d.FramesDone, d.FramesTotal
			row.FramesDone, row.FramesTotal = &done, &total
		}
		out = append(out, row)
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].When.After(out[j].When) })
	return out
}

// liveWhen is the one timestamp a panel shows for a live entry: the most
// recent thing that has happened to it.
func liveWhen(info RunInfo) time.Time {
	switch {
	case !info.EndedAt.IsZero():
		return info.EndedAt
	case !info.StartedAt.IsZero():
		return info.StartedAt
	default:
		return info.QueuedAt
	}
}

// walkRuns finds every run.json under root and reads it with cache.LoadRun.
//
// IT USED TO OPEN ONLY run.json, ONE PER RUN DIRECTORY, and that half of
// this comment is now history rather than the rule: run.json alone answers
// name, infohash, when, file count and completeness (Videos and Complete)
// with no further reads, but not the frame counts TOR-257 added
// (RunSummary.FramesDone/FramesTotal) - a file NOT in Complete has no
// number anywhere but its own manifest, and there is no honest way to
// report "how far did the part that did not finish get" without reading it.
// frameCounts below is what opens those, and only those: a fully done run
// (every selected file in Complete) still costs nothing beyond run.json,
// because a complete file's own count is Plan.Count by the engine's own
// definition of "complete" (core.processFile, "produced == len(points)") -
// the manifest read is spent only on the file that actually needs it.
//
// root is a user's directory, not something only this process writes into:
// a directory that is not a run - malformed JSON, a half-written record
// (LoadRun already treats a version mismatch as a miss), an unrelated folder
// someone parked there - is skipped rather than failing the whole request.
func walkRuns(root string) []diskRun {
	if root == "" {
		return nil
	}

	hashDirs, err := os.ReadDir(root)
	if err != nil {
		return nil
	}

	var out []diskRun
	for _, hashDir := range hashDirs {
		if !hashDir.IsDir() {
			continue
		}
		paramDirs, err := os.ReadDir(filepath.Join(root, hashDir.Name()))
		if err != nil {
			continue
		}
		for _, paramDir := range paramDirs {
			if !paramDir.IsDir() {
				continue
			}
			dir := filepath.Join(root, hashDir.Name(), paramDir.Name())
			run, ok := cache.LoadRun(dir)
			if !ok {
				continue
			}
			done, total, framesOK := frameCounts(run, output.Layout{Root: root, InfoHash: run.InfoHash, Params: paramDir.Name()})
			out = append(out, diskRun{
				InfoHash: run.InfoHash, Params: paramDir.Name(),
				Name: run.Name, Source: run.Source,
				Files: len(run.Videos), Complete: len(run.Complete),
				Selected:   run.SelectedCount(),
				CreatedAt:  run.CreatedAt,
				FramesDone: done, FramesTotal: total, FramesOK: framesOK,
			})
		}
	}
	return out
}

// frameCounts is one result set's own "frames landed out of frames planned"
// (TOR-123's definition), read from what layout's run directory actually
// holds rather than estimated from Complete/Selected alone.
//
// ok=false is "this record has nothing to report", never "zero frames" -
// the two are different facts, exactly as they are for every other
// absent-is-not-zero field this package already draws the line for (see
// RunSummary.FramesDone's own doc). That covers a record written before
// cache.Run.Plan existed (Plan.Count reads back 0, so there is no ceiling to
// report against) and one whose Selected/Videos name no file at all.
//
// A SELECTED FILE IN Complete NEVER OPENS ITS MANIFEST: core.processFile
// only adds a file to Complete when it produced every point the plan asked
// for (engine.go, "produced == len(points)"), so Plan.Count is already the
// true answer for both halves without reading anything else. A selected
// file NOT in Complete - still capturing, or stopped by its own ceiling, or
// one this run never got to - is read for real: len(manifest.Frames) is
// this set's own ceiling for that one file (one entry per planned point,
// captured or failed alike) and capturedFrames(m) is how many of them
// actually produced a frame. A file with no manifest at all yet still
// counts toward the total - it was asked for - with nothing yet toward
// done, the same "asked but nothing captured" case Complete/Selected
// already report about files, now reported in frames.
func frameCounts(run cache.Run, layout output.Layout) (done, total int, ok bool) {
	if run.Plan.Count <= 0 {
		return 0, 0, false
	}
	selected := run.Selected
	if selected == nil {
		for _, v := range run.Videos {
			selected = append(selected, v.Index)
		}
	}
	if len(selected) == 0 {
		return 0, 0, false
	}

	complete := make(map[int]bool, len(run.Complete))
	for _, i := range run.Complete {
		complete[i] = true
	}

	for _, index := range selected {
		if complete[index] {
			done += run.Plan.Count
			total += run.Plan.Count
			continue
		}
		total += run.Plan.Count
		path, pok := videoPath(run, index)
		if !pok {
			continue
		}
		m, mok := cache.LoadManifest(layout.FileDir(index, path))
		if !mok {
			continue
		}
		// The manifest's OWN point count, not run.Plan.Count again: a set
		// captured at a different plan (a top-up at a new count writes a
		// sibling directory, but a record merged from an earlier layout or
		// a manually edited plan is not impossible) states its own ceiling
		// per point, and len(m.Frames) is that statement rather than an
		// assumption this file matches the run's current Plan. Adding it in
		// (rather than leaving Plan.Count's own contribution above
		// standing) keeps FramesTotal answering "how many points does the
		// real record on disk name for this file", the same question
		// FramesDone already answers for how many of them landed.
		if len(m.Frames) != run.Plan.Count {
			total += len(m.Frames) - run.Plan.Count
		}
		done += capturedFrames(m)
	}
	return done, total, true
}

// runRecordCounts reads the disk record(s) filed under one infohash and
// answers with the counts a finished run just wrote there, or ok=false if
// there is nothing (yet) to answer with. It exists for TOR-87: a run_state
// message, unlike a GET /runs response, is built for one entry at a time as
// the moment it names happens, so attaching that entry's counts calls for a
// lookup keyed by its own infohash rather than a pass over every run under
// OutputRoot (walkRuns) followed by matching one row back out of it.
//
// The ambiguity rule is listRuns' own, applied here to the same effect: an
// infohash naming more than one params directory - two capture plans of the
// same torrent - has no single record to answer from, so this reports
// ok=false exactly as listRuns leaves such an entry unmerged rather than
// guessing which directory a reload would have picked. An infohash naming
// none (nothing has been written yet, or root does not exist) answers the
// same way, for the same reason RunSummary's own zero counts do: there is
// nothing here to call done or partial either one.
func runRecordCounts(root, infoHash string) (files, complete, selected int, ok bool) {
	if root == "" || infoHash == "" {
		return 0, 0, 0, false
	}

	paramDirs, err := os.ReadDir(filepath.Join(root, infoHash))
	if err != nil {
		return 0, 0, 0, false
	}

	found := false
	for _, paramDir := range paramDirs {
		if !paramDir.IsDir() {
			continue
		}
		run, loaded := cache.LoadRun(filepath.Join(root, infoHash, paramDir.Name()))
		if !loaded {
			continue
		}
		if found {
			return 0, 0, 0, false
		}
		files, complete, selected = len(run.Videos), len(run.Complete), run.SelectedCount()
		found = true
	}
	return files, complete, selected, found
}

// FileDetail is what GET /runs/{infohash}/files/{index} answers: one video
// file's frames, gathered from every result set that torrent has on disk.
//
// Sets exist because core.ParamsKey hashes the frame count, so a
// regeneration at a different count writes a sibling params directory
// rather than growing the first one (TOR-68). What the person asked for,
// though, is more frames of that file - so the frames arrive here as one
// list ordered by time, with the sets they came from named separately for
// anyone who wants to know rather than woven into the frames.
type FileDetail struct {
	Index int    `json:"index"`
	Path  string `json:"path"`
	// Sets is every params directory that holds frames for this file, newest
	// plan first is deliberately NOT promised: they are listed in the order
	// the directory walk found them, since nothing about a set makes one of
	// them the current one.
	Sets []FrameSet `json:"sets"`
	// Frames is the union, ordered by timecode. Two sets always share the
	// window's edges - frames.Plan pins the first and last point to the
	// window - so a timecode carrying more than one frame on disk appears
	// once here. Which one survives is decided by params order, so the same
	// disk always answers the same way.
	Frames []FrameRef `json:"frames"`
}

// FrameSet names one result set holding frames for the file.
type FrameSet struct {
	Params string `json:"params"`
	// Count is the plan's frame count from run.json - what was asked for.
	// Frames is how many planned points this set has anything to say about:
	// a servable frame or, since TOR-118, a failed point recording why there
	// is none - so the two need not match even on a set nothing went wrong
	// for, and a set that is not fully captured no longer has to mean a
	// smaller Frames than Count, only a Frames with fewer URLs in it.
	Count  int `json:"count"`
	Frames int `json:"frames"`
	// Reach is how much of this file's own stretch of the torrent this set's
	// frames were taken from (TOR-111, re-sourced by TOR-179). It hangs off
	// the SET rather than off the file because the frames do: two sets of one
	// file are two plans, captured from different places.
	//
	// Absent, not empty, when nothing in the set can say - a manifest written
	// before manifest.Frame.ByteRanges existed (added without bumping
	// manifest.Version, so older results stay readable and simply have
	// nothing to say here). A strip drawn from an absent reach would assert
	// that a run touched nothing.
	Reach *Reach `json:"reach,omitempty"`
}

// Reach is one file's slice of what a set's frames were taken from: where the
// file starts in the torrent's pieces, how many pieces it spans, and which of
// those the frames came out of.
//
// 44 of 270 pieces is the argument of the whole product and we could only say
// it as a sentence. This is the shape a picture of it needs, and every field
// comes off disk rather than from a new measurement: the ranges from the
// frames' own records in the manifest (manifest.Frame.ByteRanges), the piece
// length from the manifest too, the file's offset and length from the run
// record.
//
// IT IS NO LONGER DRAWN FROM cache.Run.Claimed, which is what TOR-179
// changed and why: that field is one traversal's claim log, overwritten by
// whichever run wrote last, so a topped-up set showed the couple of pieces
// the top-up needed beside a frame grid holding twenty frames' worth of
// coverage. The per-frame ranges accumulate because the frames do - a reused
// frame carries its own (core.reusableFrames) - so the union over a set's
// frames is the set's coverage however many runs built it. Run.Claimed's own
// doc now says it is not this.
//
// Claimed is in pieces counted FROM FirstPiece, half-open, ascending and
// non-touching, coalesced across every frame - the frames overlap heavily,
// since each one's ffprobe re-reads the container header. Offsets rather than
// absolute indices so a drawing does not have to subtract, and because the
// interesting axis is the file, not the torrent: a run over one file of a
// six-file torrent claims pieces in the thousands and none of that is where
// the picture wants its origin.
type Reach struct {
	FirstPiece int   `json:"first_piece"`
	Pieces     int   `json:"pieces"`
	PieceBytes int64 `json:"piece_bytes"`
	// ClaimedPieces is the total, so a reader has the number without summing
	// the ranges - and so the two can be checked against each other.
	ClaimedPieces int      `json:"claimed_pieces"`
	Claimed       [][2]int `json:"claimed"`
	// Captured is how many of this set's points produced a frame, and Located
	// how many of those say where they came from. Deliberately NOT named
	// Frames, which FrameSet above already uses for a third count: two facts
	// that look like one is the trap QueuePosition and Arrival are named
	// apart for, and this payload carries both objects at once.
	//
	// The pair exists for the one state the strip cannot otherwise be honest
	// about: a set TOPPED UP onto one written before the ranges existed knows
	// the provenance of its newer points and nothing about its older ones, so
	// its coverage is a floor rather than an answer. Equal counts mean the
	// coverage is the whole story; Located below Captured means it is part of
	// it, and the caption says so rather than letting a reader take a partial
	// union for the set's full reach.
	Captured int `json:"captured"`
	Located  int `json:"located"`
}

// reachOf turns a set's per-frame byte ranges into one file's stretch of
// pieces.
//
// Reports nil rather than a zeroed Reach whenever it cannot answer: no piece
// length (a manifest old enough not to carry one), a file whose length is
// zero, no captured frame at all, or not one captured frame that records
// where it came from - a manifest written before manifest.Frame.ByteRanges
// existed. Each of those is "nothing to say", which a drawing must render as
// nothing rather than as a run that touched none of the file, and the last of
// them is the whole reason the field could be added without bumping
// manifest.Version.
//
// A FAILED POINT IS NOT ASKED. It has no frame for a range to be the
// provenance of, and it is already marked as failed by Shift and Error, so
// counting its silence towards "nobody knows" would let one unreachable point
// hide what nineteen good frames plainly record.
func reachOf(frames []manifest.Frame, file cache.File, pieceBytes int64) *Reach {
	if pieceBytes <= 0 || file.Bytes <= 0 {
		return nil
	}

	first := int(file.Offset / pieceBytes)
	last := int((file.Offset + file.Bytes - 1) / pieceBytes)
	out := &Reach{FirstPiece: first, Pieces: last - first + 1, PieceBytes: pieceBytes}

	ranges := make([][2]int, 0, len(frames))
	for _, f := range frames {
		if f.Shift == manifest.ShiftFailed || f.Path == "" {
			continue
		}
		out.Captured++
		if len(f.ByteRanges) == 0 {
			continue
		}
		out.Located++
		for _, r := range f.ByteRanges {
			if pieces, ok := pieceSpanOf(r, file, pieceBytes); ok {
				ranges = append(ranges, [2]int{pieces[0] - first, pieces[1] - first})
			}
		}
	}
	if out.Captured == 0 || out.Located == 0 {
		return nil
	}

	// A set whose frames record ranges that all fall outside this file - which
	// no run of ours writes, the ranges being this file's own offsets - would
	// come back with a geometry and no ranges, and a strip of untouched blocks
	// is the truthful drawing of that. Only the cases above, where nothing was
	// recorded to reason from, are nil.
	out.Claimed = coalescePieceRanges(ranges)
	for _, r := range out.Claimed {
		out.ClaimedPieces += r[1] - r[0]
	}
	return out
}

// pieceSpanOf maps one frame's byte range within a file onto the absolute
// piece indices holding it, reporting ok=false for a range that says nothing.
//
// Expanded to whole pieces, because a piece is the swarm's unit of exchange
// and the strip's own unit - the same expansion swarm.PieceRangeFor makes on
// the way out, run backwards. That is what makes the round trip exact: a claim
// was whole pieces before it was clipped to the file
// (swarm.Torrent.fileBytesOf), so expanding the clipped bytes lands on the
// very pieces that were ordered, no wider and no narrower.
//
// The range is clamped into the file first. Nothing this project writes needs
// it - the engine records offsets within the file it read - but the record
// comes off disk, and one byte past the end would put a piece index past the
// strip's own axis.
func pieceSpanOf(r [2]int64, file cache.File, pieceBytes int64) ([2]int, bool) {
	begin, end := r[0], r[1]
	if begin < 0 {
		begin = 0
	}
	if end > file.Bytes {
		end = file.Bytes
	}
	if end <= begin {
		return [2]int{}, false
	}
	return [2]int{
		int((file.Offset + begin) / pieceBytes),
		int((file.Offset+end-1)/pieceBytes) + 1,
	}, true
}

// coalescePieceRanges sorts piece ranges and merges the ones that touch or
// overlap, so what a drawing gets is a map rather than a bag.
//
// It has to merge rather than concatenate because the input is one range set
// per frame and the frames genuinely overlap: every capture point's ffprobe
// re-reads the container header, so twenty frames of one file all carry its
// first pieces. swarm.coalesceSpans is the same rule one conversion earlier,
// on byte offsets within one point rather than piece indices across a set.
func coalescePieceRanges(ranges [][2]int) [][2]int {
	if len(ranges) == 0 {
		return nil
	}

	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i][0] != ranges[j][0] {
			return ranges[i][0] < ranges[j][0]
		}
		return ranges[i][1] < ranges[j][1]
	})

	out := [][2]int{ranges[0]}
	for _, r := range ranges[1:] {
		last := &out[len(out)-1]
		if r[0] <= last[1] {
			// Touches or overlaps. Max rather than assignment: a short range
			// wholly inside a longer earlier one must not shorten it.
			if r[1] > last[1] {
				last[1] = r[1]
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

// FrameRef is one frame a page can show: when it is from, why it moved if it
// did, and where to get it - or, for a point that produced nothing, why not.
type FrameRef struct {
	// TimeMS is where the frame actually came from (manifest ActualMS),
	// falling back to where it was asked for when the manifest records no
	// actual - which is also the sort key and the identity used to collapse
	// the sets' shared edges. A failed point has no ActualMS, so this is
	// always RequestedMS for one - where it was planned, since nowhere else
	// is true.
	TimeMS int64  `json:"time_ms"`
	Shift  string `json:"shift,omitempty"`
	// Error is manifest.Frame.Error, carried through for a point that has no
	// URL below: the typed reason nothing was captured there.
	//
	// It is deliberately not folded into Shift, and that is the whole point
	// of TOR-118. Shift answers "where did this frame come from" - for a
	// failed point it is manifest.ShiftFailed, whose serialised value is the
	// word "unavailable", and it says only THAT the point was lost. Error
	// says what lost it, and it is the field that separates the two causes
	// the engine actually reports: "unavailable", no peer offered those
	// pieces, so a later run will not get them either unless the swarm
	// changes; and "read_stalled", the pieces were being fetched and the read
	// timed out, which a later run may well get through. One says do not
	// bother, the other says try again.
	//
	// The trap here is real, because it produced this ticket's own wrong
	// premise: ShiftFailed's value is the same word as one of Error's codes.
	// A reader who looks at shift alone sees "unavailable" on every failed
	// point and concludes the two causes were collapsed into one - they were
	// not, they are in the field beside it. On a real holed run's manifest
	// the seven failed points all read shift "unavailable" while Error
	// separates them five read_stalled to two unavailable, matching the live
	// event stream exactly. The manifest always kept them apart; this field
	// is what stops the REST payload from re-merging them on the way out.
	Error string `json:"error,omitempty"`
	// URL is a files/{id} handle minted here, the same way an event's frame
	// URL is (see fileSet.publish): the page can only ever ask for a path
	// this server named, and a sibling set's frames were never named by any
	// event in this process - that is precisely why this request exists.
	// Empty for a failed point: there is nothing to publish.
	URL string `json:"url"`
	// Params says which set the frame came from, and Index is its own number
	// in that set's manifest. Nothing in the UI shows either; together they
	// are the address a DELETE needs (with the infohash and file index
	// already in its path), which is why the page keeps them on every frame
	// it draws a cross on. They also let a person reading the response tell
	// two coinciding timecodes apart.
	//
	// Index is the manifest's own number and never a position in Frames:
	// deleting a frame leaves a hole in the sequence on purpose, since
	// core's reuse of an earlier run's frames keys on exactly this number
	// (core.DeleteFrame explains why renumbering would be destructive).
	Params string `json:"params"`
	Index  int    `json:"index"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// fileDetail gathers one file's frames across every set of one torrent.
//
// A frame with a path is listed when its own file is still on disk and
// non-empty. That is deliberately more forgiving than cache.Usable, which
// refuses a whole manifest if a single frame is missing: this list only
// decides what to SHOW, never whether a run is servable, and cache.Usable
// stays the sole judge of the latter. A person who deleted one frame should
// still see the other nineteen. TOR-70 did not weaken cache.Usable in the
// end and did not need to: core.DeleteFrame removes the record along with
// the file, and a manifest that no longer mentions a frame has nothing left
// to fail on.
//
// A frame with NO path - the engine never produced one - is listed too
// (TOR-118), with no URL and manifest.Frame.Error carried onto FrameRef.Error
// so a person reading a finished run learns what a person watching it live
// already could (wire.go's frame_skipped). That is a different question from
// the paragraph above: there, the manifest thought the point succeeded and
// the disk disagrees; here, the manifest itself says the point failed. Only
// the latter is something the engine reported - the former is an ordinary
// fact about the local disk (most often a person's own delete) that never
// was a captured point, so it stays dropped rather than shown as a failure
// nobody claimed.
//
// Reports ok=false when the torrent has no set holding this file at all -
// an unknown infohash, an index no set lists, or a file with nothing to say
// about any of its planned points - which the handler answers as a 404
// rather than an empty list: there is no such file to show, which is a
// different thing from a file whose every point failed but is still
// accounted for.
func (s *Server) fileDetail(infoHash string, index int) (FileDetail, bool) {
	if s.cfg.OutputRoot == "" || !validInfoHash(infoHash) || index < 0 {
		return FileDetail{}, false
	}

	paramDirs, err := os.ReadDir(filepath.Join(s.cfg.OutputRoot, infoHash))
	if err != nil {
		return FileDetail{}, false
	}

	detail := FileDetail{Index: index}
	for _, paramDir := range paramDirs {
		if !paramDir.IsDir() {
			continue
		}
		// loadResultSet (compare.go) is where the per-frame rule argued in
		// this function's own doc comment actually lives, since TOR-109 gave
		// it a second reader: a comparison wants two NAMED sets where this
		// wants every set of one torrent, and the question "which frames does
		// this set have" must have one answer for both. A set it reports
		// ok=false for is one with nothing to say about any planned point -
		// not even a failure - so there is nothing here worth naming as a
		// result set either.
		set, ok := s.loadResultSet(infoHash, paramDir.Name(), index)
		if !ok {
			continue
		}
		detail.Frames = append(detail.Frames, set.Frames...)
		detail.Path = set.Path
		detail.Sets = append(detail.Sets, FrameSet{
			Params: set.Params, Count: set.Count, Frames: len(set.Frames),
			Reach: set.Reach,
		})
	}

	if len(detail.Frames) == 0 {
		// Same question one level up: nothing from any set, real or failed,
		// landed in detail.Frames, so there is no such file to show - not
		// merely a file with nothing left in it (that case now has failed
		// points to show instead, and returns true).
		return FileDetail{}, false
	}

	sort.SliceStable(detail.Frames, func(i, j int) bool {
		if detail.Frames[i].TimeMS != detail.Frames[j].TimeMS {
			return detail.Frames[i].TimeMS < detail.Frames[j].TimeMS
		}
		return detail.Frames[i].Params < detail.Frames[j].Params
	})

	merged := detail.Frames[:0:0]
	for _, f := range detail.Frames {
		if len(merged) > 0 && merged[len(merged)-1].TimeMS == f.TimeMS {
			continue
		}
		merged = append(merged, f)
	}
	detail.Frames = merged

	return detail, true
}

// setsHoldingFrames lists the result sets of one torrent that still have at
// least one frame of one file ON DISK - which is what ClearFile clears and
// what the row's own button appears for (TOR-183).
//
// FRAMES ON DISK, not manifest records, and that is the whole reason this is
// not a one-line walk of the parameter directories. A set whose every planned
// point FAILED has a manifest, is listed in Selected, and has nothing to
// show: the grid draws its failures as failures (TOR-118) and those records
// are the only account anybody has of why the points produced nothing. A
// clear that swept them would destroy the one thing the person did not ask to
// destroy and could not get back, since a failure is not something a rerun
// reproduces on demand. So a set with no picture in it is left entirely
// alone, and the button - which counts pictures too - is never offered for
// one.
//
// The parameter names are taken from the directory rather than validated as
// core.ParamsKey output (validParams), unlike everything reaching the
// filesystem from a REQUEST: these came from ReadDir on a path this server
// built itself, so filtering them could only ever hide a set that is really
// there.
//
// It repeats loadResultSet's disk walk instead of reading fileDetail's
// answer, and it has to: fileDetail MERGES its frames by timecode, so a
// second set captured at the same frame count - identical plan, identical
// timecodes - is deduplicated away entirely and its parameter name never
// appears in the response. Reading the sets off that would clear one of two
// sets and report the file clean.
func (s *Server) setsHoldingFrames(infoHash string, index int) []string {
	if s.cfg.OutputRoot == "" || !validInfoHash(infoHash) || index < 0 {
		return nil
	}

	paramDirs, err := os.ReadDir(filepath.Join(s.cfg.OutputRoot, infoHash))
	if err != nil {
		return nil
	}

	var sets []string
	for _, paramDir := range paramDirs {
		if !paramDir.IsDir() {
			continue
		}
		layout := output.Layout{Root: s.cfg.OutputRoot, InfoHash: infoHash, Params: paramDir.Name()}
		run, ok := cache.LoadRun(layout.RunDir())
		if !ok {
			continue
		}
		path, ok := videoPath(run, index)
		if !ok {
			continue
		}
		m, ok := cache.LoadManifest(layout.FileDir(index, path))
		if !ok {
			continue
		}
		if framesOnDisk(m) == 0 {
			continue
		}
		sets = append(sets, paramDir.Name())
	}
	return sets
}

// framesOnDisk counts the frames of one manifest that are actually there.
//
// It is the same judgement loadResultSet makes per frame when it decides what
// to publish - a record with a path, whose file exists and is not empty - and
// deliberately not cache.Usable's, which answers a different question (is
// this whole manifest servable) and would fail a file over a single frame
// somebody deleted by hand. Nor is it len(m.Frames): a failed point is
// recorded too, and counting it would call an empty file full, which is the
// miscount TOR-110 and TOR-124 each fixed one level up.
func framesOnDisk(m manifest.Manifest) int {
	n := 0
	for _, f := range m.Frames {
		if f.Path == "" {
			continue
		}
		if info, err := os.Stat(f.Path); err != nil || info.Size() == 0 {
			continue
		}
		n++
	}
	return n
}

// videoPath finds one video file's path in a run record.
func videoPath(run cache.Run, index int) (string, bool) {
	v, ok := videoEntry(run, index)
	if !ok {
		return "", false
	}
	return v.Path, true
}

// videoEntry is videoPath when the caller needs more than the path - the
// file's own offset and length, which is what turns a run's piece claims into
// a stretch of THIS file (TOR-111).
func videoEntry(run cache.Run, index int) (cache.File, bool) {
	for _, v := range run.Videos {
		if v.Index == index {
			return v, true
		}
	}
	return cache.File{}, false
}

// validInfoHash gates one of the two places a request's own string reaches
// the filesystem. Everywhere else this package serves only paths the event
// stream named, for exactly this reason (see files.go); here the infohash
// addresses a directory, so it has to be provably a hex digest and nothing
// else - "../.." must never become a path.
func validInfoHash(s string) bool { return hexOfLength(s, 40) }

// validParams gates the other one: the result set a DELETE names
// (Server.DeleteFrame), which addresses a directory the same way. A
// core.ParamsKey is the first eight bytes of a sha256 in hex, so sixteen
// characters exactly - anything else was not written by a run.
func validParams(s string) bool { return hexOfLength(s, 16) }

// hexOfLength reports whether s is exactly n lower-case hex digits. Lower
// case only: that is how the directories are named, and accepting the other
// case would mean two spellings of one run on a case-sensitive filesystem.
func hexOfLength(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
