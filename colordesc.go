package main

import (
	"encoding/binary"
	"io"
	"os"
)

// colorDescOf reports whether the episode file at path declares a
// colour description (an MP4 colr box in the video sample entry).
// Some series' renditions omit it entirely — SPS VUI and colr both
// missing — and on Windows Chromium then guesses a DXGI colour
// space whose hardware overlay plane can present above the whole
// player page at some window sizes, hiding every overlay while the
// video plays (real machine, 2026-12-19). The player page keeps
// such video out of overlay promotion; a stream that declares its
// colour keeps the direct overlay path.
//
// known is false when the header cannot be read yet (the file is
// still growing, or its structure is unfamiliar); the caller treats
// unknown as missing, the safe side. The header is already on disk
// when an episode becomes playable — a streaming download writes it
// first, a whole one is faststart — so this costs no request and
// does not delay playback.
func colorDescOf(path string) (present, known bool) {
	f, err := os.Open(path)
	if err != nil {
		return false, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() < 8 {
		return false, false
	}
	return mp4ColorDesc(f, st.Size())
}

// mp4ColorDesc walks the top-level boxes by their headers alone,
// skipping media data by size, and reads the moov it finds.
func mp4ColorDesc(r io.ReaderAt, size int64) (present, known bool) {
	hdr := make([]byte, 16)
	for at := int64(0); at+8 <= size; {
		if _, err := r.ReadAt(hdr, at); err != nil {
			return false, false
		}
		boxSize := int64(binary.BigEndian.Uint32(hdr))
		typ := string(hdr[4:8])
		head := int64(8)
		switch boxSize {
		case 1:
			boxSize = int64(binary.BigEndian.Uint64(hdr[8:]))
			head = 16
		case 0:
			boxSize = size - at
		}
		if boxSize < head || at+boxSize > size {
			return false, false // still growing, or not an MP4 we know
		}
		if typ == "moov" {
			if boxSize-head > 64<<20 {
				return false, false
			}
			body := make([]byte, boxSize-head)
			if _, err := r.ReadAt(body, at+head); err != nil {
				return false, false
			}
			return moovColorDesc(body)
		}
		at += boxSize
	}
	return false, false
}

// moovColorDesc looks for a colr box among the video sample entry's
// children. A video entry without one is a conclusive missing.
func moovColorDesc(moov []byte) (present, known bool) {
	for _, trak := range boxesNamed(moov, "trak") {
		stbl := trak
		ok := true
		for _, name := range []string{"mdia", "minf", "stbl"} {
			if stbl, ok = firstBox(stbl, name); !ok {
				break
			}
		}
		if !ok {
			continue
		}
		stsd, ok := firstBox(stbl, "stsd")
		if !ok || len(stsd) < 8 {
			continue
		}
		entries := splitBoxes(stsd[8:]) // past version/flags and entry count
		for _, e := range entries {
			switch e.typ {
			case "encv", "hvc1", "hev1", "avc1", "mp4v", "vp09", "av01":
			default:
				continue // audio and the rest say nothing about colour
			}
			// A visual sample entry's fixed fields run 78 bytes;
			// its child boxes (hvcC, colr, pasp, sinf…) follow.
			if len(e.body) < 78 {
				return false, false
			}
			for _, c := range splitBoxes(e.body[78:]) {
				if c.typ == "colr" {
					return true, true
				}
			}
			return false, true
		}
	}
	return false, false
}

type rawBox struct {
	typ  string
	body []byte
}

// splitBoxes splits a box sequence, stopping at the first box that
// does not fit rather than failing the whole parse.
func splitBoxes(b []byte) []rawBox {
	var out []rawBox
	for len(b) >= 8 {
		size := int64(binary.BigEndian.Uint32(b))
		head := int64(8)
		switch size {
		case 1:
			if len(b) < 16 {
				return out
			}
			size = int64(binary.BigEndian.Uint64(b[8:]))
			head = 16
		case 0:
			size = int64(len(b))
		}
		if size < head || size > int64(len(b)) {
			return out
		}
		out = append(out, rawBox{string(b[4:8]), b[head:size]})
		b = b[size:]
	}
	return out
}

func boxesNamed(b []byte, typ string) [][]byte {
	var out [][]byte
	for _, x := range splitBoxes(b) {
		if x.typ == typ {
			out = append(out, x.body)
		}
	}
	return out
}

func firstBox(b []byte, typ string) ([]byte, bool) {
	for _, x := range splitBoxes(b) {
		if x.typ == typ {
			return x.body, true
		}
	}
	return nil, false
}
