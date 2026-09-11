package web

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The typefaces are compiled in (TOR-120 for IBM Plex, TOR-225 for Chakra Petch
// and Share Tech Mono), which makes four things testable that would otherwise
// only be checkable by loading the UI on a machine with no network: that the
// files are really there, that the stylesheet asks for exactly them, that only
// the subsets the UI needs are among them, and that nothing points at a font
// CDN.
//
// It also makes the licensing invariants testable, which is the real reason this
// file exists. These files are Modified Versions - subsetting deletes glyphs -
// so OFL clause 3 governs what each may be called, and the answer differs per
// family: IBM Plex reserves "Plex" and Share Tech Mono reserves 'Share', so
// both are renamed; Chakra Petch reserves nothing and is not. Those are licence
// terms rather than preferences, and both directions are plausible future
// tidy-ups - "rename it back to something recognisable" for the two, and
// "rename the third to match" for the one.

// cssFamily is the name the stylesheet presents the file under, which is not
// the upstream family for a file whose family reserves its name - see
// reservedFontNames below.
type fontStanza struct {
	file, family, cssFamily, weight, subset, sha256, unicodeRange string
	bytes                                                         int
}

// fontLock parses third_party/fonts.lock, which is provenance rather than
// shipped data, so it lives on disk rather than in the embedded FS.
func fontLock(t *testing.T) (stanzas []fontStanza, totalFiles, totalBytes int) {
	t.Helper()
	path := filepath.Join("..", "..", "third_party", "fonts.lock")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	text := string(b)

	num := func(key string) int {
		m := regexp.MustCompile(`(?m)^` + key + ` = (\d+)$`).FindStringSubmatch(text)
		if m == nil {
			t.Fatalf("%s declares no %s", path, key)
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatalf("%s: %s is not a number: %v", path, key, err)
		}
		return n
	}
	totalFiles, totalBytes = num("total_files"), num("total_bytes")

	// A key may hold digits (sha256), so the key pattern has to allow them -
	// [a-z_]+ silently truncates every stanza at its first such line.
	blocks := regexp.MustCompile(`\[([^\]]+)\]\n((?:[a-z0-9_]+\s*=.*\n)+)`).FindAllStringSubmatch(text, -1)
	for _, blk := range blocks {
		kv := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(blk[2]), "\n") {
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
		n, err := strconv.Atoi(kv["bytes"])
		if err != nil {
			t.Fatalf("%s: stanza %s has a bad bytes field %q", path, blk[1], kv["bytes"])
		}
		if kv["css_family"] == "" {
			t.Fatalf("%s: stanza %s records no css_family, so nothing says which name the "+
				"stylesheet may present it under", path, blk[1])
		}
		stanzas = append(stanzas, fontStanza{
			file: blk[1], family: kv["family"], cssFamily: kv["css_family"],
			weight: kv["weight"], subset: kv["subset"],
			sha256: kv["sha256"], unicodeRange: kv["unicode_range"], bytes: n,
		})
	}
	if len(stanzas) == 0 {
		t.Fatalf("%s parsed to no stanzas", path)
	}
	return stanzas, totalFiles, totalBytes
}

// TestEveryFontInTheLockIsEmbeddedByteForByte is the provenance check. The lock
// is what THIRD-PARTY-NOTICES.md and docs/licensing.md quote their figures
// from, so a file swapped without updating it would make the shipped notices
// state a size and a hash the archive does not have.
func TestEveryFontInTheLockIsEmbeddedByteForByte(t *testing.T) {
	stanzas, wantFiles, wantBytes := fontLock(t)

	if len(stanzas) != wantFiles {
		t.Errorf("the lock declares total_files = %d but holds %d stanzas", wantFiles, len(stanzas))
	}

	sum := 0
	for _, s := range stanzas {
		b, err := embedded.ReadFile("assets/fonts/" + s.file)
		if err != nil {
			t.Errorf("%s is in the lock but not embedded: %v", s.file, err)
			continue
		}
		sum += len(b)
		if len(b) != s.bytes {
			t.Errorf("%s is %d bytes embedded, %d in the lock", s.file, len(b), s.bytes)
		}
		if got := hex.EncodeToString(sha256Of(b)); got != s.sha256 {
			t.Errorf("%s sha256 is\n  %s embedded\n  %s in the lock", s.file, got, s.sha256)
		}
		if !strings.HasPrefix(string(b), "wOF2") {
			t.Errorf("%s is not a woff2 file (magic %q)", s.file, firstBytes(b, 4))
		}
	}
	if sum != wantBytes {
		t.Errorf("the embedded fonts come to %d bytes, the lock says total_bytes = %d "+
			"- the figure in the release notices comes from that line", sum, wantBytes)
	}
}

func sha256Of(b []byte) []byte { h := sha256.Sum256(b); return h[:] }

func firstBytes(b []byte, n int) string {
	if len(b) < n {
		n = len(b)
	}
	return string(b[:n])
}

// TestNoFontIsEmbeddedWithoutBeingRecorded is the other direction: a file
// dropped into assets/fonts and never written into the lock ships with no
// provenance and no hash, which is the whole thing the lock exists to prevent.
func TestNoFontIsEmbeddedWithoutBeingRecorded(t *testing.T) {
	stanzas, _, _ := fontLock(t)
	known := map[string]bool{}
	for _, s := range stanzas {
		known[s.file] = true
	}
	entries, err := fs.ReadDir(embedded, "assets/fonts")
	if err != nil {
		t.Fatalf("reading the embedded font directory: %v", err)
	}
	for _, e := range entries {
		if !known[e.Name()] {
			t.Errorf("assets/fonts/%s is embedded but has no stanza in third_party/fonts.lock", e.Name())
		}
	}
}

// TestTheStylesheetAsksForExactlyTheEmbeddedFonts catches a dead @font-face -
// a rule naming a file that is not there fails silently, and the UI falls back
// to the system stack looking almost right.
func TestTheStylesheetAsksForExactlyTheEmbeddedFonts(t *testing.T) {
	css := stylesheet(t)
	stanzas, _, _ := fontLock(t)

	asked := map[string]bool{}
	for _, m := range regexp.MustCompile(`url\("fonts/([^"]+)"\)`).FindAllStringSubmatch(css, -1) {
		asked[m[1]] = true
		if _, err := embedded.ReadFile("assets/fonts/" + m[1]); err != nil {
			t.Errorf("the stylesheet asks for fonts/%s, which is not embedded", m[1])
		}
	}
	for _, s := range stanzas {
		if !asked[s.file] {
			t.Errorf("%s is embedded and recorded but no @font-face asks for it - "+
				"it is dead weight in the binary", s.file)
		}
	}
}

// TestNoFontIsFetchedFromTheNetwork is the point of embedding. The UI runs
// headless on a seedbox behind a proxy, where an external face fails silently
// and differently per machine.
func TestNoFontIsFetchedFromTheNetwork(t *testing.T) {
	// Comments are stripped first: what matters is what the browser acts on,
	// and the stylesheets name the CDN in prose precisely to say it is not
	// used.
	comment := regexp.MustCompile(`(?s)/\*.*?\*/`)
	// Every served asset, not just whichever one file happened to hold :root
	// or the typeface. Two lists feed it: the stylesheets come from
	// stylesheetFiles (theme_test.go - tokens.css from TOR-189 plus the area
	// files TOR-190 split the rest of app.css into), and the scripts are
	// app.js plus the two modules TOR-191 separated out of it. A stray
	// @import from a font CDN could slip into any of them unnoticed, and the
	// sweep is only worth having if it covers what is actually served rather
	// than what existed when it was written.
	//
	// ReadFile erroring here is a real failure rather than a silent skip: a
	// missing split file or a renamed module is exactly the kind of thing
	// this loop exists to catch, not to excuse. It used to `continue`, which
	// meant a typo in a name quietly checked nothing.
	// EVERY served script, DERIVED (servedModules, web_test.go) rather than
	// typed out. Three separate tickets in this batch each added a module to
	// the page and forgot this list, and each time the sweep quietly covered
	// less than it claimed - the last one even left a comment saying three
	// modules were still missing and that adding them was a one-line change,
	// which is exactly the one-line change nobody makes.
	names := []string{"assets/index.html"}
	for _, mod := range servedModules(t) {
		names = append(names, "assets/"+mod)
	}
	for _, css := range stylesheetFiles {
		names = append(names, "assets/"+css)
	}
	for _, name := range names {
		b, err := embedded.ReadFile(name)
		if err != nil {
			t.Fatalf("reading the embedded %s: %v", name, err)
		}
		live := comment.ReplaceAllString(string(b), "")
		for _, bad := range []string{"fonts.googleapis.com", "fonts.gstatic.com", "use.typekit", "@import url(http"} {
			if strings.Contains(live, bad) {
				t.Errorf("%s references %s outside a comment; the UI must not need a "+
					"network for its typeface", name, bad)
			}
		}
	}
}

// TestTheFontFilesAreServed goes through the real handler rather than the
// embedded FS, because being in the binary and being reachable over HTTP are
// different claims - the assets are served by one FileServerFS rooted at
// assets, and a font in a subdirectory is the first thing to test that.
func TestTheFontFilesAreServed(t *testing.T) {
	stanzas, _, _ := fontLock(t)
	fake := &fakeRun{}
	ts := testServer(t, fake.runner)

	for _, s := range stanzas {
		resp, err := http.Get(ts.URL + "/fonts/" + s.file)
		if err != nil {
			t.Fatalf("GET /fonts/%s: %v", s.file, err)
		}
		body := readAll(t, resp)
		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET /fonts/%s: status %d, want 200", s.file, resp.StatusCode)
			continue
		}
		if len(body) != s.bytes {
			t.Errorf("GET /fonts/%s served %d bytes, want %d", s.file, len(body), s.bytes)
		}
		if ct := resp.Header.Get("Content-Type"); ct != "font/woff2" {
			t.Errorf("GET /fonts/%s: Content-Type %q, want font/woff2", s.file, ct)
		}
	}
}

