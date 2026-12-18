package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"zeroplayer/internal/hongguo"
)

// The player page asks the app to toggle compact mode.
func TestCompactEndpoint(t *testing.T) {
	var got string
	var called bool
	lib := &library{dir: t.TempDir(), jobs: map[string]*job{}, quals: map[string][]hongguo.QualityOption{}}
	srv, err := startMediaServer(lib, playerEvents{compact: func(to string) { called = true; got = to }})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(srv.base+"/compact?to=toggle", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /compact: status %d, want 204", resp.StatusCode)
	}
	// The handler calls the event on the spot; give it a moment.
	deadline := time.Now().Add(2 * time.Second)
	for !called && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !called || got != "toggle" {
		t.Fatalf("compact event: called %v to %q, want true toggle", called, got)
	}
	// A bad value is ignored.
	called = false
	resp, err = http.Post(srv.base+"/compact?to=nope", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /compact bad: status %d, want 204", resp.StatusCode)
	}
	time.Sleep(100 * time.Millisecond)
	if called {
		t.Fatalf("compact event called for a bad value, want ignored")
	}
}

// The player page carries the compact-mode button and toggle, and no
// picture-in-picture window is left. It also carries the prev/next
// episode buttons in the control bar: on Windows the floating side
// buttons are hidden by the custom controls, so without them the bar
// has no way to change episode — the next button used to show only in
// compact mode, and now shows whenever a next episode exists.
func TestPlayerPageHasCompact(t *testing.T) {
	for _, want := range []string{`id="compact"`, `title="精简模式 (P)"`, `/compact?to=toggle`, `compactKey`, `compact: on =>`,
		`id="nextbtn"`, `id="prevbtn"`, `title="下一集 (Shift+→)"`, `title="上一集 (Shift+←)"`, `$('nextbtn').onclick`, `$('prevbtn').onclick`,
		`$('nextbtn').hidden = !hasNext();`, `$('prevbtn').hidden = !hasPrev();`, `/step?v=`,
		// The compact flag starts off, and the compact handler sets it,
		// hides the 清屏 button and the 评论 chip while compact, and
		// re-runs the nav refresh.
		`let isCompact = false;`, `isCompact = !!on;`, `cb.hidden = !!on;`, `mb.hidden = !!on; refreshNav();`,
		// In compact mode the video covers the window so dragging shows no
		// black bars; the handler puts a compact class on the body, and the
		// frozen frame uses the same fit.
		`body.compact video{object-fit:cover}`, `document.body.classList.toggle('compact', !!on)`,
		`(isCompact ? Math.max : Math.min)(W / v.videoWidth, H / v.videoHeight)`,
		// The controls' show/hide goes through setActive, which
		// reports changes to the app so the compact title bar's
		// buttons follow the bottom bar.
		`function setActive(on)`, `post('/chrome?to=' + (on ? 'on' : 'off'));`,
		`wake: () => wake(),`} {
		if !strings.Contains(playerHTML, want) {
			t.Errorf("player page lacks %q", want)
		}
	}
	for _, gone := range []string{`id="pip"`, `id="pipbar"`, `id="pipplay"`, `id="pipclose"`, `body.pip`,
		`setPipMode`, `resumeFromPip`, `/pip?t=`, `/pip-close?t=`, `/pip-size?w=`, `pipMode`, `pipStart`,
		`--app-region:drag`, `--app-region:no-drag`, `sendBeacon`, `qp.get('pip')`} {
		if strings.Contains(playerHTML, gone) {
			t.Errorf("player page still has %q", gone)
		}
	}
}

