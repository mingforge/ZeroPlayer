package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"zeroplayer/internal/hongguo"
)

func TestPrefetchTargets(t *testing.T) {
	for _, tc := range []struct {
		index, total int
		want         []int
	}{
		{0, 10, []int{1, 2}},
		{7, 10, []int{8, 9}},
		{8, 10, []int{9}},
		{9, 10, nil},
		{0, 1, nil},
	} {
		got := prefetchTargets(tc.index, tc.total)
		if len(got) != len(tc.want) {
			t.Fatalf("prefetchTargets(%d, %d) = %v, want %v", tc.index, tc.total, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("prefetchTargets(%d, %d) = %v, want %v", tc.index, tc.total, got, tc.want)
			}
		}
	}
}

// prefetchFixture is an app playing episode 0 of four, with a library in
// a temp dir and resolvePlay stubbed to a local server. resolved records
// the vids resolved, in order.
type prefetchFixture struct {
	app      *app
	detail   *hongguo.Detail
	mu       sync.Mutex
	resolved []string
}

func newPrefetchFixture(t *testing.T, resolve func(vid string) (*hongguo.PlayInfo, error)) *prefetchFixture {
	t.Helper()
	f := &prefetchFixture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("clear-media-fixture"))
	}))
	t.Cleanup(srv.Close)
	old := resolvePlay
	t.Cleanup(func() { resolvePlay = old })
	resolvePlay = func(ctx context.Context, vid string, px int) (*hongguo.PlayInfo, error) {
		f.mu.Lock()
		f.resolved = append(f.resolved, vid)
		f.mu.Unlock()
		if resolve != nil {
			return resolve(vid)
		}
		return &hongguo.PlayInfo{VID: vid, URL: srv.URL + "/" + vid, Quality: "1080P", Width: 1920, Height: 1080}, nil
	}
	lib := &library{dir: t.TempDir(), jobs: map[string]*job{}, quals: map[string][]hongguo.QualityOption{}}
	lib.limit.Store(1 << 30)
	f.detail = &hongguo.Detail{
		Series: hongguo.Series{ID: "s1", Title: "剧"},
		VIDs:   []string{"v0", "v1", "v2", "v3"},
	}
	f.app = &app{lib: lib, detail: f.detail, current: 0, playSeq: 1}
	return f
}

func (f *prefetchFixture) resolvedVids() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.resolved...)
}

func (f *prefetchFixture) jobOf(key string) *job {
	f.app.lib.mu.Lock()
	defer f.app.lib.mu.Unlock()
	return f.app.lib.jobs[key]
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func doneJob() *job {
	j := &job{done: make(chan struct{})}
	close(j.done)
	return j
}

// The chain prepares the next episode and the one after it — media only
// for the second — and nothing deeper.
func TestPrefetchAheadTwoEpisodes(t *testing.T) {
	f := newPrefetchFixture(t, nil)
	// The next episode is already on disk; only v2 needs resolving.
	if err := os.WriteFile(f.app.lib.path("v1"), []byte("cached"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.prefetchAhead(1, 0, f.detail, 0, doneJob())
	waitFor(t, "v2 cached", func() bool { return f.app.lib.cached("v2") })
	if got := f.resolvedVids(); len(got) != 1 || got[0] != "v2" {
		t.Fatalf("resolved = %v, want [v2]", got)
	}
	if f.jobOf("v3") != nil {
		t.Fatal("prefetched past the depth: v3 has a job")
	}
}

// Steps run one at a time: v2 is not resolved while v1 is still
// downloading, so prefetching never bursts at the API or competes for
// bandwidth with what is ahead of it.
func TestPrefetchAheadSequential(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1" {
			<-release
		}
		_, _ = w.Write([]byte("clear-media-fixture"))
	}))
	defer srv.Close()
	f := newPrefetchFixture(t, func(vid string) (*hongguo.PlayInfo, error) {
		return &hongguo.PlayInfo{VID: vid, URL: srv.URL + "/" + vid, Quality: "1080P", Width: 1920, Height: 1080}, nil
	})
	f.app.prefetchAhead(1, 0, f.detail, 0, doneJob())
	waitFor(t, "v1 resolved", func() bool { return len(f.resolvedVids()) == 1 })
	// Give a wrongly-parallel chain its chance to resolve v2.
	time.Sleep(150 * time.Millisecond)
	if got := f.resolvedVids(); len(got) != 1 {
		t.Fatalf("resolved = %v while v1 still downloading, want [v1]", got)
	}
	close(release)
	waitFor(t, "v2 cached", func() bool { return f.app.lib.cached("v2") })
	if got := f.resolvedVids(); len(got) != 2 || got[1] != "v2" {
		t.Fatalf("resolved = %v, want [v1 v2]", got)
	}
}

// A jump, a series change or a quality change before a step starts
// stops the chain: nothing is resolved for the episode left behind.
func TestPrefetchAheadInvalidated(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(f *prefetchFixture)
	}{
		{"jump", func(f *prefetchFixture) { f.app.playSeq++; f.app.current = 3 }},
		{"series", func(f *prefetchFixture) {
			f.app.detail = &hongguo.Detail{Series: hongguo.Series{ID: "s2"}, VIDs: []string{"w0", "w1"}}
			f.app.playSeq++
		}},
		{"quality", func(f *prefetchFixture) { f.app.quality = 720; f.app.playSeq++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPrefetchFixture(t, nil)
			playing := &job{done: make(chan struct{})}
			f.app.prefetchAhead(1, 0, f.detail, 0, playing)
			tc.mutate(f)
			close(playing.done)
			time.Sleep(150 * time.Millisecond)
			if got := f.resolvedVids(); len(got) != 0 {
				t.Fatalf("resolved = %v after %s, want none", got, tc.name)
			}
			if f.jobOf("v1") != nil || f.jobOf("v2") != nil {
				t.Fatalf("stale chain started a job after %s", tc.name)
			}
		})
	}
}

// A failed step stops the chain instead of resolving the next episode
// right behind the failure.
func TestPrefetchAheadFailureStopsChain(t *testing.T) {
	f := newPrefetchFixture(t, func(vid string) (*hongguo.PlayInfo, error) {
		return nil, errors.New("model unavailable")
	})
	f.app.prefetchAhead(1, 0, f.detail, 0, doneJob())
	waitFor(t, "v1 attempted", func() bool { return len(f.resolvedVids()) == 1 })
	time.Sleep(150 * time.Millisecond)
	if got := f.resolvedVids(); len(got) != 1 {
		t.Fatalf("resolved = %v after failure, want [v1] only", got)
	}
}