// reservedFontNames answers, per upstream family as third_party/fonts.lock
// names it, the one question OFL clause 3 turns on: which token that family's
// own copyright statement reserves. "" means the family reserves nothing.
//
// A map rather than a single hard-coded "plex" because the answer is NOT the
// same for the three families here, and reasoning by analogy from whichever
// one was read first gets two of them wrong:
//
//   - IBM Plex:        `Copyright © 2017 IBM Corp. with Reserved Font Name "Plex"`
//   - Share Tech Mono: `Copyright (c) 2012, Carrois Type Design, Ralph du
//     Carrois (post@carrois.com www.carrois.com), with
//     Reserved Font Name 'Share'` - the reserved token is
//     the single word `Share`, which the family name uses,
//     so the family name itself is forbidden to a subset.
//   - Chakra Petch:    `Copyright 2018 The Chakra Petch Project Authors
//     (https://github.com/m4rc1e/Chakra-Petch.git)` - no
//     reserved font name at all, so nothing to obey and
//     nothing to rename.
//
// Tokens are lower-case; comparison is case-insensitive and by substring,
// because clause 3 is not satisfied by embedding a reserved name in a longer
// one - which is exactly the Share Tech Mono case.
var reservedFontNames = map[string]string{
	"Plex Sans":       "plex",
	"Plex Mono":       "plex",
	"Share Tech Mono": "share",
	"Chakra Petch":    "",
}

