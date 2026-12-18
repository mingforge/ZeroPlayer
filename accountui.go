package main

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"zeroplayer/internal/hongguo"
)

// QR-code sign-in through the official site's web passport. The
// session lives in the config dir (beside the exe when portable);
// see internal/hongguo/account.go for the protocol.

func (a *app) loadAccount() {
	account, err := hongguo.LoadAccount(configDir())
	if err == nil {
		a.account = account
	}
}

func (a *app) startQRLogin() {
	if a.qrPolling || a.win == nil {
		return
	}
	a.qrPolling = true
	a.qrState = "正在获取二维码…"
	a.qrImage = nil
	win := a.win
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		qr, err := hongguo.StartQRLogin(ctx)
		if err != nil {
			win.Update(func() {
				a.qrPolling = false
				a.qrState = err.Error()
			})
			return
		}
		bmp, _ := ui.DecodeBitmap(qr.ImagePNG)
		win.Update(func() {
			a.qrImage = bmp
			a.qrState = "用红果 App 扫码登录"
		})
		for {
			select {
			case <-ctx.Done():
				win.Update(func() {
					a.qrPolling = false
					a.qrState = "二维码已过期，请重新获取"
				})
				return
			case <-time.After(1800 * time.Millisecond):
			}
			state, account, err := qr.Poll(ctx)
			if err != nil {
				continue // transient; keep polling until expiry
			}
			switch state {
			case hongguo.QRWaiting:
			case hongguo.QRScanned:
				win.Update(func() { a.qrState = "已扫码，请在手机上确认" })
			case hongguo.QRConfirmed:
				_ = hongguo.SaveAccount(configDir(), account)
				win.Update(func() {
					a.account = account
					a.qrPolling = false
					a.qrImage = nil
					a.qrState = ""
					a.pendingToast = "登录成功"
				})
				return
			case hongguo.QRCancelled:
				win.Update(func() {
					a.qrPolling = false
					a.qrImage = nil
					a.qrState = "已取消扫码"
				})
				return
			case hongguo.QRExpired:
				win.Update(func() {
					a.qrPolling = false
					a.qrImage = nil
					a.qrState = "二维码已过期，请重新获取"
				})
				return
			}
		}
	}()
}

func (a *app) signOut() {
	_ = hongguo.ClearAccount(configDir())
	a.account = nil
	a.qrState = ""
}

// accountRows is the settings-page account section.
func (a *app) accountRows(c *ui.Context) {
	if a.account != nil {
		name := a.account.Nickname
		if name == "" {
			name = "已登录"
		}
		detail := "红果账号"
		if a.account.UserID != "" {
			detail += " · ID " + a.account.UserID
		}
		settingRow(c, name, detail, func() {
			if ui.Button(c.Key("account-signout"), "退出登录").Clicked() {
				a.signOut()
				c.Toast("已退出登录")
			}
		})
		return
	}
	settingRow(c, "扫码登录", "用红果 App 扫码，登录态保存在本机", func() {
		if ui.Button(c.Key("account-qr"), "扫码登录").Disabled(a.qrPolling).Clicked() {
			a.startQRLogin()
		}
	})
	if a.qrImage != nil || a.qrState != "" {
		ui.Column(c.Key("row-qr-code")).Gap(10).Padding(14, 18).AlignItems(ui.Center).Children(func() {
			if a.qrImage != nil {
				ui.Image(c, a.qrImage).Size(220, 220).Fit(ui.Contain).Radius(softRadiusTile)
			}
			if a.qrState != "" {
				ui.Text(c, a.qrState).FontSize(13).TextColor(colorMuted)
			}
		})
	}
}

// navAccountButton is the account entry in the nav bar, beside the
// settings gear: a person icon while signed out, the account's avatar
// once signed in. Either opens a popover under it — the QR sign-in
// while signed out (the same flow the settings page runs), the
// account and sign-out once in. The settings-page account rows stay.
func (a *app) navAccountButton(c *ui.Context) {
	name := "账号"
	tip := "扫码登录"
	if a.account != nil {
		if a.account.Nickname != "" {
			name = a.account.Nickname
		}
		tip = name
	}
	btn := ui.ButtonBase(c.Key("nav-account")).Size(32, 32).Radius(16).Center().
		Label("账号").Tooltip(tip)
	btn.Background(withAlpha(colorWhite, uint8(30*b2f(btn.Hovered() || a.accountOpen))))
	btn.Children(func() {
		if a.account != nil {
			avatar(c, a, a.account.AvatarURL, name, 26)
		} else {
			ui.Icon(c, iconUser).Size(20, 20).
				TextColor(map[bool]ui.Color{true: colorWhite, false: colorMuted}[btn.Hovered() || a.accountOpen])
		}
	})
	if btn.Clicked() {
		a.accountOpen = !a.accountOpen
		if a.accountOpen && a.account == nil && a.qrImage == nil {
			a.startQRLogin()
		}
	}
	ui.PopoverBase(c.Key("account-pop"), btn, &a.accountOpen, func(panel ui.Element) {
		panel.AttachTo(btn, ui.AnchorBottomRight, ui.AnchorTopRight).Margin(8, 0, 0, 0).
			Column().Width(288).Padding(18).Gap(12).Radius(softRadiusPanel).Clip().
			Background(colorDrawerBG).Border(1, colorSoftBorder).
			Shadow(0, 24, 68, 0, rgba(0, 0, 0, 112))
		panel.Children(func() { a.accountPanel(c) })
	})
}

// accountPanel is the popover's body: the QR code to scan while signed
// out, the account with its settings and sign-out once in.
func (a *app) accountPanel(c *ui.Context) {
	if a.account == nil {
		ui.Text(c, "扫码登录").FontSize(16).FontWeight(700)
		ui.Text(c, "用红果 App 扫码，登录态保存在本机").FontSize(12).TextColor(colorMuted)
		if a.qrImage != nil {
			ui.Column(c).AlignItems(ui.Center).Children(func() {
				ui.Image(c, a.qrImage).Size(200, 200).Fit(ui.Contain).Radius(softRadiusTile)
			})
		}
		if a.qrState != "" {
			ui.Text(c, a.qrState).FontSize(13).TextColor(colorMuted).TextAlign(ui.Center)
		}
		if !a.qrPolling {
			label := "获取二维码"
			if a.qrState != "" {
				label = "重新获取二维码"
			}
			if ui.Button(c.Key("account-pop-qr"), label).Clicked() {
				a.startQRLogin()
			}
		}
		return
	}
	name := a.account.Nickname
	if name == "" {
		name = "已登录"
	}
	detail := "红果账号"
	if a.account.UserID != "" {
		detail += " · ID " + a.account.UserID
	}
	ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
		avatar(c, a, a.account.AvatarURL, name, 48)
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(16).FontWeight(700).SingleLine()
			ui.Text(c, detail).FontSize(12).TextColor(colorMuted).SingleLine()
		})
	})
	ui.Row(c).Gap(8).Children(func() {
		if ui.Button(c.Key("account-pop-settings"), "账号设置").Clicked() {
			a.accountOpen = false
			a.go_("settings")
		}
		if ui.Button(c.Key("account-pop-signout"), "退出登录").Clicked() {
			a.signOut()
			a.accountOpen = false
			c.Toast("已退出登录")
		}
	})
}
