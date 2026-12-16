package hongguo

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"
)

// Full audit: every entry surface (categories, ranks, search, hot boards)
// sampled, episodes + first-episode playback per series.
// ZEROPLAYER_LIVE=1 go test -run LiveAudit ./internal/hongguo -v -timeout 30m
func TestLiveAudit(t *testing.T) {
	if os.Getenv("ZEROPLAYER_LIVE") == "" {
		t.Skip("set ZEROPLAYER_LIVE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()

	type sample struct{ src, id, title string }
	var samples []sample
	seen := map[string]bool{}
	add := func(src string, items []Series, n int) {
		step := 1
		if len(items) > n {
			step = len(items) / n
		}
		for i := 0; i < len(items) && n > 0; i += step {
			s := items[i]
			if seen[s.ID] {
				continue
			}
			seen[s.ID] = true
			samples = append(samples, sample{src, s.ID, s.Title})
			n--
		}
	}
	for _, c := range Categories {
		p, err := Browse(ctx, c.Slug, 1)
		if err != nil {
			t.Logf("BROWSE FAIL %s: %v", c.Slug, err)
			continue
		}
		t.Logf("browse %s: %d items genres=%d", c.Slug, len(p.Items), len(p.Genres))
		add("browse/"+c.Slug, p.Items, 8)
		// one genre page per category
		if len(p.Genres) > 0 {
			gp, err := BrowseGenre(ctx, c.Slug, p.Genres[0].Slug, 1)
			if err != nil {
				t.Logf("GENRE FAIL %s/%s: %v", c.Slug, p.Genres[0].Slug, err)
			} else {
				add("genre/"+c.Slug, gp.Items, 3)
			}
		}
		// page 2
		p2, err := Browse(ctx, c.Slug, 2)
		if err == nil {
			add("browse2/"+c.Slug, p2.Items, 3)
		}
	}
	for _, r := range Rankings {
		p, err := Rank(ctx, r.Slug, 1)
		if err != nil {
			t.Logf("RANK FAIL %s: %v", r.Slug, err)
			continue
		}
		t.Logf("rank %s: %d items", r.Slug, len(p.Items))
		add("rank/"+r.Slug, p.Items, 5)
	}
	keywords := []string{"总裁", "修仙", "合集", "老祖宗", "第二季", "重生", "穿越", "甜宠", "漫剧", "AI", "赘婿", "战神", "萌宝", "年代", "悬疑", "都市"}
	for _, kw := range keywords {
		p, err := Search(ctx, kw, 1)
		if err != nil {
			t.Logf("SEARCH FAIL %s: %v", kw, err)
			continue
		}
		add("search/"+kw, p.Items, 5)
	}
	if hs, err := HotSearch(ctx); err == nil {
		t.Logf("hotsearch: %d queries", len(hs))
	} else {
		t.Logf("HOTSEARCH FAIL: %v", err)
	}

	sort.Slice(samples, func(i, j int) bool { return samples[i].src < samples[j].src })
	t.Logf("total samples: %d", len(samples))
	stats := map[string][3]int{} // src -> total, epFail, playFail
	for _, s := range samples {
		st := stats[s.src]
		st[0]++
		d, err := Episodes(ctx, s.id)
		if err != nil {
			st[1]++
			t.Logf("EPFAIL [%s] %s %q: %v", s.src, s.id, s.title, err)
			stats[s.src] = st
			continue
		}
		if len(d.VIDs) == 0 {
			st[1]++
			t.Logf("EPEMPTY [%s] %s %q", s.src, s.id, s.title)
			stats[s.src] = st
			continue
		}
		info, err := ResolvePlay(ctx, d.VIDs[0], 0)
		if err != nil {
			st[2]++
			t.Logf("PLAYFAIL [%s] %s %q eps=%d vid=%s: %v", s.src, s.id, s.title, len(d.VIDs), d.VIDs[0], err)
		} else {
			_ = info
		}
		stats[s.src] = st
	}
	var lines []string
	for src, st := range stats {
		lines = append(lines, fmt.Sprintf("%-24s total=%d epFail=%d playFail=%d", src, st[0], st[1], st[2]))
	}
	sort.Strings(lines)
	t.Logf("=== MATRIX ===\n%s", strings.Join(lines, "\n"))
	// The audit used to be log-only, so a broad upstream breakage
	// still produced a green probe. Individual sample failures can be
	// legit (delisted series), but a high failure rate is a real
	// regression and must turn the probe red.
	total, failed := 0, 0
	for _, st := range stats {
		total += st[0]
		failed += st[1] + st[2]
	}
	if total == 0 {
		t.Fatal("audit collected no samples: every entry surface failed")
	}
	if failed*4 > total {
		t.Fatalf("audit failure rate too high: %d/%d samples failed episodes/playback", failed, total)
	}
	t.Logf("audit failure rate: %d/%d", failed, total)
}