// The bottom bar is MyDouyin's: prev/next episode icons and the 弹 chip
// on the left; 清屏， quality (the definition that plays), speed, volume,
// compact, full screen, 评论 and 选集 on the right — with items giving
// way in priority order as the stage narrows, while play, time, volume
// and full screen always stay.
func TestPlayerPageBarLayout(t *testing.T) {
	for _, want := range []string{
		`id="prevbtn"`, `id="nextbtn"`, `id="dmb"`, `>弹</button>`,
		`id="clearbtn"`, `>清屏</button>`, `/clear?to=on`, `/clear?to=off`,
		`body.clear #bar,body.clear .side,body.clear #ftitle{display:none}`,
		`id="cmbtn"`, `>评论</button>`, `/drawer?tab=comments`,
		`id="epbtn"`, `>选集</button>`, `/drawer?tab=episodes`,
		// In compact mode the 评论 chip hides (no comments UI there)
		// while the 选集 chip stays and toggles the compact panel.
		`const mb = $('cmbtn'); if (mb) mb.hidden = !!on;`,
		`clear: on => setClearUI(on)`,
		// The quality button and the menu's first entry show the actual
		// tier that plays, with its bitrate — never 智能.
		`qAuto = !info.quality`, `$('q').innerHTML = px ? qlabel(px)`,
		`qlabel(q) + (q >= 1080 ? ' 超清'`, `fmtBr(br)`, `' kbps'`,
		// Choosing the top tier is explicit, never a no-op just because
		// playback is automatic below it.
		`if (!cur || (q === px && (top || !qAuto))) return;`,
		`post('/quality?v=' + cur.vid + '&q=' + q +`,
		// Narrow stage: items drop off in priority order; play, time,
		// volume and full screen are never hidden.
		`@media (max-width:760px){ #prevbtn,#nextbtn{display:none} }`,
		`@media (max-width:680px){ #epbtn{display:none} }`,
		`@media (max-width:400px){ #clearbtn{display:none} }`,
	} {
		if !strings.Contains(playerHTML, want) {
			t.Errorf("player page lacks %q", want)
		}
	}
	for _, gone := range []string{
		`$('nextbtn').hidden = !hasNext() || !isCompact`,  // next no longer compact-only
		`@media (max-width:420px){ .time{display:none} }`, // time always stays now
		`'智能'`, // no generic 智能 label anywhere in the quality UI
	} {
		if strings.Contains(playerHTML, gone) {
			t.Errorf("player page still has %q", gone)
		}
	}
}

