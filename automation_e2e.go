//go:build e2e

package main

// Built with -tags e2e, the app can be driven from outside through
// MYGO_AUTOMATION=<socket> (see mygo's automation plugin), and SIGUSR1
// saves the player page's screenshot to $ZEROPLAYER_PAGE_SHOT, which the
// window's own capture leaves blank where the web view shows; SIGUSR2
// runs $ZEROPLAYER_EVAL, or the script in $ZEROPLAYER_EVAL_FILE, in the player page, or pauses it, which then shows its
// controls. ZEROPLAYER_CONFIG names the directory of the history and settings.
// ZEROPLAYER_OPEN=<i>:<ep> opens the series at index i of the history, at
// episode index ep.
import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	_ "github.com/egoist/mygo/plugins/automation"
)

func init() {
	// ZEROPLAYER_CONFIG keeps a test's history and settings apart from the
	// user's.
	if dir := os.Getenv("ZEROPLAYER_CONFIG"); dir != "" {
		configOverride = dir
	}
	onReady = func(a *app) {
		var i, ep int
		if _, err := fmt.Sscanf(os.Getenv("ZEROPLAYER_OPEN"), "%d:%d", &i, &ep); err == nil && i < len(a.history) {
			a.openAt(a.history[i].Series, ep)
		}
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGUSR1, syscall.SIGUSR2)
		go func() {
			for sig := range ch {
				if sig == syscall.SIGUSR2 {
					script := os.Getenv("ZEROPLAYER_EVAL")
					if f := os.Getenv("ZEROPLAYER_EVAL_FILE"); f != "" {
						if b, err := os.ReadFile(f); err == nil {
							script = string(b)
						}
					}
					if script == "" {
						script = "zeroplayer.pause()"
					}
					out, err := a.player.Page().Eval(script)
					_ = os.WriteFile(os.Getenv("ZEROPLAYER_PAGE_SHOT")+".txt", []byte(fmt.Sprintf("%v %v", out, err)), 0o644)
					continue
				}
				if png, err := a.player.CapturePage(); err == nil {
					_ = os.WriteFile(os.Getenv("ZEROPLAYER_PAGE_SHOT"), png, 0o644)
				}
			}
		}()
	}
}
