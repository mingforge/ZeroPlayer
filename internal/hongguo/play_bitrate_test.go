package hongguo

import (
	"encoding/json"
	"testing"
)

func TestSortPlayCandidatesBitrate(t *testing.T) {
	mk := func(px, rank, br int, url string) playCandidate {
		return playCandidate{item: videoItem{MainURL: url}, rank: rank, pixels: px, bitrate: br}
	}
	cands := []playCandidate{
		mk(1080, 0, 500_000, "1080-low"),
		mk(720, 0, 9_000_000, "720-huge"),
		mk(1080, 0, 1_500_000, "1080-high"),
		mk(1080, 1, 3_000_000, "1080-hevc"),
		mk(1080, 0, 0, "1080-unknown"),
	}
	sortPlayCandidates(cands)
	want := []string{"1080-high", "1080-low", "1080-unknown", "1080-hevc", "720-huge"}
	for i, w := range want {
		if cands[i].item.MainURL != w {
			t.Fatalf("pos %d = %s, want %s (all: %v)", i, cands[i].item.MainURL, w, cands)
		}
	}
}

func TestVideoItemBitrateParsing(t *testing.T) {
	var it videoItem
	if err := json.Unmarshal([]byte(`{"video_meta":{"definition":"1080p","vwidth":1080,"vheight":1924,"bitrate":750868,"codec_type":"bytevc1"}}`), &it); err != nil {
		t.Fatal(err)
	}
	if it.bitrate() != 750868 {
		t.Fatalf("bitrate=%d", it.bitrate())
	}
	var top videoItem
	if err := json.Unmarshal([]byte(`{"bitrate":"123456"}`), &top); err != nil {
		t.Fatal(err)
	}
	if top.bitrate() != 123456 {
		t.Fatalf("top bitrate=%d", top.bitrate())
	}
}

func TestQualityOptionsOf(t *testing.T) {
	mk := func(px, rank, br int, codec string) playCandidate {
		return playCandidate{rank: rank, pixels: px, bitrate: br, codec: codec}
	}
	cands := []playCandidate{
		mk(1080, 0, 544_752, "h264"),
		mk(720, 0, 400_000, "h264"),
		mk(1080, 0, 750_868, "h264"),
		mk(1080, 1, 900_000, "bytevc1"),
		mk(360, 0, 0, "h264"),
	}
	sortPlayCandidates(cands)
	qualities, options := qualityOptionsOf(cands)
	if len(qualities) != 3 || qualities[0] != 1080 || qualities[1] != 720 || qualities[2] != 360 {
		t.Fatalf("qualities=%v", qualities)
	}
	// The menu's top entry is the actual 1080P tier at its highest
	// H.264 bitrate, not a generic automatic label.
	if options[0].Pixels != 1080 || options[0].Bitrate != 750_868 || options[0].Codec != "h264" {
		t.Fatalf("top option=%+v", options[0])
	}
	if options[1].Bitrate != 400_000 || options[2].Bitrate != 0 {
		t.Fatalf("options=%+v", options)
	}
}
