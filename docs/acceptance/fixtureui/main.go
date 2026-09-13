// Command fixtureui serves the real torpeek web UI - the embedded assets, the
// real server, core's own replay path - over a fixture results tree, so a
// browser can be put in the states a visual check needs without seeding a
// torrent: open run rows, open file details, all four frame-cell states, and
// with -live the swarm chip in ok, warn and bad beside a disk row's unknown.
//
// WHY IT EXISTS (TOR-238). RECIPE-194 reaches those states with real torrents,
// and its corrections record how often they evaporate under a check - a
// throttled live row ending at TOR-219's 60s timeout, a pending cell that only
// exists mid-run. A before/after comparison needs the SAME page twice, which a
// live swarm cannot give. Timestamps are fixed for that reason: the list's
// order and the Added column come out identical in both arms.
//
// WHAT IT IS NOT: a test of the engine. The live runs are scripted events and
// the frames are generated JPEGs. It answers "what does the page draw in this
// state", never "does the tool reach this state".
//
//	go run docs/acceptance/fixtureui/main.go -root <dir> [-addr 127.0.0.1:8238] [-live]
//
// then drive it with docs/acceptance/cdp233.py: setup.js opens two rows and a
// file in each, states.js opens the live rows for the four frame-cell states
// and the swarm chip's healths, and measure.js counts every element painting
// --accent/--accent-dim, by kind and painted area - the rule tokens.css's own
// --accent comment now states directly: state marks (where you are, what is
// live) are capped at four, and release 1.6.2 put Regenerate/Compare, Take
// frames and the ticked checkbox back on the accent as the accepted design's
// colour, outside that cap - see tokens.css for the current rule rather than
// TOR-238's own record of it. Comparing two builds still works by pointing
// this at each in turn (`git worktree add --detach <path> <commit>`, since
// the assets are embedded and the binary carries the stylesheet it was built
// with); it is no longer TOR-238's "both arms" census: 1.6.2 put four of the
// seven things TOR-238 demoted back on the accent (Regenerate, Compare, Take
// frames, the ticked checkbox), while the runs title, the reach blocks and
// the row progress bar stay off it.
//
// Like seed.go beside it, it sits under docs/ and ships nowhere, and being a
// real package under ./... is deliberate: make check compiles and vets it.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/madmurdok/torpeek/internal/cache"
	"github.com/madmurdok/torpeek/internal/core"
	"github.com/madmurdok/torpeek/internal/ffmpeg"
	"github.com/madmurdok/torpeek/internal/manifest"
	"github.com/madmurdok/torpeek/internal/output"
	"github.com/madmurdok/torpeek/internal/probe"
	"github.com/madmurdok/torpeek/internal/swarm"
	"github.com/madmurdok/torpeek/internal/web"
)

const pieceLen = int64(4 << 20) // 4 MiB pieces

// The three scripted live runs, addressed by the swarm health they report.
// Named here because both halves of the harness need them: the fixture writer
// lays a result set down under these hashes, and the runner publishes events
// for the same ones so the live row and the disk record merge.
var (
	liveHash = map[string]string{
		"live-ok":   "4d5e6f70819a2b3c4d5e6f70819a2b3c4d5e6f70",
		"live-warn": "5e6f70819a2b3c4d5e6f70819a2b3c4d5e6f7081",
		"live-bad":  "6f70819a2b3c4d5e6f70819a2b3c4d5e6f708192",
		"live-pend": "70819a2b3c4d5e6f70819a2b3c4d5e6f70819a2b",
	}
	livePr = map[string]string{
		"live-ok":   "3d4e5f6071829304",
		"live-warn": "4e5f607182930415",
		"live-bad":  "5f60718293041526",
	}
)

func liveName(h string) string { return "Live." + h + ".2026.1080p.WEB-DL" }
func livePath(h string) string { return "Live." + h + "/episode.mkv" }

type video struct {
	index  int
	path   string
	bytes  int64
	offset int64
}