// The player page asks the app for 清屏 and for the drawer tab.
func TestClearAndDrawerEndpoints(t *testing.T) {
	var clearGot, drawerGot string
	var clearCalled, drawerCalled bool
	var chromeGot bool
	var chromeCalled bool
	lib := &library{dir: t.TempDir(), jobs: map[string]*job{}, quals: map[string][]hongguo.QualityOption{}}
	srv, err := startMediaServer(lib, playerEvents{
		clear:  func(to string) { clearCalled = true; clearGot = to },
		drawer: func(tab string) { drawerCalled = true; drawerGot = tab },
		chrome: func(on bool) { chromeCalled = true; chromeGot = on },
	})
	if err != nil {
		t.Fatal(err)
	}
	post := func(path string) int {
		resp, err := http.Post(srv.base+path, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	call := func(path string, called *bool, got *string) (bool, string) {
		*called, *got = false, ""
		if st := post(path); st != http.StatusNoContent {
			t.Fatalf("POST %s: status %d, want 204", path, st)
		}
		deadline := time.Now().Add(2 * time.Second)
		for !*called && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		return *called, *got
	}
	if ok, got := call("/clear?to=on", &clearCalled, &clearGot); !ok || got != "on" {
		t.Fatalf("clear event: called %v to %q, want true on", ok, got)
	}
	if ok, got := call("/clear?to=toggle", &clearCalled, &clearGot); !ok || got != "toggle" {
		t.Fatalf("clear event: called %v to %q, want true toggle", ok, got)
	}
	if ok, got := call("/drawer?tab=comments", &drawerCalled, &drawerGot); !ok || got != "comments" {
		t.Fatalf("drawer event: called %v tab %q, want true comments", ok, got)
	}
	if ok, got := call("/drawer?tab=episodes", &drawerCalled, &drawerGot); !ok || got != "episodes" {
		t.Fatalf("drawer event: called %v tab %q, want true episodes", ok, got)
	}
	// Bad values are ignored.
	if ok, _ := call("/clear?to=nope", &clearCalled, &clearGot); ok {
		t.Fatalf("clear event called for a bad value, want ignored")
	}
	if ok, _ := call("/drawer?tab=nope", &drawerCalled, &drawerGot); ok {
		t.Fatalf("drawer event called for a bad value, want ignored")
	}
	// The controls' show/hide is reported for the compact title bar.
	chromeCall := func(path string) (bool, bool) {
		chromeCalled, chromeGot = false, false
		if st := post(path); st != http.StatusNoContent {
			t.Fatalf("POST %s: status %d, want 204", path, st)
		}
		deadline := time.Now().Add(2 * time.Second)
		for !chromeCalled && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		return chromeCalled, chromeGot
	}
	if ok, on := chromeCall("/chrome?to=on"); !ok || !on {
		t.Fatalf("chrome event: called %v on %v, want true true", ok, on)
	}
	if ok, on := chromeCall("/chrome?to=off"); !ok || on {
		t.Fatalf("chrome event: called %v on %v, want true false", ok, on)
	}
	if ok, _ := chromeCall("/chrome?to=nope"); ok {
		t.Fatalf("chrome event called for a bad value, want ignored")
	}
}

// The drawer always sits beside the video when open — never over it,
// at any window width (item 27: the narrow-window overlay is gone).
// The stage shrinks by the drawer width while the drawer is open and
// grows back when it closes; the entry default is unchanged (hidden
// below 1060px, open at or above it).
func TestWatchDrawerBesideVideo(t *testing.T) {
	orig := useCustomWindowControls
	useCustomWindowControls = func() bool { return false }
	t.Cleanup(func() { useCustomWindowControls = orig })

	render := func(w, h int, drawerOpen, drawerInit bool) *ui.Tester {
		a := newTestUIApp(t)
		a.series = &hongguo.Series{ID: "7709153171259542553", Title: "重生高三，请停止你的魅力输出"}
		a.drawerOpen = drawerOpen
		a.drawerInit = drawerInit
		// a.detail stays nil, so the stage shows the centered
		// "正在加载剧集…" text — its center is the stage's center.
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(a.theme)
			ui.Box(c).Fill().Children(func() { a.watchPage(c) })
		}, w, h)
		tt.Frame()
		return tt
	}
	// The loading text is centered in the stage, so its center x is
	// the stage's center x. With the drawer beside the video at
	// w=900 the stage is 900-32-356=512 wide, centred at 16+256=272;
	// as an overlay it would stay 868 wide, centred at 450 — so the
	// center x is the overlay check. The drawer's close button sits
	// at the drawer's right edge (drawer x + 340 - 12 - 28).
	near := func(got, want float32) {
		t.Helper()
		if got < want-2 || got > want+2 {
			t.Fatalf("got %v, want %v (±2)", got, want)
		}
	}

	// Narrow window, drawer open: beside, stage shrunk.
	tt := render(900, 600, true, true)
	loading, ok := tt.Find("正在加载剧集…")
	if !ok {
		t.Fatal("loading text missing")
	}
	near(loading.X+loading.W/2, 272)
	closeBtn, ok := tt.Find("关闭")
	if !ok {
		t.Fatal("drawer close button missing")
	}
	near(closeBtn.X, 900-16-340+300)
	if closeBtn.X < 16+512 {
		t.Fatalf("drawer close button at x=%v overlaps the stage (stage ends at 528)", closeBtn.X)
	}

	// Narrow window, drawer closed: the stage grows back full width.
	tt = render(900, 600, false, true)
	loading, ok = tt.Find("正在加载剧集…")
	if !ok {
		t.Fatal("loading text missing (drawer closed)")
	}
	near(loading.X+loading.W/2, 450)
	if _, ok := tt.Find("关闭"); ok {
		t.Fatal("drawer close button present while the drawer is closed")
	}

	// Wide window, drawer open: beside, as before.
	tt = render(1280, 820, true, true)
	loading, ok = tt.Find("正在加载剧集…")
	if !ok {
		t.Fatal("loading text missing (wide)")
	}
	near(loading.X+loading.W/2, 462)

	// Entry default unchanged: hidden below 1060px, open at or above it.
	tt = render(900, 600, false, false)
	if _, ok := tt.Find("关闭"); ok {
		t.Fatal("drawer opens by default on a narrow window, want hidden")
	}
	tt = render(1280, 820, false, false)
	if _, ok := tt.Find("关闭"); !ok {
		t.Fatal("drawer stays hidden by default on a wide window, want open")
	}
}

