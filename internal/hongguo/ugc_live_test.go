package hongguo

import (
	"context"
	"os"
	"testing"
	"time"
)

// UGC collections (content_type 1001) resolve episodes via album_detail
// and playback via the "1001" mixed_video_id_map key.
// go test -run LiveUGC ./internal/hongguo -v (with ZEROPLAYER_LIVE=1)
func TestLiveUGC(t *testing.T) {
	if os.Getenv("ZEROPLAYER_LIVE") == "" {
		t.Skip("set ZEROPLAYER_LIVE=1 to hit the network")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	d, err := Episodes(ctx, "7660074631004425240") // 《我那迷人的老祖宗》
	if err != nil {
		t.Fatal(err)
	}
	if len(d.VIDs) == 0 {
		t.Fatal("no UGC episodes")
	}
	t.Logf("ugc episodes: %s %d vids", d.Title, len(d.VIDs))
	info, err := ResolvePlay(ctx, d.VIDs[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("play: codec=%s q=%s %dx%d", info.Codec, info.Quality, info.Width, info.Height)
}
