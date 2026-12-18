package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"zeroplayer/internal/hongguo"
)

// The nav bar's account entry sits beside the settings gear; signed
// out it opens the QR sign-in popover, signed in the account with
// sign-out. The settings-page account rows are untouched.
func TestNavAccountEntry(t *testing.T) {
	a := newTestUIApp(t)
	// Pretend a QR fetch is already running so opening the popover
	// does not reach for the network in the test.
	a.qrPolling = true
	a.qrState = "用红果 App 扫码登录"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Box(c).Fill().Children(func() { a.navBar(c, 0) })
	}, 1280, 820)
	tt.Frame()
	gear, ok := tt.Find("设置")
	if !ok {
		t.Fatal("settings gear missing")
	}
	acct, ok := tt.Find("账号")
	if !ok {
		t.Fatal("account entry missing from nav bar")
	}
	if acct.X <= gear.X {
		t.Fatalf("account entry should sit right of the gear: gear=%+v acct=%+v", gear, acct)
	}
	if err := tt.Click("账号"); err != nil {
		t.Fatalf("click account entry: %v", err)
	}
	tt.Frame()
	if !a.accountOpen || !tt.HasText("扫码登录") {
		t.Fatalf("signed-out popover should show QR sign-in, open=%v texts=%v", a.accountOpen, tt.Texts())
	}

	// Signed in: avatar entry, account info and sign-out.
	a.account = &hongguo.Account{Nickname: "小明", UserID: "12345"}
	tt.Frame()
	if !tt.HasText("小明") || !tt.HasText("退出登录") {
		t.Fatalf("signed-in popover should show account and sign-out, texts=%v", tt.Texts())
	}
	if err := tt.Click("退出登录"); err != nil {
		t.Fatalf("click sign out: %v", err)
	}
	tt.Frame()
	if a.account != nil || a.accountOpen {
		t.Fatalf("sign-out should clear the account and close the popover, account=%v open=%v", a.account, a.accountOpen)
	}
}

// Continue watching shares the poster row's arrows: hidden at the
// end the strip has reached, a click slides about a screen.
func TestContinueRowArrows(t *testing.T) {
	a := newTestUIApp(t)
	for i := range 20 {
		a.history = append(a.history, watched{
			Series:  hongguo.Series{ID: fmt.Sprint(i), Title: fmt.Sprintf("剧%d", i)},
			Episode: 2, Total: 80,
		})
	}
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Box(c).Fill().Children(func() { a.continueRow(c) })
	}, 1280, 820)
	tt.Frame()
	st := a.scroll("row-continue")
	if st.MaxX <= 0 {
		t.Fatalf("strip should overflow, MaxX=%v", st.MaxX)
	}
	// Hover the strip so the arrows fade in, then slide right.
	tt.Move(640, 160)
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("向右"); err != nil {
		t.Fatalf("click right arrow: %v", err)
	}
	tt.Advance(time.Second)
	if st.X <= 1 {
		t.Fatalf("right arrow should slide the strip, X=%v", st.X)
	}
	// Back left again.
	tt.Move(640, 160)
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("向左"); err != nil {
		t.Fatalf("click left arrow: %v", err)
	}
	tt.Advance(time.Second)
	if st.X > 1 {
		t.Fatalf("left arrow should slide back to the start, X=%v", st.X)
	}
}

// In full screen (not compact) the drawer chips are hidden and a
// drawer request leaves the drawer's state exactly as it was, so
// leaving full screen finds it unchanged.
func TestOpenDrawerTabFullScreenLeavesDrawer(t *testing.T) {
	a := newTestUIApp(t)
	a.playerFull = true
	a.drawerOpen = true
	a.drawerTab = drawerEpisodes
	a.openDrawerTab("comments")
	a.openDrawerTab("episodes")
	if !a.drawerOpen || a.drawerTab != drawerEpisodes {
		t.Fatalf("full screen must not change the drawer, open=%v tab=%d", a.drawerOpen, a.drawerTab)
	}
}