// The compact window snaps its content size to the video's aspect
// ratio, so any video fills it exactly with no black bars — a 9:16
// drama and a 16:9 video alike.
// A 1000-episode series in the drawer at the original 1280×820: the
// whole 51-100 block must be reachable by scrolling, and the current
// episode starts in view. The grid used to get a guessed height that
// ignored the six rows of range pills, so it overflowed the drawer
// and its last rows could not be scrolled into view at all.
func TestEpisodeGridScrollsWholeBlock(t *testing.T) {
	orig := useCustomWindowControls
	useCustomWindowControls = func() bool { return false }
	t.Cleanup(func() { useCustomWindowControls = orig })

	render := func(current int) (*app, *ui.Tester) {
		a := newTestUIApp(t)
		s := hongguo.Series{ID: "1", Title: "和离后我带女儿横扫魔域"}
		a.series = &s
		vids := make([]string, 1000)
		for i := range vids {
			vids[i] = fmt.Sprint(i)
		}
		a.detail = &hongguo.Detail{Series: s, VIDs: vids}
		a.current = current
		a.epRange = current / epBlock
		a.drawerOpen, a.drawerInit = true, true
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(a.theme)
			ui.Box(c).Fill().Children(func() { a.watchPage(c) })
		}, 1280, 820)
		tt.Frame()
		return a, tt
	}
	visible := func(tt *ui.Tester, label string) bool {
		r, ok := tt.Find(label)
		return ok && r.H > 0 && r.Y >= 0 && r.Y+r.H <= 820
	}
	scrollGrid := func(tt *ui.Tester, dy float32) {
		tt.Move(1080, 700)
		for range 10 {
			tt.Scroll(1080, 700, 0, dy)
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
		}
	}

	// Episode 56 playing: it is in view, and scrolling down reaches
	// the block's last episode, 100.
	_, tt := render(55)
	if !visible(tt, "56") {
		t.Fatal("current episode 56 not in view")
	}
	scrollGrid(tt, 120)
	if !visible(tt, "100") {
		r, _ := tt.Find("100")
		t.Fatalf("episode 100 not reachable by scrolling, rect %+v", r)
	}
	// And back up to the block's first episode.
	scrollGrid(tt, -120)
	if !visible(tt, "51") {
		r, _ := tt.Find("51")
		t.Fatalf("episode 51 not reachable scrolling back, rect %+v", r)
	}

	// Episode 100 playing: it starts in view without scrolling.
	_, tt = render(99)
	if !visible(tt, "100") {
		r, _ := tt.Find("100")
		t.Fatalf("current episode 100 not in view on open, rect %+v", r)
	}
}

// Any pointer movement in a native wake strip wakes the chrome,
// however small; a pointer parked there when it hid does not, and
// sliding in after it has been hidden a while wakes at once.
func TestPointerWakeAnyMovement(t *testing.T) {
	now := time.Now()
	var w pointerWake
	if w.moved(100, 10, true, now) {
		t.Fatal("parked pointer woke the chrome as it hid")
	}
	if w.moved(100, 10, true, now) {
		t.Fatal("still pointer woke the chrome")
	}
	if !w.moved(101, 10, true, now) {
		t.Fatal("1px movement did not wake the chrome")
	}
	if w.moved(101, 10, false, now) {
		t.Fatal("leaving woke the chrome")
	}
	if !w.moved(50, 10, true, now.Add(-time.Second)) {
		t.Fatal("sliding in did not wake the chrome")
	}
}

// The player page keeps its frosted glass. The invisible-overlay
// fault was the hardware-decoded video's DirectComposition overlay
// plane presenting above the whole page (bar, danmaku and HUD
// hit-testable and computed visible, fps 75, yet never drawn), so
// on Windows the video carries a hair of filter and opacity to
// stay in the page's own compositing. Showing sets opacity
// outright, state is re-asserted on every setActive, and leaving
// the page hides after a short grace, not on the spot and not
// after a long lag.
func TestPlayerPageBottomWake(t *testing.T) {
	for _, want := range []string{
		`document.addEventListener('mouseenter'`,
		`if (!pointerIn && !v.paused && !busy()) setActive(false); }, 250);`,
		`bar.style.opacity = on ? '1' : '';`,
		`document.body.classList.toggle('active', on);`,
		`}, 2500);`,
		`if (shot >= cap) break;`,
		`setInterval(dmTick, 120);`,
		`onV('timeupdate', dmTick);`,
		`const late = Math.min(4, Math.max(1.2, gap * 1.5));`,
		`document.addEventListener('visibilitychange'`,
		`backdrop-filter:blur(24px) saturate(1.8)`,
		`body.win video.nooverlay{filter:brightness(1.001);opacity:.999}`,
		`body.win #v2.shown.nooverlay{opacity:.999}`,
		`document.body.classList.add('win')`,
	} {
		if !strings.Contains(playerHTML, want) {
			t.Errorf("player page lacks %q", want)
		}
	}
	for _, bad := range []string{
		`glass-kick`,
		`repaintGlass`,
		`pointerY > innerHeight - 96`,
		`document.addEventListener('mouseleave', () => { if (!v.paused && !busy()) setActive(false); });`,
		`if (on === chromeOn) return;`,
	} {
		if strings.Contains(playerHTML, bad) {
			t.Errorf("player page still has %q", bad)
		}
	}
}

