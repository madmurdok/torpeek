// Command seed builds a .torrent over a payload directory and seeds it on
// loopback until killed, so a real browser can be pointed at a real torpeek
// server fetching from a real swarm - with no tracker, no DHT and no network.
//
// It is the non-testing.T twin of internal/torrenttest's writeTorrent +
// startSeeding. It used to live outside the repository on the reasoning that a
// scratch harness for one manual check is not something the project ships -
// true about shipping, wrong about tracking, and TOR-244 moved it here after
// four tasks' worth of corrections to its recipe nearly died in a temporary
// directory.
//
// It sits under docs/ and nothing embeds or links it, so it still ships
// nowhere. Being a real package under ./... is deliberate: `make check`
// compiles and vets it, so it cannot rot silently the way the recipe beside it
// nearly did. It adds no dependency the project did not already have.
//
//	go run docs/acceptance/seed.go -dir <payload> -torrent <out.torrent>
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	"golang.org/x/time/rate"
)

func main() {
	dir := flag.String("dir", "", "payload directory (becomes the torrent's name)")
	out := flag.String("torrent", "", "where to write the .torrent")
	pieceLength := flag.Int64("piece", 128<<10, "piece length")
	rateBps := flag.Int64("rate-bps", 0, "cap upload speed to this many bytes/sec (0 = unlimited); on loopback a payload of a few MB transfers in well under a second unthrottled, too fast to observe a RUNNING row's real peers/seeds/rates in the browser UI, so a low value (e.g. 65536) holds the transfer open for several seconds instead")
	flag.Parse()

	if *dir == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "need -dir and -torrent")
		os.Exit(2)
	}

	info := metainfo.Info{PieceLength: *pieceLength}
	if err := info.BuildFromFilePath(*dir); err != nil {
		fail("build info", err)
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		fail("marshal info", err)
	}
	f, err := os.Create(*out)
	if err != nil {
		fail("create torrent", err)
	}
	if err := (&metainfo.MetaInfo{InfoBytes: infoBytes}).Write(f); err != nil {
		fail("write torrent", err)
	}
	f.Close()

	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = filepath.Dir(*dir)
	cfg.Seed = true
	cfg.NoDHT = true
	cfg.DisableTrackers = true
	cfg.DisablePEX = true
	cfg.ListenPort = 0
	if *rateBps > 0 {
		cfg.UploadRateLimiter = rate.NewLimiter(rate.Limit(*rateBps), int(*rateBps))
	}

	cl, err := torrent.NewClient(cfg)
	if err != nil {
		fail("start client", err)
	}
	defer cl.Close()

	tor, err := cl.AddTorrentFromFile(*out)
	if err != nil {
		fail("add torrent", err)
	}
	<-tor.GotInfo()
	tor.VerifyData()

	deadline := time.Now().Add(120 * time.Second)
	for tor.BytesCompleted() < tor.Length() {
		if time.Now().After(deadline) {
			fail("verify", fmt.Errorf("only %d of %d bytes verified",
				tor.BytesCompleted(), tor.Length()))
		}
		time.Sleep(100 * time.Millisecond)
	}

	var peer string
	for _, a := range cl.ListenAddrs() {
		if tcp, ok := a.(*net.TCPAddr); ok {
			peer = net.JoinHostPort("127.0.0.1", strconv.Itoa(tcp.Port))
			break
		}
	}
	if peer == "" {
		fail("listen", fmt.Errorf("no TCP listen address"))
	}

	fmt.Printf("TORRENT %s\nPEER %s\nFILES %d\nREADY\n", *out, peer, len(info.Files))
	os.Stdout.Sync()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
}

func fail(what string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", what, err)
	os.Exit(1)
}
