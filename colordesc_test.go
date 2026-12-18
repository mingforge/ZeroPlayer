package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mp4BoxBytes(typ string, body []byte) []byte {
	b := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(b, uint32(8+len(body)))
	copy(b[4:], typ)
	return append(b, body...)
}

// episodeMP4 builds a minimal faststart MP4: ftyp, moov with one
// video trak whose sample entry carries the given child boxes, mdat.
func episodeMP4(entry string, children ...[]byte) []byte {
	visual := make([]byte, 78)
	for _, c := range children {
		visual = append(visual, c...)
	}
	stsd := mp4BoxBytes("stsd", append([]byte{0, 0, 0, 0, 0, 0, 0, 1}, mp4BoxBytes(entry, visual)...))
	stbl := mp4BoxBytes("stbl", stsd)
	minf := mp4BoxBytes("minf", stbl)
	mdia := mp4BoxBytes("mdia", minf)
	trak := mp4BoxBytes("trak", mdia)
	moov := mp4BoxBytes("moov", trak)
	out := mp4BoxBytes("ftyp", []byte("isom\x00\x00\x00\x00isom"))
	out = append(out, moov...)
	return append(out, mp4BoxBytes("mdat", []byte{1, 2, 3, 4})...)
}

var colr709 = mp4BoxBytes("colr", []byte("nclx\x00\x01\x00\x01\x00\x01\x00"))

func TestColorDescOf(t *testing.T) {
	hvcC := mp4BoxBytes("hvcC", make([]byte, 23))
	sinf := mp4BoxBytes("sinf", mp4BoxBytes("frma", []byte("hvc1")))
	for _, c := range []struct {
		name          string
		data          []byte
		present, know bool
	}{
		{"declared, clear entry", episodeMP4("hvc1", hvcC, colr709), true, true},
		{"declared, encrypted entry", episodeMP4("encv", hvcC, colr709, sinf), true, true},
		{"missing, clear entry", episodeMP4("hvc1", hvcC), false, true},
		{"missing, encrypted entry", episodeMP4("encv", hvcC, sinf), false, true},
		{"missing, avc", episodeMP4("avc1", mp4BoxBytes("avcC", make([]byte, 7))), false, true},
		{"truncated moov", episodeMP4("hvc1", hvcC, colr709)[:40], false, false},
		{"not mp4", []byte("clear-media-fixture"), false, false},
		{"empty", nil, false, false},
	} {
		path := filepath.Join(t.TempDir(), "ep.mp4")
		if err := os.WriteFile(path, c.data, 0o644); err != nil {
			t.Fatal(err)
		}
		present, known := colorDescOf(path)
		if present != c.present || known != c.know {
			t.Errorf("%s: got present=%v known=%v, want %v/%v", c.name, present, known, c.present, c.know)
		}
	}
	if present, known := colorDescOf(filepath.Join(t.TempDir(), "gone.mp4")); present || known {
		t.Errorf("gone file: got %v/%v, want unknown", present, known)
	}
}

// A moov behind the media data (a whole download in the clear) is
// found by skipping mdat by size, without reading it.
func TestColorDescMoovAfterMdat(t *testing.T) {
	data := episodeMP4("hvc1", colr709)
	// Reorder to ftyp, mdat, moov.
	ftypLen := 8 + len("isom\x00\x00\x00\x00isom")
	ftyp := data[:ftypLen]
	rest := data[ftypLen:]
	moovLen := len(rest) - 12
	reordered := append(append(append([]byte{}, ftyp...), rest[moovLen:]...), rest[:moovLen]...)
	present, known := mp4ColorDesc(bytes.NewReader(reordered), int64(len(reordered)))
	if !present || !known {
		t.Errorf("moov after mdat: got %v/%v, want declared", present, known)
	}
}

// The status verdict is cached per key once known, and an unknown
// header stays the safe false until the file is there to read.
func TestStatusColorDesc(t *testing.T) {
	l := &library{dir: t.TempDir(), jobs: map[string]*job{}}
	if st := l.status("123"); st.ColorDesc {
		t.Fatal("no file yet: verdict must be the safe false")
	}
	if err := os.WriteFile(l.path("123"), episodeMP4("hvc1", colr709), 0o644); err != nil {
		t.Fatal(err)
	}
	if st := l.status("123"); !st.ColorDesc {
		t.Fatal("declared stream: status must say colorDesc")
	}
	if err := os.WriteFile(l.path("456"), episodeMP4("hvc1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if st := l.status("456"); st.ColorDesc {
		t.Fatal("missing description: status must not say colorDesc")
	}
}

// The page applies the overlay exit per video element, only for a
// stream without a colour description, defaulting to the safe side.
func TestPlayerPageConditionalOverlay(t *testing.T) {
	for _, want := range []string{
		"body.win video.nooverlay{filter:brightness(1.001);opacity:.999}",
		"body.win #v2.shown.nooverlay{opacity:.999}",
		`<video id="v" class="nooverlay"`,
		`<video id="v2" class="nooverlay"`,
		"el.classList.toggle('nooverlay', !colorDesc)",
		"setOverlay(v, st.colorDesc)",
		"v.classList.add('nooverlay')",
		"spare.el.classList.add('nooverlay')",
		"setOverlay(spare.el, st.colorDesc)",
	} {
		if !strings.Contains(playerHTML, want) {
			t.Errorf("player page missing %q", want)
		}
	}
	if strings.Contains(playerHTML, "body.win video{") {
		t.Error("unconditional overlay exit is still in the page")
	}
}