// The 弹 button opens the danmaku menu: on/off, size, colour and
// opacity, persisted natively with the other player preferences
// and applied to the danmaku
// already on screen. Defaults are the look danmaku always had.
func TestPlayerPageDanmakuSettings(t *testing.T) {
	for _, want := range []string{
		`id="dmwrap"`, `id="dmmenu"`, `title="弹幕设置 (D 开关)"`,
		`const DM_SIZES = [['小', 0.8], ['中', 1], ['大', 1.25], ['特大', 1.5]];`,
		`['原色', '']`, `['黄', '#ffe14d']`, `['粉', '#ffb3d9']`, `['青', '#7fe7dc']`, `['绿', '#9fe870']`,
		`const DM_OPS = [0.5, 0.7, 0.85, 1];`,
		`dmPick(DM_SIZES, PREFS.danmakuSize, 1)`, `dmPick(DM_COLORS, PREFS.danmakuColor, '')`, `dmPick(DM_OPS, PREFS.danmakuOpacity, 1)`,
		`dmStyle.size = val; savePrefs();`, `dmStyle.color = val; savePrefs();`, `dmStyle.op = val; savePrefs();`,
		`opacity:var(--dm-op,.92)`, `0.92 * dmStyle.op`,
		`Math.min(26, h / 26)) * dmStyle.size`,
		`el.dataset.c = item.color || ''; el.style.color = dmColor(item.color);`,
		`for (const el of dmLayer.children)`,
		`section('字号'`, `section('颜色'`, `section('不透明度'`,
		`else if (k === 'd' || k === 'D') dmToggle();`,
		`@media (max-width:560px){ #dmwrap{display:none} }`,
	} {
		if !strings.Contains(playerHTML, want) {
			t.Errorf("player page lacks %q", want)
		}
	}
	if strings.Contains(playerHTML, `$('dmb').onclick = dmToggle;`) {
		t.Error("弹 button still toggles directly instead of opening the menu")
	}
}

func TestCompactSnapSize(t *testing.T) {
	cases := []struct {
		width, height int
		aspect        float64
		wantW, wantH  int
	}{
		{360, 640, 9.0 / 16.0, 360, 640},   // vertical drama at the default width
		{240, 427, 9.0 / 16.0, 240, 427},   // minimum width, still portrait
		{720, 1280, 9.0 / 16.0, 720, 1280}, // a wider drag keeps 9:16
		{360, 640, 16.0 / 9.0, 569, 320},   // a wide video grows the width instead of letterboxing
		{640, 360, 16.0 / 9.0, 640, 360},   // a wide video with room already fits
		{200, 400, 9.0 / 16.0, 240, 427},   // below the minimum width, clamped to it
		{360, 360, 1.0, 360, 360},          // square video
		{240, 240, 1.0, 320, 320},          // square at the minimum width grows to the minimum height
		{0, 640, 9.0 / 16.0, 0, 0},
		{360, 0, 9.0 / 16.0, 0, 0},
		{360, 640, 0, 0, 0},
		{360, 640, -1, 0, 0},
	}
	for _, c := range cases {
		if gotW, gotH := compactSnapSize(c.width, c.height, c.aspect); gotW != c.wantW || gotH != c.wantH {
			t.Errorf("compactSnapSize(%d, %d, %v) = %dx%d, want %dx%d", c.width, c.height, c.aspect, gotW, gotH, c.wantW, c.wantH)
		}
	}
}

