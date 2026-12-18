package main

// Diagnostic logging for the bottom-bar wake investigation: the bar
// has been seen hit-testable yet invisible at the original window
// size on one series' first season, cured by maximize/resize, with
// danmaku bursting ~8s in or never arriving. Guessed fixes (width
// 1281, no frosted glass, glass repaint) all failed on the real
// machine, so this build records instead of guessing: native events
// and the player page's own measurements (rAF rate, long tasks,
// mousemove→class→computed-opacity delays, danmaku paging) go to
// data/debug.log beside the exe, and a small HUD in the player
// corner shows the live values. The page batches its lines to
// POST /diag; nothing here changes playback behaviour. Off by
// default now that it has done its job: set ZEROPLAYER_DIAG=1 or
// drop an empty diag.on beside debug.log (in the data dir) to
// record again. The HUD is off by default too (backquote).

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"zeroplayer/internal/hongguo"
)

var diag struct {
	mu   sync.Mutex
	file *os.File
	path string
}

// diagPath is where the diagnostic log lives: data/debug.log beside
// the exe in the portable layout (configDir is that data dir), the
// OS config dir otherwise — wherever the app keeps its data.
func diagPath() string { return filepath.Join(configDir(), "debug.log") }

// diagEnabled reports whether diagnostic recording is on: opt-in
// only, so a normal run writes no log and posts nothing.
func diagEnabled() bool {
	if os.Getenv("ZEROPLAYER_DIAG") != "" {
		return true
	}
	_, err := os.Stat(filepath.Join(configDir(), "diag.on"))
	return err == nil
}

const diagMaxBytes = 8 << 20 // rotate by truncation past this

// diagInit opens the log (appending) and writes the session header.
// Called once at startup; safe to call again (a no-op then).
func diagInit(version string) {
	if !diagEnabled() {
		return
	}
	diag.mu.Lock()
	defer diag.mu.Unlock()
	if diag.file != nil {
		return
	}
	diag.path = diagPath()
	_ = os.MkdirAll(filepath.Dir(diag.path), 0o755)
	if st, err := os.Stat(diag.path); err == nil && st.Size() > diagMaxBytes {
		_ = os.Truncate(diag.path, 0)
	}
	f, err := os.OpenFile(diag.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	diag.file = f
	diagWriteLocked(fmt.Sprintf("=== session start version=%s os=%s/%s pid=%d log=%s ===",
		version, runtime.GOOS, runtime.GOARCH, os.Getpid(), diag.path))
	// Danmaku paging lines come from inside the hongguo package.
	hongguo.DanmakuDiag = func(line string) { diagLine("danmaku", line) }
}

func diagWriteLocked(line string) {
	if diag.file == nil {
		return
	}
	_, _ = diag.file.WriteString(time.Now().Format("15:04:05.000") + " " + line + "\n")
}

// diagLine records one event under a source tag: [native], [page],
// [danmaku], [media]. Lines are single-line; embedded newlines in
// page batches are split by the handler before they get here.
func diagLine(src, line string) {
	diag.mu.Lock()
	defer diag.mu.Unlock()
	if diag.file == nil {
		return
	}
	diagWriteLocked("[" + src + "] " + strings.ReplaceAll(line, "\n", " "))
}

func diagf(src, format string, args ...any) { diagLine(src, fmt.Sprintf(format, args...)) }

// diagHandler receives the player page's batched log lines.
func diagHandler(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if err == nil {
		for _, line := range strings.Split(string(body), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				diagLine("page", line)
			}
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// episodePanelCalls counts native episode-grid rebuilds: the panel
// is rebuilt on every UI frame it is visible, so the per-second
// delta in the native snapshot is the native frame rate while the
// drawer is open — the counterpart to the page's rAF rate.
var episodePanelCalls atomic.Int64

// diagSnapshotLoop logs the native state once a second while the
// watch page is up: window bounds and state, drawer, the episode,
// the job, and how often the episode grid rebuilt in that second.
// The snapshot itself runs on the main thread via win.Update.
func (a *app) diagSnapshotLoop() {
	if !diagEnabled() {
		return
	}
	var lastPanel int64
	for range time.Tick(time.Second) {
		if a.win == nil {
			continue
		}
		// On the main thread: window bounds are native calls, and a
		// missing snapshot then itself shows the main thread stalled.
		a.win.Update(func() {
			if a.page != "watch" {
				return
			}
			b := a.win.Bounds()
			panel := episodePanelCalls.Load()
			title, total := "", 0
			if a.detail != nil {
				title, total = a.detail.Title, len(a.detail.VIDs)
			}
			phase, quality, codec := "", "", ""
			var bitrate int64
			if a.job != nil {
				phase, quality, codec, bitrate = a.job.Phase(), a.job.Quality(), a.job.Codec(), a.job.Bitrate()
			}
			diagf("native", "snap bounds=%d,%d %dx%d max=%v full=%v min=%v compact=%v drawer=%v tab=%d ep=%d/%d title=%q phase=%s quality=%s codec=%s bitrate=%d gridCalls/s=%d",
				b.X, b.Y, b.Width, b.Height, a.win.IsMaximized(), a.win.IsFullScreen(), a.win.IsMinimized(),
				a.compactMode, a.drawerOpen, a.drawerTab, a.current+1, total, title,
				phase, quality, codec, bitrate, panel-lastPanel)
			lastPanel = panel
		})
	}
}
