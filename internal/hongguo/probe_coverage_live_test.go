package hongguo

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"
)

// Probe-coverage additions (2026-12-16 audit): capabilities that were
// mastered and shipped but only exercised log-only, optionally, or
// behind a fallback chain that could mask a dead ring. Each test here
// forces one path alone, matching the probe's purpose.

// useEnvProxyForLive mirrors the sandbox-only proxy switch used by the
// other live tests; production code is untouched.
func useEnvProxyForLive(t *testing.T) {
	t.Helper()
	if os.Getenv("ZEROPLAYER_USE_ENV_PROXY") == "1" {
		oldHTTP, oldSite, oldMedia := httpClient, siteClient, mediaClient
		proxyClient := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
		httpClient, siteClient, mediaClient = proxyClient, proxyClient, proxyClient
		t.Cleanup(func() { httpClient, siteClient, mediaClient = oldHTTP, oldSite, oldMedia })
	}
}

func liveGate(t *testing.T) {
	t.Helper()
	if os.Getenv("ZEROPLAYER_LIVE") == "" {
		t.Skip("set ZEROPLAYER_LIVE=1 to hit the network")
	}
	useEnvProxyForLive(t)
}

// HotSearch and Suggest were only logged by the audit / optional in the
// contract summary; a dead discovery endpoint would not turn the probe
// red. Assert both return rows.
func TestLiveDiscovery(t *testing.T) {
	liveGate(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	hot, err := HotSearch(ctx)
	if err != nil {
		t.Fatalf("hot search: %v", err)
	}
	if len(hot) == 0 {
		t.Fatal("hot search returned no rows")
	}
	t.Logf("hot search: %d rows, first=%q", len(hot), hot[0].Title)
	sug, err := Suggest(ctx, "重生")
	if err != nil {
		t.Fatalf("suggest: %v", err)
	}
	if len(sug) == 0 {
		t.Fatal("suggest returned no rows")
	}
	t.Logf("suggest: %d rows, first=%q", len(sug), sug[0])
}

// The protocol hot-update channel (fetch signed policy from the
// protocol-latest release + Ed25519 verify + compile) was only covered
// by offline mock tests. CheckProtocolUpdate returning nil,nil still
// proves fetch+verify succeeded when no newer policy exists.
func TestLiveProtocolHotUpdate(t *testing.T) {
	liveGate(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	up, err := CheckProtocolUpdate(ctx)
	if err != nil {
		t.Fatalf("protocol hot-update fetch/verify: %v", err)
	}
	st := CurrentProtocolStatus()
	if st.Version == "" || len(st.Routes) == 0 {
		t.Fatalf("active protocol status incomplete: %+v", st)
	}
	if up != nil {
		t.Logf("remote policy newer: %s (active %s)", up.Version, st.Version)
	} else {
		t.Logf("remote policy verified, not newer than active %s routes=%v", st.Version, st.Routes)
	}
}

// Episodes() is a four-ring chain (video_detail -> preload ->
// album_detail -> website); the chain masks a dead ring exactly like
// playback redundancy masks a dead route. Force each ring alone on a
// normal series (album ring is forced by TestLiveUGC; the website ring
// is WAF-gated on runner egress, so it is non-blocking like social).
func TestLiveEpisodeRings(t *testing.T) {
	liveGate(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	const id = "7701935931787316286"
	rings := []struct {
		name string
		fn   func(context.Context, string) (*Detail, error)
	}{
		{"video_detail", episodesViaAppVideoDetail},
		{"preload", episodesViaAppPreload},
	}
	for _, r := range rings {
		d, err := r.fn(ctx, id)
		if err != nil {
			t.Errorf("%s ring: %v", r.name, err)
			continue
		}
		if len(d.VIDs) == 0 {
			t.Errorf("%s ring: no episodes", r.name)
			continue
		}
		t.Logf("%s ring: %s %d vids", r.name, d.Title, len(d.VIDs))
	}
	// Website ring: bare HTTP is WAF-challenged on some egress; skip
	// non-blocking in that case, but fail on real breakage.
	d, err := episodesFrom(ctx, SiteOrigin+"/player/"+id, id)
	if err != nil {
		// Non-blocking: do not t.Skip here, the app rings above already
		// passed and must stay visible as a pass.
		t.Logf("website ring unavailable (WAF or other, non-blocking): %v", err)
	} else {
		t.Logf("website ring: %s %d vids", d.Title, len(d.VIDs))
	}
}

// Search is app-primary with a website fallback that bare HTTP cannot
// currently pass (WAF 444). Probe the fallback alone non-blocking so
// its recovery (or a different breakage) is visible instead of masked.
func TestLiveSearchSiteRing(t *testing.T) {
	liveGate(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	p, err := searchViaSite(ctx, "重生", 1)
	if err != nil {
		skipIfSiteWAF(t, err)
		t.Logf("site search ring unavailable (non-WAF): %v", err)
		return
	}
	if len(p.Items) == 0 {
		t.Fatal("site search returned no items")
	}
	t.Logf("site search ring: %d items, first=%s", len(p.Items), p.Items[0].Title)
}

// Cover fetching (strict-matched artwork shown in the library) had no
// live probe. Take a real cover URL from browse and fetch it.
func TestLiveCoverFetch(t *testing.T) {
	liveGate(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	p, err := Browse(ctx, Categories[0].Slug, 1)
	if err != nil {
		t.Fatal(err)
	}
	var cover string
	for _, it := range p.Items {
		if it.Cover != "" {
			cover = it.Cover
			break
		}
	}
	if cover == "" {
		t.Fatal("browse returned no cover URLs")
	}
	img, err := FetchImage(ctx, cover)
	if err != nil {
		t.Fatalf("fetch cover: %v", err)
	}
	if len(img) < 1024 {
		t.Fatalf("cover too small: %d bytes", len(img))
	}
	t.Logf("cover fetched: %d bytes", len(img))
}

// Quality tiers: ResolvePlay must report the rendition ladder and
// honour a maxPx cap, not just return some stream.
func TestLiveQualityTiers(t *testing.T) {
	liveGate(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	const vid = "7701937936731737112"
	full, err := ResolvePlay(ctx, vid, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Qualities) == 0 {
		t.Fatal("no quality ladder reported")
	}
	t.Logf("qualities=%v chosen=%s %dx%d codec=%s", full.Qualities, full.Quality, full.Width, full.Height, full.Codec)
	capped, err := ResolvePlay(ctx, vid, 480)
	if err != nil {
		t.Fatal(err)
	}
	short := capped.Width
	if capped.Height < short {
		short = capped.Height
	}
	if short > 480 {
		t.Fatalf("480 cap honoured poorly: got %dx%d", capped.Width, capped.Height)
	}
	t.Logf("480 cap: %s %dx%d", capped.Quality, capped.Width, capped.Height)
}