// TestNoFaceIsPresentedUnderAReservedFontName is a licence term expressed as a
// test. Every embedded file is a subset, a subset deletes glyphs, and OFL
// clause 3 forbids a Modified Version from using a Reserved Font Name as "the
// primary font name as presented to the users". So no name a browser is handed
// - not an @font-face family, not an entry in a font stack - may contain one.
// See docs/licensing.md.
//
// It also holds the other half, which is easier to lose: a family that reserves
// NOTHING must keep its own name. The renames here are the licence being
// obeyed, and once two of three faces carry a Torpeek name, "rename the third
// for consistency" reads like tidying rather than like erasing an attribution
// nothing required erasing.
func TestNoFaceIsPresentedUnderAReservedFontName(t *testing.T) {
	css := stylesheet(t)
	stanzas, _, _ := fontLock(t)

	for _, s := range stanzas {
		reserved, known := reservedFontNames[s.family]
		if !known {
			t.Errorf("%s is from %q, which reservedFontNames says nothing about - read that "+
				"family's own OFL copyright line and record whether it declares a Reserved "+
				"Font Name before shipping it, rather than copying another family's answer",
				s.file, s.family)
			continue
		}
		switch {
		case reserved == "" && s.cssFamily != s.family:
			t.Errorf("%s is %q, which reserves no font name, but the lock presents it as %q; "+
				"the renames in this project are OFL clause 3 being obeyed, and this family "+
				"gives no reason to rename it (docs/licensing.md)", s.file, s.family, s.cssFamily)
		case reserved != "" && strings.Contains(strings.ToLower(s.cssFamily), reserved):
			t.Errorf("%s is %q, released with Reserved Font Name %q, and the lock presents the "+
				"subset as %q, which uses it - OFL clause 3 forbids that for a Modified "+
				"Version (docs/licensing.md)", s.file, s.family, reserved, s.cssFamily)
		}
	}

	// Everything a browser is actually handed, checked against every reserved
	// token at once: the @font-face families and both font stacks.
	var banned []string
	for _, reserved := range reservedFontNames {
		if reserved != "" {
			banned = append(banned, reserved)
		}
	}
	sort.Strings(banned)

	names := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^\s+font-family:\s*"([^"]+)"`).FindAllStringSubmatch(css, -1) {
		names[m[1]] = "an @font-face or rule"
	}
	for _, token := range []string{"--sans", "--mono"} {
		m := regexp.MustCompile(token + `:\s*([^;]+);`).FindStringSubmatch(css)
		if m == nil {
			t.Fatalf("the stylesheet declares no %s", token)
		}
		names[strings.TrimSpace(m[1])] = token
	}
	for name, where := range names {
		for _, reserved := range banned {
			if strings.Contains(strings.ToLower(name), reserved) {
				t.Errorf("%s presents %q, which uses the Reserved Font Name %q; these files are "+
					"subsets, so OFL clause 3 forbids it (docs/licensing.md)", where, name, reserved)
			}
		}
	}
}

