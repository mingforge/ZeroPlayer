package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zeroplayer/internal/hongguo"
)

// The choices the user makes in the player — volume and mute, speed,
// danmaku on/off and its style — survive a restart: they are kept in
// settings.json natively, because the player page's random loopback
// port makes its localStorage a new origin every launch.
func TestPlayerPrefsSettings(t *testing.T) {
	configOverride = t.TempDir()
	if s := loadSettings(); s.playerPrefs != defaultPlayerPrefs() {
		t.Fatalf("defaults: %+v, want %+v", s.playerPrefs, defaultPlayerPrefs())
	}
	want := playerPrefs{
		Volume: 0.35, Muted: true, Speed: 1.5,
		Danmaku: false, DanmakuSize: 1.25, DanmakuColor: "#ffe14d", DanmakuOpacity: 0.7,
	}
	s := loadSettings()
	s.playerPrefs = want
	saveSettings(s)
	deadline := time.Now().Add(2 * time.Second)
	for loadSettings().playerPrefs != want && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := loadSettings().playerPrefs; got != want {
		t.Fatalf("saved: %+v, want %+v", got, want)
	}
	// Values outside the choices the player offers fall back to the
	// default for that preference; the rest are kept.
	invalid := `{"volume":7,"muted":true,"speed":9,"danmaku":false,` +
		`"danmakuSize":2,"danmakuColor":"red","danmakuOpacity":0.3}`
	if err := os.WriteFile(filepath.Join(configOverride, "settings.json"), []byte(invalid), 0o644); err != nil {
		t.Fatal(err)
	}
	want = defaultPlayerPrefs()
	want.Muted, want.Danmaku = true, false
	if got := loadSettings().playerPrefs; got != want {
		t.Fatalf("invalid: %+v, want %+v", got, want)
	}
	// A settings file from before these preferences existed keeps the
	// defaults for the ones it does not mention.
	if err := os.WriteFile(filepath.Join(configOverride, "settings.json"), []byte(`{"volume":0.5}`), 0o644); err != nil {
		t.Fatal(err)
	}
	want = defaultPlayerPrefs()
	want.Volume = 0.5
	if got := loadSettings().playerPrefs; got != want {
		t.Fatalf("legacy: %+v, want %+v", got, want)
	}
}

// POST /prefs reports the user's choices to the app and the next page
// load starts with them; a report with any bad value is ignored whole.
func TestPlayerPrefsEndpoint(t *testing.T) {
	var got playerPrefs
	var called bool
	lib := &library{dir: t.TempDir(), jobs: map[string]*job{}, quals: map[string][]hongguo.QualityOption{}}
	srv, err := startMediaServer(lib, playerEvents{prefs: func(p playerPrefs) {
		called, got = true, p
	}})
	if err != nil {
		t.Fatal(err)
	}
	saved := playerPrefs{
		Volume: 0.35, Muted: true, Speed: 1.5,
		Danmaku: false, DanmakuSize: 1.25, DanmakuColor: "#ffe14d", DanmakuOpacity: 0.7,
	}
	srv.setPlayerPrefs(saved)
	resp, err := http.Get(srv.base + "/player")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	for _, want := range []string{
		`"volume":0.35`, `"muted":true`, `"speed":1.5`, `"danmaku":false`,
		`"danmakuSize":1.25`, `"danmakuColor":"#ffe14d"`, `"danmakuOpacity":0.7`,
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("player page does not start with %s", want)
		}
	}
	post := func(query string) {
		resp, err := http.Post(srv.base+"/prefs?"+query, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("POST /prefs?%s: status %d", query, resp.StatusCode)
		}
	}
	post("volume=0.6&muted=0&speed=2&danmaku=1&danmakuSize=0.8&danmakuColor=%237fe7dc&danmakuOpacity=0.85")
	want := playerPrefs{Volume: 0.6, Speed: 2, Danmaku: true, DanmakuSize: 0.8, DanmakuColor: "#7fe7dc", DanmakuOpacity: 0.85}
	if !called || got != want {
		t.Fatalf("POST /prefs: called %v got %+v, want %+v", called, got, want)
	}
	called = false
	post("volume=0.6&muted=0&speed=9&danmaku=1&danmakuSize=0.8&danmakuColor=&danmakuOpacity=0.85")
	if called {
		t.Fatal("prefs event called for a report with an out-of-range speed")
	}
	post("volume=0.6&muted=0&speed=2&danmaku=1&danmakuSize=0.8&danmakuColor=red&danmakuOpacity=0.85")
	if called {
		t.Fatal("prefs event called for a report with an unknown danmaku colour")
	}
}

// Only the user's own controls save the preferences; generic
// volumechange/ratechange saving would also catch the player's
// internal changes. Nothing in the page uses localStorage any more:
// its origin changes every launch.
func TestPlayerPagePrefsSave(t *testing.T) {
	for _, want := range []string{
		"const PREFS = {{PREFS}};",
		"let speedPref = PREFS.speed;",
		"function savePrefs()",
		"prefsTimer = setTimeout(flushPrefs, 250);",
		"fetch('/prefs?' + q, {method: 'POST', keepalive: true})",
		"addEventListener('beforeunload', () => { if (prefsTimer) flushPrefs(); });",
		"on: PREFS.danmaku",
		"dm.on = !dm.on; savePrefs();",
		"el.volume = Math.max(0, Math.min(1, PREFS.volume))",
	} {
		if !strings.Contains(playerHTML, want) {
			t.Errorf("player page missing %q", want)
		}
	}
	for _, bad := range []string{"localStorage.getItem", "localStorage.setItem", "store.get(", "store.set("} {
		if strings.Contains(playerHTML, bad) {
			t.Errorf("player page still uses %q", bad)
		}
	}
	if n := strings.Count(playerHTML, "savePrefs();"); n < 10 {
		t.Errorf("savePrefs called %d times, want volume, speed and danmaku controls", n)
	}
}