// The snap only fires when the size is visibly off, so it never
// fights the user's drag over a few pixels of rounding.
func TestCompactSnapNeeded(t *testing.T) {
	cases := []struct {
		curW, curH, targetW, targetH int
		want                         bool
	}{
		{640, 640, 640, 640, false}, // exact
		{636, 640, 640, 640, false}, // width 4px off: invisible, leave it
		{635, 640, 640, 640, true},  // width 5px off: snap
		{640, 636, 640, 640, false}, // height 4px off: invisible, leave it
		{640, 635, 640, 640, true},  // height 5px off: snap
		{0, 0, 640, 640, true},
		{640, 640, 0, 0, false}, // no target, no snap
	}
	for _, c := range cases {
		if got := compactSnapNeeded(c.curW, c.curH, c.targetW, c.targetH); got != c.want {
			t.Errorf("compactSnapNeeded(%d, %d, %d, %d) = %v, want %v", c.curW, c.curH, c.targetW, c.targetH, got, c.want)
		}
	}
}

// The player page's next-episode button posts to /step, which steps
// the app to the next episode — the same path the episode list and
// the end-of-episode auto-play use, cross-season included.
func TestStepEndpoint(t *testing.T) {
	var gotVid string
	var gotDelta int
	var gotEnded bool
	var called bool
	lib := &library{dir: t.TempDir(), jobs: map[string]*job{}, quals: map[string][]hongguo.QualityOption{}}
	srv, err := startMediaServer(lib, playerEvents{step: func(vid string, delta int, ended bool) { called = true; gotVid, gotDelta, gotEnded = vid, delta, ended }})
	if err != nil {
		t.Fatal(err)
	}
	waitStep := func() bool {
		deadline := time.Now().Add(2 * time.Second)
		for !called && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		return called
	}
	resp, err := http.Post(srv.base+"/step?v=123456789&to=next", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /step next: status %d, want 204", resp.StatusCode)
	}
	if !waitStep() || gotVid != "123456789" || gotDelta != 1 || gotEnded {
		t.Fatalf("step next: called %v vid %q delta %d ended %v, want true 123456789 1 false", called, gotVid, gotDelta, gotEnded)
	}
	// Previous episode: same endpoint, delta -1.
	called = false
	resp, err = http.Post(srv.base+"/step?v=123456789&to=prev", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !waitStep() || gotDelta != -1 {
		t.Fatalf("step prev: called %v delta %d, want true -1", called, gotDelta)
	}
	// A bad video id or direction is ignored.
	called = false
	resp, err = http.Post(srv.base+"/step?v=abc&to=next", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /step bad vid: status %d, want 204", resp.StatusCode)
	}
	time.Sleep(100 * time.Millisecond)
	if called {
		t.Fatalf("step called for a bad video id, want ignored")
	}
}

// The debounced snap only runs for the generation it was armed for:
// a newer resize supersedes it, so a stale timer never snaps over a
// newer drag. It is a no-op without a window.
func TestCompactSnapNow(t *testing.T) {
	a := &app{}
	a.compactSnapGen = 3
	a.compactSnapNow(2) // stale generation: ignored
	a.compactSnapNow(3) // current: fit is a no-op without a window
}

// Arming the snap bumps the generation and arms a timer; re-arming
// supersedes the old timer.
func TestCompactSnapArm(t *testing.T) {
	a := &app{}
	a.armCompactSnap()
	if a.compactSnapGen != 1 {
		t.Fatalf("arm: gen %d, want 1", a.compactSnapGen)
	}
	if a.compactSnapTimer == nil {
		t.Fatal("arm: no timer")
	}
	a.armCompactSnap()
	if a.compactSnapGen != 2 {
		t.Fatalf("re-arm: gen %d, want 2", a.compactSnapGen)
	}
	a.compactSnapTimer.Stop()
}

// The episode panel inside compact mode stays in compact mode: it
// covers most of a portrait window and caps at 360 on a wide one,
// always leaving a sliver of the video showing.
func TestCompactEpisodePanelWidth(t *testing.T) {
	cases := []struct {
		windowW float32
		want    float32
	}{
		{420, 360}, // portrait compact window: capped
		{747, 360}, // landscape compact window: capped
		{300, 252}, // narrower window: window minus 48
		{240, 224}, // minimum-ish window: still leaves video showing
		{0, 360},   // unknown width: the cap
	}
	for _, c := range cases {
		if got := compactEpisodePanelWidth(c.windowW); got != c.want {
			t.Errorf("compactEpisodePanelWidth(%v) = %v, want %v", c.windowW, got, c.want)
		}
	}
}

// With the episode panel open, the compact window's target size is
// the video snapped to its aspect ratio plus the panel's width: the
// panel never squeezes the video.
func TestCompactTargetContentSize(t *testing.T) {
	cases := []struct {
		videoW, videoH int
		aspect         float64
		panelW         int
		wantW, wantH   int
	}{
		{420, 747, 9.0 / 16.0, 360, 780, 747},  // portrait video plus panel
		{747, 420, 16.0 / 9.0, 360, 1107, 420}, // landscape video plus panel
		{420, 747, 9.0 / 16.0, 0, 420, 747},    // panel closed: unchanged
		{360, 640, 9.0 / 16.0, 360, 720, 640},  // narrower video plus panel
		{0, 640, 9.0 / 16.0, 360, 0, 0},
		{420, 747, 0, 360, 0, 0},
	}
	for _, c := range cases {
		if gotW, gotH := compactTargetContentSize(c.videoW, c.videoH, c.aspect, c.panelW); gotW != c.wantW || gotH != c.wantH {
			t.Errorf("compactTargetContentSize(%d, %d, %v, %d) = %dx%d, want %dx%d", c.videoW, c.videoH, c.aspect, c.panelW, gotW, gotH, c.wantW, c.wantH)
		}
	}
}

// The compact window opens at a sensible size for the video's shape:
// the short side is compactShortSide, portrait or landscape alike.
func TestCompactEntrySize(t *testing.T) {
	cases := []struct {
		aspect       float64
		wantW, wantH int
	}{
		{9.0 / 16.0, 420, 747}, // vertical drama opens portrait
		{16.0 / 9.0, 747, 420}, // a wide video opens landscape
		{1.0, 420, 420},        // square video
		{0, 0, 0},
		{-1, 0, 0},
	}
	for _, c := range cases {
		if gotW, gotH := compactEntrySize(c.aspect); gotW != c.wantW || gotH != c.wantH {
			t.Errorf("compactEntrySize(%v) = %dx%d, want %dx%d", c.aspect, gotW, gotH, c.wantW, c.wantH)
		}
	}
}

// Per-page window rules: the library page is fixed at 1280×820 and
// non-resizable; the watch page is resizable and remembers no size —
// every entry is the original size (1280×820 from the library page),
// however big the user dragged it last time; switching episodes on
// the watch page changes nothing.
func TestPageWindowRules(t *testing.T) {
	cases := []struct {
		name string
		cur  string
		want pageWindowAction
	}{
		{"library page", "home", pageWindowAction{enforceLibrary: true}},
		{"search page", "search", pageWindowAction{enforceLibrary: true}},
		{"settings page", "settings", pageWindowAction{enforceLibrary: true}},
		{"watch page", "watch", pageWindowAction{resizable: true}},
	}
	for _, c := range cases {
		if got := pageWindowRules(c.cur); got != c.want {
			t.Errorf("pageWindowRules(%q) = %+v, want %+v", c.cur, got, c.want)
		}
	}
}

// The library window is 1280×820, centred on the window's current
// position: the centre stays where it was, only the size is forced.
func TestLibraryBounds(t *testing.T) {
	cases := []struct {
		in   mygo.Rectangle
		want mygo.Rectangle
	}{
		{mygo.Rectangle{X: 100, Y: 100, Width: 1920, Height: 1080}, mygo.Rectangle{X: 420, Y: 230, Width: 1280, Height: 820}},
		{mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 820}, mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 820}},
		{mygo.Rectangle{X: 500, Y: 300, Width: 1024, Height: 768}, mygo.Rectangle{X: 372, Y: 274, Width: 1280, Height: 820}},
	}
	for _, c := range cases {
		if got := libraryBounds(c.in); got != c.want {
			t.Errorf("libraryBounds(%+v) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

// Without a window (tests), applying the page rules is a no-op.
func TestApplyPageWindowNoWindow(t *testing.T) {
	a := &app{page: "watch"}
	a.applyPageWindow()
	a.page = "home"
	a.applyPageWindow()
}