// TestTheStylesheetPresentsEachFileUnderTheNameTheLockRecords ties the two
// halves together. The lock's css_family column is what docs/licensing.md and
// the archive notices quote when they explain which face is presented as what;
// if the stylesheet declares a different family for the same file, the licence
// argument in those documents describes a stylesheet that is not the one
// shipped - and the reserved-name test above would be checking the lock while
// the browser is handed something else.
func TestTheStylesheetPresentsEachFileUnderTheNameTheLockRecords(t *testing.T) {
	css := stylesheet(t)
	stanzas, _, _ := fontLock(t)

	type face struct{ family, unicodeRange string }
	declared := map[string]face{} // font file -> what the CSS declares for it
	for _, blk := range regexp.MustCompile(`(?s)@font-face \{(.*?)\}`).FindAllStringSubmatch(css, -1) {
		fam := regexp.MustCompile(`font-family:\s*"([^"]+)"`).FindStringSubmatch(blk[1])
		src := regexp.MustCompile(`url\("fonts/([^"]+)"\)`).FindStringSubmatch(blk[1])
		rng := regexp.MustCompile(`unicode-range:\s*([^;]+);`).FindStringSubmatch(blk[1])
		if fam == nil || src == nil || rng == nil {
			t.Errorf("an @font-face declares no family, no src or no unicode-range:%s", blk[1])
			continue
		}
		f := face{fam[1], strings.TrimSpace(rng[1])}
		if was, seen := declared[src[1]]; seen && was != f {
			t.Errorf("fonts/%s is declared twice with different terms, %+v and %+v", src[1], was, f)
		}
		declared[src[1]] = f
	}

	for _, s := range stanzas {
		got, ok := declared[s.file]
		if !ok {
			t.Errorf("no @font-face declares fonts/%s, so nothing presents it under the %q "+
				"the lock records", s.file, s.cssFamily)
			continue
		}
		if got.family != s.cssFamily {
			t.Errorf("fonts/%s is presented as %q by the stylesheet and as %q by "+
				"third_party/fonts.lock", s.file, got.family, s.cssFamily)
		}
		// The lock's unicode_range column is what says which subset a file
		// actually is; if the CSS hands the browser a different range, the
		// file is loaded for characters it may not contain (tofu) or withheld
		// for ones it does (a silent fallback to the next family).
		if got.unicodeRange != s.unicodeRange {
			t.Errorf("fonts/%s is served for a different range than the lock records:\n"+
				"  css  %s\n  lock %s", s.file, got.unicodeRange, s.unicodeRange)
		}
	}
}