func jpegBytes(seed int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 160, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 160; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8((x*3 + seed*40) % 255),
				G: uint8((y*5 + seed*20) % 255),
				B: uint8((x + y + seed*80) % 255),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// writeTorrent lays one torrent's result set down on disk: a run record, and a
// manifest per captured video file with real JPEGs under it.
func writeTorrent(root, infoHash, params, name string, vids []video, complete []int, allFiles []cache.File, created time.Time, points int) {
	layout := output.Layout{Root: root, InfoHash: infoHash, Params: params}
	writer, err := output.NewWriter(layout)
	if err != nil {
		log.Fatalf("writer: %v", err)
	}

	var cacheVideos []cache.File
	for _, v := range vids {
		cacheVideos = append(cacheVideos, cache.File{Index: v.index, Path: v.path, Bytes: v.bytes, Offset: v.offset})
	}

	for _, v := range vids {
		captured := false
		for _, c := range complete {
			if c == v.index {
				captured = true
			}
		}
		if !captured {
			continue
		}

		m := manifest.Manifest{
			Version:   manifest.Version,
			Tool:      "tor238-harness",
			CreatedAt: time.Now(),
			Torrent: manifest.Torrent{
				InfoHash: infoHash, Name: name, PieceLength: pieceLen,
			},
			File: manifest.File{
				Index: v.index, Path: v.path, Bytes: v.bytes,
				DurationMS: 2_712_000, Container: "matroska",
			},
			Video: manifest.Video{
				Codec: "h264", Profile: "High", Width: 1920, Height: 1080,
				FPS: 23.976, BitRate: 6_100_000, BitsPerPixel: 0.123,
			},
		}

		// Six points: four exact, one shifted, one failed - three of the four
		// cell states off disk alone (pending needs a live plan). A live
		// torrent's own set stops at three, so the run's remaining plan points
		// have no record to fill them and stay pending.
		plan := []int64{162_000, 596_000, 1_030_000, 1_464_000, 1_898_000, 2_332_000}[:points]
		for i, at := range plan {
			ms := at
			f := manifest.Frame{
				Index: i, RequestedMS: ms, ActualMS: &ms,
				Width: 1920, Height: 1080,
			}
			switch i {
			case 4:
				shifted := ms + 1400
				f.ActualMS = &shifted
				f.Shift = manifest.ShiftUnavailable
			case 5:
				f.ActualMS = nil
				f.Shift = manifest.ShiftFailed
				f.Error = "read_stalled"
			}
			if i != 5 {
				// Where in the file this frame came from: a piece near its
				// own position, so the strip is sparse the way a real one is.
				begin := int64(float64(v.bytes) * float64(i) / float64(len(plan)))
				f.ByteRanges = [][2]int64{{begin, begin + pieceLen}}
				path, err := writer.WriteFrame(v.index, v.path, i, jpegBytes(i+v.index), "jpg")
				if err != nil {
					log.Fatalf("write frame: %v", err)
				}
				f.Path = path
			}
			m.Frames = append(m.Frames, f)
		}
		if _, err := writer.WriteManifest(v.index, v.path, m); err != nil {
			log.Fatalf("write manifest: %v", err)
		}
	}

	var selected []int
	for _, v := range vids {
		selected = append(selected, v.index)
	}
	run := cache.Run{
		Version:   cache.Version,
		Tool:      "tor238-harness",
		CreatedAt: created,
		Source:    "magnet:?xt=urn:btih:" + infoHash,
		InfoHash:  infoHash,
		Name:      name,
		Plan:      cache.Plan{Count: points, Start: 0.05, End: 0.95, Profile: "min-traffic", Format: "jpeg"},
		Videos:    cacheVideos,
		Files:     allFiles,
		Selected:  selected,
		Complete:  complete,
	}
	if err := cache.SaveRun(layout.RunDir(), run); err != nil {
		log.Fatalf("save run: %v", err)
	}
}

func main() {
	root := flag.String("root", "", "fixture output root (created if missing)")
	addr := flag.String("addr", "127.0.0.1:8238", "listen address")
	live := flag.Bool("live", false, "also start three scripted live runs (ok/warn/bad swarm readings)")
	flag.Parse()

	if *root == "" {
		log.Fatal("-root is required")
	}
	if err := os.MkdirAll(*root, 0o755); err != nil {
		log.Fatal(err)
	}

	type torrent struct {
		hash, params, name string
		vids               []video
		complete           []int
		points             int
	}

	torrents := []torrent{
		{
			hash: "1a2b3c4d5e6f70819a2b3c4d5e6f70819a2b3c4d", params: "0a1b2c3d4e5f6071",
			name: "Sintel.2010.1080p.BluRay.x264-GROUP",
			vids: []video{
				{index: 0, path: "Sintel.2010.1080p/Sintel.2010.1080p.mkv", bytes: 5_368_709_120, offset: 0},
				{index: 1, path: "Sintel.2010.1080p/Sintel.sample.mkv", bytes: 41_943_040, offset: 5_368_709_120},
			},
			complete: []int{0, 1},
		},
		{
			hash: "2b3c4d5e6f70819a2b3c4d5e6f70819a2b3c4d5e", params: "1b2c3d4e5f607182",
			name: "Tears.of.Steel.2012.2160p.WEB-DL",
			vids: []video{
				{index: 0, path: "Tears.of.Steel/Tears.of.Steel.2160p.mkv", bytes: 8_589_934_592, offset: 0},
			},
			complete: []int{0},
		},
		{
			hash: "3c4d5e6f70819a2b3c4d5e6f70819a2b3c4d5e6f", params: "2c3d4e5f60718293",
			name: "Big.Buck.Bunny.S01.COMPLETE.1080p",
			vids: []video{
				{index: 0, path: "Big.Buck.Bunny.S01/S01E01.mkv", bytes: 2_147_483_648, offset: 0},
				{index: 1, path: "Big.Buck.Bunny.S01/S01E02.mkv", bytes: 2_147_483_648, offset: 2_147_483_648},
			},
			complete: []int{0},
		},
	}

	// The three -live torrents also get a set on disk, under the same
	// infohash: a live row merges with its disk record, and the file detail's
	// own request is what renders the reach row the swarm chip sits in.
	//
	// Only under -live, so the page without it is exactly the three torrents
	// TOR-238's before/after pair was shot on: a disk row more would move
	// every row below it, and the pair would stop being reproducible.
	if *live {
		for _, h := range []string{"live-ok", "live-warn", "live-bad"} {
			torrents = append(torrents, torrent{
				hash: liveHash[h], params: livePr[h], name: liveName(h),
				vids:     []video{{index: 0, path: livePath(h), bytes: 3_221_225_472, offset: 0}},
				complete: []int{0},
				points:   3,
			})
		}
	}

	// Fixed timestamps, so the list's order and the Added column are the same
	// in both arms of a before/after comparison.
	base := time.Date(2026, 9, 10, 21, 0, 0, 0, time.Local)

	for i, t := range torrents {
		files := make([]cache.File, 0, len(t.vids)+2)
		for _, v := range t.vids {
			files = append(files, cache.File{Index: v.index, Path: v.path, Bytes: v.bytes, Offset: v.offset})
		}
		last := t.vids[len(t.vids)-1]
		files = append(files,
			cache.File{Index: last.index + 1, Path: filepath.Dir(last.path) + "/release.nfo", Bytes: 3_812, Offset: last.offset + last.bytes},
			cache.File{Index: last.index + 2, Path: filepath.Dir(last.path) + "/poster.jpg", Bytes: 184_320, Offset: last.offset + last.bytes + 3_812},
		)
		points := 6
		if t.points > 0 {
			points = t.points
		}
		writeTorrent(*root, t.hash, t.params, t.name, t.vids, t.complete, files,
			base.Add(-time.Duration(i*23)*time.Minute), points)
	}

	cfg := web.DefaultConfig()
	cfg.Addr = *addr
	cfg.OutputRoot = *root
	cfg.DefaultCount = 6

	// A scripted live run per -live source. It stops mid-plan and stays there:
	// three points captured (one of them shifted), one skipped, two still
	// pending, and a heartbeat carrying the swarm reading the source names -
	// which is the only way to get the fourth cell state (pending) and the
	// swarm chip's ok/warn/bad on screen at all, since a replay off disk can
	// produce neither.
	runner := func(ctx context.Context, req web.RunRequest) (<-chan core.Event, error) {
		health := req.Source
		ch := make(chan core.Event, 32)
		go func() {
			hash := liveHash[health]
			name := liveName(health)
			path := livePath(health)
			file := swarm.FileInfo{Index: 0, Path: path, Length: 3_221_225_472}

			ch <- core.MetadataReady{
				Name: name, InfoHash: hash,
				Videos:   []swarm.FileInfo{file},
				Files:    []swarm.FileInfo{file},
				Selected: []int{0},
			}
			plan := []time.Duration{
				162 * time.Second, 596 * time.Second, 1030 * time.Second,
				1464 * time.Second, 1898 * time.Second, 2332 * time.Second,
			}
			ch <- core.FileStarted{
				File: 0, Path: path,
				Media: probe.MediaInfo{
					FormatName: "matroska", Duration: 2712 * time.Second,
					Size: file.Length, BitRate: 6_100_000,
					Video: probe.VideoStream{Codec: "h264", Profile: "High",
						Width: 1920, Height: 1080, FPS: 23.976, BitRate: 6_100_000},
				},
				Plan: plan,
			}
			// The frames already on disk under the first fixture torrent, so
			// the cells hold real pictures rather than broken images.
			layout := output.Layout{Root: *root, InfoHash: torrents[0].hash, Params: torrents[0].params}
			dir := layout.FileDir(0, torrents[0].vids[0].path)
			for i := 0; i < 3; i++ {
				shift := core.ShiftReason("")
				actual := plan[i]
				if i == 2 {
					shift = core.ShiftReason(manifest.ShiftUnavailable)
					actual = plan[i] + 1400*time.Millisecond
				}
				ch <- core.FrameReady{
					File: 0, Index: i, Requested: plan[i], Actual: actual, Shift: shift,
					Path:  filepath.Join(dir, "frames", fmt.Sprintf("%03d.jpg", i)),
					Width: 1920, Height: 1080,
				}
			}
			ch <- core.FrameSkipped{File: 0, Index: 3, Requested: plan[3],
				Code: "unavailable", Reason: "no peer offered those pieces"}

			// The three health runs finish this file while the RUN stays live,
			// which is the real state a swarm chip is drawn in: renderFileDone
			// reads the file's set back off disk and that is what unhides the
			// reach row. live-pend never finishes it, so its remaining plan
			// points stay pending - the fourth cell state.
			if health != "live-pend" {
				ch <- core.FileDone{File: 0, Path: path, Frames: 3, Skipped: 1}
			}

			swarmReading := map[string]*core.SwarmAvailability{
				"live-ok":   {CopiesPerPiece: 2.41, Unavailable: 0, NumPieces: 768},
				"live-warn": {CopiesPerPiece: 0.62, Unavailable: 0, NumPieces: 768},
				"live-bad":  {CopiesPerPiece: 1.14, Unavailable: 37, NumPieces: 768},
				"live-pend": {CopiesPerPiece: 1.80, Unavailable: 0, NumPieces: 768},
			}[health]
			down, up := 412_000.0, 19_000.0
			ch <- core.Progress{
				File: 0, FramesDone: 3, FramesTotal: 6,
				DownloadedByte: 41_943_040, UploadedByte: 2_097_152,
				Elapsed: 37 * time.Second, Peers: 6, Seeds: 2,
				DownloadRate: &down, UploadRate: &up, Swarm: swarmReading,
			}
			<-ctx.Done()
			close(ch)
		}()
		return ch, nil
	}

	// The shipped replay path, so an opened disk row builds its file list the
	// way it does in the real app (cli/web.go wires exactly this).
	engine := core.NewEngine(ffmpeg.Tools{FFmpeg: "ffmpeg", FFprobe: "ffprobe"})
	replayer := func(infoHash, params string) <-chan core.Event {
		return engine.Replay(*root, infoHash, params)
	}

	srv, err := web.Start(context.Background(), cfg, runner, replayer, nil, nil)
	if err != nil {
		log.Fatal(err)
	}
	if *live {
		for _, source := range []string{"live-ok", "live-warn", "live-bad", "live-pend"} {
			if _, err := srv.StartRun(web.RunRequest{Source: source, Count: 6}); err != nil {
				log.Fatalf("start %s: %v", source, err)
			}
		}
	}

	fmt.Println("READY", srv.URL())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	_ = srv.Close()
}
