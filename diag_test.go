package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The diagnostic build must actually record: native lines and the
// page's batched lines land in data/debug.log, and the player page
// carries the HUD and the probes (rAF, longtask, wake sampling).
func TestDiagLogAndHandler(t *testing.T) {
	oldOverride, oldFile, oldPath := configOverride, diag.file, diag.path
	defer func() {
		configOverride = oldOverride
		diag.mu.Lock()
		if diag.file != nil && diag.file != oldFile {
			_ = diag.file.Close()
		}
		diag.file, diag.path = oldFile, oldPath
		diag.mu.Unlock()
	}()
	t.Setenv("ZEROPLAYER_DIAG", "1") // recording is opt-in now
	configOverride = t.TempDir()
	diag.mu.Lock()
	diag.file, diag.path = nil, ""
	diag.mu.Unlock()

	diagInit("test")
	diagf("native", "play ep=%d", 56)
	req := httptest.NewRequest(http.MethodPost, "/diag", strings.NewReader("00:00:01.000 chrome on=true\n00:00:02.000 snap fps=0\n"))
	rec := httptest.NewRecorder()
	diagHandler(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("diag handler status %d", rec.Code)
	}
	diag.mu.Lock()
	_ = diag.file.Sync()
	diag.mu.Unlock()

	b, err := os.ReadFile(filepath.Join(configOverride, "debug.log"))
	if err != nil {
		t.Fatal(err)
	}
	log := string(b)
	for _, want := range []string{"session start", "[native] play ep=56", "[page] 00:00:01.000 chrome on=true", "[page] 00:00:02.000 snap fps=0"} {
		if !strings.Contains(log, want) {
			t.Errorf("debug.log missing %q:\n%s", want, log)
		}
	}
}

func TestPlayerPageDiagProbes(t *testing.T) {
	for _, want := range []string{
		`id="diag"`, "diagFlush", "fetch('/diag'", "PerformanceObserver",
		"diagRaf", "barOp.now=", "barOp.raf=", "barOp.250ms=",
		"sinceMove=", "dmLoad", "poll.phase", "Backquote",
		"hud: false", `id="diag" class="off"`, "if (!DIAG) return;",
	} {
		if !strings.Contains(playerHTML, want) {
			t.Errorf("player page missing diag probe %q", want)
		}
	}
}