// TestOnlyTheSubsetsTorpeekNeedsAreShipped is a size and a licence guard at
// once, and it is the one that stops the easy mistake: taking whatever
// fonts.googleapis.com/css2 happens to answer with. The css2 response for
// Chakra Petch alone offers thai and vietnamese as well, sixteen woff2 URLs in
// total, and a family shipped whole because subsetting was skipped is a
// regression in the binary's size and in the OFL argument that the CSS's
// unicode-range coverage is deliberate rather than accidental.
//
// Cyrillic stays on the list even though only Plex has a cut of it - that is
// the coverage the display pair does not have, and the reason Plex is still
// second in both stacks (tokens.css).
func TestOnlyTheSubsetsTorpeekNeedsAreShipped(t *testing.T) {
	wanted := map[string]bool{"latin": true, "latin-ext": true, "cyrillic": true}
	stanzas, _, _ := fontLock(t)
	for _, s := range stanzas {
		if !wanted[s.subset] {
			t.Errorf("%s is the %q subset, which the UI does not need; torpeek ships Latin, "+
				"Latin Extended and Cyrillic, and a fourth script has to be argued for in "+
				"docs/licensing.md before it is embedded", s.file, s.subset)
		}
	}
}

// TestEveryWeightTheCSSAsksForIsCovered is the one that catches a silent
// downgrade. A font-weight with no matching @font-face does not fail: the
// browser takes the nearest face it has and synthesises the difference, which
// looks like a slightly wrong font rather than like a bug.
func TestEveryWeightTheCSSAsksForIsCovered(t *testing.T) {
	css := stylesheet(t)

	// What each declared face covers: family -> the weights it answers for,
	// either a single value or a variable range "400 700".
	covered := map[string][]int{}
	for _, blk := range regexp.MustCompile(`(?s)@font-face \{(.*?)\}`).FindAllStringSubmatch(css, -1) {
		fam := regexp.MustCompile(`font-family:\s*"([^"]+)"`).FindStringSubmatch(blk[1])
		wt := regexp.MustCompile(`font-weight:\s*(\d+)(?:\s+(\d+))?`).FindStringSubmatch(blk[1])
		if fam == nil || wt == nil {
			t.Errorf("an @font-face declares no family or no weight:%s", blk[1])
			continue
		}
		lo, _ := strconv.Atoi(wt[1])
		hi := lo
		if wt[2] != "" {
			hi, _ = strconv.Atoi(wt[2])
		}
		covered[fam[1]] = append(covered[fam[1]], lo, hi)
	}
	if len(covered) == 0 {
		t.Fatal("the stylesheet declares no @font-face at all")
	}

	// Which family each token resolves to, taking the first name in the stack.
	primary := func(token string) string {
		m := regexp.MustCompile(token + `:\s*"([^"]+)"`).FindStringSubmatch(css)
		if m == nil {
			t.Fatalf("%s does not start with a quoted family", token)
		}
		return m[1]
	}
	sans, mono := primary("--sans"), primary("--mono")

	// Every rule that sets a weight, and which family that rule is in. A rule
	// with no font-family of its own inherits, and the body is --sans.
	type ask struct {
		sel    string
		weight int
		family string
	}
	var asks []ask
	for _, m := range regexp.MustCompile(`(?m)font-weight:\s*(\d+);`).FindAllStringSubmatchIndex(css, -1) {
		open := strings.LastIndex(css[:m[0]], "{")
		if open < 0 {
			continue
		}
		close := strings.Index(css[m[1]:], "}")
		block := css[open : m[1]+close]
		if strings.Contains(block, "src:") {
			continue // an @font-face declaring itself, not a rule asking
		}
		sel := strings.TrimSpace(lastLine(css[:open]))
		w, _ := strconv.Atoi(css[m[2]:m[3]])
		fam := sans
		if strings.Contains(block, "var(--mono)") {
			fam = mono
		}
		asks = append(asks, ask{sel, w, fam})
	}
	if len(asks) == 0 {
		t.Fatal("no rule in the stylesheet asks for a weight; the scan is broken, not the CSS")
	}

	for _, a := range asks {
		ok := false
		for i := 0; i+1 < len(covered[a.family]); i += 2 {
			if a.weight >= covered[a.family][i] && a.weight <= covered[a.family][i+1] {
				ok = true
				break
			}
		}
		if !ok {
			have := covered[a.family]
			sort.Ints(have)
			t.Errorf("%s asks for weight %d of %q, which no @font-face covers (covered: %v); "+
				"the browser will synthesise it instead of failing",
				a.sel, a.weight, a.family, have)
		}
	}
}

func lastLine(s string) string {
	s = strings.TrimRight(s, " \t\n")
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// TestTheFallbackStackSurvivesAStrippedBuild keeps the embedded face from
// becoming a hard dependency: the tokens must name a generic family last, so a
// build with assets/fonts emptied still renders text.
func TestTheFallbackStackSurvivesAStrippedBuild(t *testing.T) {
	css := stylesheet(t)
	for token, generic := range map[string]string{"--sans": "sans-serif", "--mono": "monospace"} {
		m := regexp.MustCompile(token + `:\s*([^;]+);`).FindStringSubmatch(css)
		if m == nil {
			t.Fatalf("the stylesheet declares no %s", token)
		}
		stack := strings.TrimSpace(m[1])
		if !strings.HasSuffix(stack, generic) {
			t.Errorf("%s does not end in %s, so a build without the embedded fonts "+
				"has nothing to fall back to: %s", token, generic, stack)
		}
		if n := len(strings.Split(stack, ",")); n < 3 {
			t.Errorf("%s has only %d families; the embedded face plus one generic is not "+
				"a stack: %s", token, n, stack)
		}
	}
}

// codeRange is an inclusive Unicode codepoint interval, as one @font-face
// unicode-range term parses to.
type codeRange struct{ lo, hi int }

// parseUnicodeRange turns a CSS unicode-range value ("U+0000-00FF, U+0131, ...")
// into codeRange intervals. Every value in this stylesheet is either a single
// codepoint or a explicit lo-hi pair - Google Fonts' wildcard form ("U+00??")
// never appears here (third_party/fonts.lock has none), so that form is not
// handled; a future subset using it would fail loudly here rather than parse
// to something silently wrong.
func parseUnicodeRange(t *testing.T, s string) []codeRange {
	t.Helper()
	var out []codeRange
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "U+"))
		if lo, hi, ok := strings.Cut(part, "-"); ok {
			loN, err1 := strconv.ParseInt(lo, 16, 32)
			hiN, err2 := strconv.ParseInt(hi, 16, 32)
			if err1 != nil || err2 != nil {
				t.Fatalf("unicode-range %q has an unparseable term %q", s, part)
			}
			out = append(out, codeRange{int(loN), int(hiN)})
			continue
		}
		n, err := strconv.ParseInt(part, 16, 32)
		if err != nil {
			t.Fatalf("unicode-range %q has an unparseable term %q", s, part)
		}
		out = append(out, codeRange{int(n), int(n)})
	}
	return out
}

// hasUncovered reports whether any codepoint in target is outside every
// interval in covered - i.e. whether a family declaring target as its
// coverage would still receive at least one character after every family
// ahead of it in a font-family list has taken its share.
func hasUncovered(target, covered []codeRange) bool {
	for _, tr := range target {
		segments := []codeRange{tr}
		for _, cr := range covered {
			var next []codeRange
			for _, seg := range segments {
				if cr.hi < seg.lo || cr.lo > seg.hi {
					next = append(next, seg)
					continue
				}
				if cr.lo > seg.lo {
					next = append(next, codeRange{seg.lo, cr.lo - 1})
				}
				if cr.hi < seg.hi {
					next = append(next, codeRange{cr.hi + 1, seg.hi})
				}
			}
			segments = next
		}
		if len(segments) > 0 {
			return true
		}
	}
	return false
}

// parsedFace is one @font-face rule read out of the served stylesheet, kept
// separately from fontLock's fontStanza because the two disagree on purpose
// for a variable font: the lock records one weight per file (its own
// provenance unit), while Torpeek Sans's own @font-face asks "400 700" - the
// single file spans the whole range, and it is the range, not the lock's
// single number, that decides which asked weights reach the file.
type parsedFace struct {
	family             string
	weightLo, weightHi int
	ranges             []codeRange
	file               string
}

func parseFontFaces(t *testing.T, css string) []parsedFace {
	t.Helper()
	var faces []parsedFace
	for _, blk := range regexp.MustCompile(`(?s)@font-face \{(.*?)\}`).FindAllStringSubmatch(css, -1) {
		fam := regexp.MustCompile(`font-family:\s*"([^"]+)"`).FindStringSubmatch(blk[1])
		wt := regexp.MustCompile(`font-weight:\s*(\d+)(?:\s+(\d+))?`).FindStringSubmatch(blk[1])
		rng := regexp.MustCompile(`unicode-range:\s*([^;]+);`).FindStringSubmatch(blk[1])
		src := regexp.MustCompile(`url\("fonts/([^"]+)"\)`).FindStringSubmatch(blk[1])
		if fam == nil || wt == nil || rng == nil || src == nil {
			t.Fatalf("an @font-face is missing a family, weight, unicode-range or src:%s", blk[1])
		}
		lo, _ := strconv.Atoi(wt[1])
		hi := lo
		if wt[2] != "" {
			hi, _ = strconv.Atoi(wt[2])
		}
		faces = append(faces, parsedFace{
			family:   fam[1],
			weightLo: lo, weightHi: hi,
			ranges: parseUnicodeRange(t, strings.TrimSpace(rng[1])),
			file:   src[1],
		})
	}
	return faces
}

// resolveStack reads a token's font stack and keeps only the entries that
// are actually embedded families - the generic tail (system-ui, monospace,
// ...) has no @font-face and so can never make an embedded file reachable or
// unreachable.
func resolveStack(t *testing.T, css, token string, embedded map[string]bool) []string {
	t.Helper()
	m := regexp.MustCompile(token + `:\s*([^;]+);`).FindStringSubmatch(css)
	if m == nil {
		t.Fatalf("the stylesheet declares no %s", token)
	}
	var stack []string
	for _, part := range strings.Split(m[1], ",") {
		name := strings.Trim(strings.TrimSpace(part), `"`)
		if embedded[name] {
			stack = append(stack, name)
		}
	}
	return stack
}

// askedWeights groups every font-weight a real rule (not an @font-face
// declaring itself) asks for, by which stack it asks in - "mono" if the
// rule's own block mentions var(--mono), "sans" otherwise, the same
// convention TestEveryWeightTheCSSAsksForIsCovered above already uses to
// resolve a rule with no font-family of its own to the body's --sans.
func askedWeights(css string) map[string]map[int]bool {
	out := map[string]map[int]bool{"sans": {}, "mono": {}}
	for _, m := range regexp.MustCompile(`(?m)font-weight:\s*(\d+);`).FindAllStringSubmatchIndex(css, -1) {
		open := strings.LastIndex(css[:m[0]], "{")
		if open < 0 {
			continue
		}
		close := strings.Index(css[m[1]:], "}")
		block := css[open : m[1]+close]
		if strings.Contains(block, "src:") {
			continue // an @font-face declaring itself, not a rule asking
		}
		w, _ := strconv.Atoi(css[m[2]:m[3]])
		stack := "sans"
		if strings.Contains(block, "var(--mono)") {
			stack = "mono"
		}
		out[stack][w] = true
	}
	return out
}

// TestNoEmbeddedFontIsUnreachableFromTheStylesheet is the third leg beside
// TestTheStylesheetAsksForExactlyTheEmbeddedFonts (every @font-face names a
// file that exists) and TestEveryWeightTheCSSAsksForIsCovered (every weight a
// rule asks for has a face). Neither direction catches a file that IS
// embedded, IS asked for by a real @font-face, and covers a weight some rule
// DOES ask - elsewhere, of a DIFFERENT family, in a way that never actually
// resolves to this file. That is exactly how the three plex-mono-600-* files
// went dead (TOR-235): every guard above passed while nothing served them.
//
// A browser walks a font-family list per CHARACTER, not per rule: for a given
// codepoint it uses the first family in the list that has ANY face covering
// that codepoint, at whatever weight is nearest within that face - only a
// codepoint NO face of that family covers falls through to the next family.
// So a file is reachable only if both hold:
//
//  1. STRUCTURAL: its css_family covers at least one codepoint that no
//     earlier family in its stack (--sans or --mono) already covers. A
//     family fully shadowed by an earlier one never receives a character no
//     matter what weight is asked of it - this is what would flag
//     plex-mono-*-latin.woff2 if Share Tech Mono ever grew a Cyrillic cut of
//     its own, since Torpeek Mono would then have nothing left to be first
//     for.
//  2. WEIGHT: some rule using that stack asks a weight within the file's own
//     @font-face weight (a single number, or the low-high pair a variable
//     face like Torpeek Sans declares) - the check TOR-225 already had, run
//     in the direction it was missing: not just "every ASK is covered" but
//     "every FACE is asked for".
//
// Grouped by (css_family, weight) rather than by file: latin, latin-ext and
// cyrillic are three files of the same face, and (1) is evaluated once for
// the whole family, so a face reachable through any one subset counts every
// subset of it reachable too - this guard does not require Cyrillic text to
// exist anywhere before it will accept plex-mono-400-cyrillic.woff2.
func TestNoEmbeddedFontIsUnreachableFromTheStylesheet(t *testing.T) {
	css := stylesheet(t)
	stanzas, _, _ := fontLock(t)
	faces := parseFontFaces(t, css)

	familyRanges := map[string][]codeRange{}
	faceByFile := map[string]parsedFace{}
	for _, f := range faces {
		familyRanges[f.family] = append(familyRanges[f.family], f.ranges...)
		faceByFile[f.file] = f
	}
	embeddedFamilies := map[string]bool{}
	for fam := range familyRanges {
		embeddedFamilies[fam] = true
	}

	stacks := map[string][]string{
		"sans": resolveStack(t, css, "--sans", embeddedFamilies),
		"mono": resolveStack(t, css, "--mono", embeddedFamilies),
	}

	reach := map[string]map[string]bool{}
	for stackName, stack := range stacks {
		reach[stackName] = map[string]bool{}
		var covered []codeRange
		for _, fam := range stack {
			total := familyRanges[fam]
			reach[stackName][fam] = hasUncovered(total, covered)
			covered = append(covered, total...)
		}
	}

	asks := askedWeights(css)

	stackOf := func(cssFamily string) string {
		switch cssFamily {
		case "Chakra Petch", "Torpeek Sans":
			return "sans"
		case "Torpeek Tech Mono", "Torpeek Mono":
			return "mono"
		default:
			t.Fatalf("%s is presented as %q, which this test does not know belongs to the "+
				"--sans or --mono stack - add it to stackOf before trusting this guard for it",
				cssFamily, cssFamily)
			return ""
		}
	}

	for _, s := range stanzas {
		stack := stackOf(s.cssFamily)

		if !reach[stack][s.cssFamily] {
			t.Errorf("%s (%s) is unreachable: every codepoint it covers is already claimed "+
				"by an earlier family in the --%s stack, so no character a browser renders "+
				"ever falls through to it", s.file, s.cssFamily, stack)
			continue
		}

		face, ok := faceByFile[s.file]
		if !ok {
			t.Errorf("%s is in the lock but no @font-face in the served stylesheet declares it "+
				"(TestTheStylesheetAsksForExactlyTheEmbeddedFonts should already have failed)", s.file)
			continue
		}

		reachedWeight := false
		for w := range asks[stack] {
			if w >= face.weightLo && w <= face.weightHi {
				reachedWeight = true
				break
			}
		}
		if !reachedWeight {
			t.Errorf("%s (%s, weight %s) sits in a family the --%s stack does reach, but no "+
				"rule in the served stylesheet asks a weight in its face's own range - nothing "+
				"loads this file; either a rule needs to ask for it, or it is dead weight to "+
				"delete (third_party/fonts.lock's own note on this decision)",
				s.file, s.cssFamily, s.weight, stack)
		}
	}
}
