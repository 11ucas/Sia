//go:build darwin

package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"siamac/discover"
	"siamac/protocol"
	"siamac/vt"
)

type app struct {
	ctl *controller

	phase     *ui.Signal[string]
	detail    *ui.Signal[string]
	macName   *ui.Signal[string]
	sessionID *ui.Signal[string]
	payload   *ui.Signal[string]
	qr        *ui.Signal[ui.ImageSource]
	adbMiss   *ui.Signal[bool]
	adbPath   *ui.Signal[string]
	denied    *ui.Signal[bool]
	pairCode  *ui.Signal[string]
	manual    *ui.Signal[string]
	selected  *ui.Signal[string]
	pairing   *ui.Signal[[]discover.Service]
	apps      *ui.Signal[[]protocol.App]
	chosen    *ui.Signal[string]
	openNote  *ui.Signal[string]
	helper    *ui.Signal[string]
	hasStream *ui.Signal[bool]
	paired    *ui.Signal[bool]
	videoNote *ui.Signal[string]
	showManual *ui.Signal[bool]

	engine *liveEngine
	player *ui.VideoPlayer
	opened bool
}

func newApp() (*app, error) {
	ctl := newController()
	eng := newLiveEngine()
	player := ui.NewEngineVideoPlayer(eng)
	player.SetMuted(true)
	a := &app{
		ctl:        ctl,
		phase:      ui.NewSignal("等待扫码"),
		detail:     ui.NewSignal(""),
		macName:    ui.NewSignal(""),
		sessionID:  ui.NewSignal(""),
		payload:    ui.NewSignal(""),
		qr:         ui.NewSignal[ui.ImageSource](nil),
		adbMiss:    ui.NewSignal(false),
		adbPath:    ui.NewSignal(""),
		denied:     ui.NewSignal(false),
		pairCode:   ui.NewSignal(""),
		manual:     ui.NewSignal(""),
		selected:   ui.NewSignal(""),
		pairing:    ui.NewSignalFunc([]discover.Service{}, servicesEqual),
		apps:       ui.NewSignalFunc([]protocol.App{}, appsEqual),
		chosen:     ui.NewSignal(""),
		openNote:   ui.NewSignal(""),
		helper:     ui.NewSignal(""),
		hasStream:  ui.NewSignal(false),
		paired:     ui.NewSignal(false),
		videoNote:  ui.NewSignal(""),
		showManual: ui.NewSignal(false),
		engine:     eng,
		player:     player,
	}
	ctl.refreshGuide()
	a.apply(ctl.Snapshot())
	return a, nil
}

func servicesEqual(a, b []discover.Service) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func appsEqual(a, b []protocol.App) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var (
	page = s.Of(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(48, 40),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
	)
	column = s.Of(
		s.Width(420),
		s.Gap(20),
		s.Align(s.Center),
	)
	title = s.Of(s.FontSize(28), s.FontWeight(s.Semibold), s.TextAlign(s.Center))
	muted = s.Of(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.FontSize(14))
	note  = s.Of(s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.FontSize(13))
	flat  = s.Of(
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.Padding(4, 8),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Transparent), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Transparent)),
	)
	quietField = s.Of(s.Width(280), s.Background(s.Transparent), s.BorderWidth(0))
)

func (a *app) apply(snap Snapshot) {
	a.phase.Set(snap.Phase)
	a.detail.Set(snap.Detail)
	a.macName.Set(snap.MacName)
	a.sessionID.Set(snap.SessionID)
	a.payload.Set(snap.Payload)
	a.adbMiss.Set(snap.ADBMissing)
	a.adbPath.Set(snap.ADBPath)
	a.denied.Set(snap.LocalNetDenied)
	a.pairing.Set(append([]discover.Service(nil), snap.Pairing...))
	a.apps.Set(append([]protocol.App(nil), snap.Apps...))
	a.openNote.Set(snap.OpenNote)
	a.helper.Set(snap.HelperNote)
	a.hasStream.Set(snap.HasStream)
	a.paired.Set(snap.Phase == phaseConnected || snap.Phase == phaseStarting || snap.Phase == phaseWaitWireless)
	if len(snap.QRPNG) > 0 {
		if bmp, err := ui.DecodeBitmap(snap.QRPNG); err == nil {
			bmp.Pixelated()
			a.qr.Set(bmp)
		}
	}
	if snap.HasStream {
		a.pumpVideo()
		a.openVideoWindow()
	}
}

func (a *app) pumpVideo() {
	cfg, codec, frames := a.ctl.TakeVideo()
	if len(cfg) > 0 {
		c := vt.H264
		if codec == 2 {
			c = vt.HEVC
		}
		if err := a.engine.SetConfig(c, cfg); err != nil {
			a.videoNote.Set(err.Error())
		}
	}
	for _, au := range frames {
		a.engine.PushAnnexB(au)
	}
	a.videoNote.Set(a.engine.stats())
}

func (a *app) openVideoWindow() {
	if a.opened {
		return
	}
	a.opened = true
	mygoNewVideoWindow(a)
}

func (a *app) heading() string {
	switch a.phase.Get() {
	case phaseNeedLocalNet:
		return "允许本地网络"
	case phaseWaitCode:
		return "输入配对码"
	case phasePairing:
		return "正在配对"
	case phaseConnecting, phaseStarting:
		return "正在连接"
	case phaseConnected:
		return "应用"
	case phaseWaitWireless:
		return "等待手机"
	case phaseRepair:
		return "重新配对"
	default:
		return "配对"
	}
}

func (a *app) guidance() string {
	switch a.phase.Get() {
	case phaseNeedLocalNet:
		return "Sia 需要本地网络，才能发现同一 Wi-Fi 下的手机。"
	case phaseWaitCode:
		return "把手机上显示的 6 位码填在下面。"
	case phasePairing:
		return "请保持手机上的配对页开着。"
	case phaseConnecting, phaseStarting:
		return "配对完成，正在连接这部手机。"
	case phaseWaitWireless:
		return "打开手机上的无线调试后，会自动重连。"
	case phaseRepair:
		return "这台 Mac 的配对已失效，请重新扫描。"
	default:
		return "用手机上的 Sia 扫描这个码。"
	}
}

func (a *app) needsCode() bool {
	switch a.phase.Get() {
	case phaseWaitCode, phasePairing, phaseConnecting, phaseStarting, phaseRepair:
		return true
	default:
		return false
	}
}

func (a *app) view() {
	c := ui.Current()
	a.ctl.onChange = func(snap Snapshot) {
		c.Post(func() { a.apply(snap) })
	}
	a.ctl.Start()
	ui.OnCleanup(func() { a.ctl.Stop() })

	ui.ScrollView().Style(page).Children(func() {
		ui.Column().Style(column).Children(func() {
			ui.Text(func() string { return a.heading() }).Style(title)
			ui.Text(func() string { return a.guidance() }).Style(muted)

			ui.Show(func() bool { return a.denied.Get() }, func() {
				ui.Column().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Text("到 系统设置 → 隐私与安全性 → 本地网络，打开 Sia。").Style(note)
					ui.Button("打开设置").Style(flat).OnClick(func() {
						c.OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork")
					})
				})
			})

			ui.Show(func() bool { return a.phase.Get() != phaseConnected }, func() {
				a.pairPane()
			}, func() {
				a.appsPane()
			})
		})
	})
}

func (a *app) pairPane() {
	ui.Column().Style(s.Gap(20), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
		ui.Show(func() bool { return a.qr.Get() != nil && !a.needsCode() }, func() {
			ui.Image(a.qr).Fit(ui.Contain).Style(s.Width(280), s.Height(280))
		})
		ui.Show(func() bool { return a.sessionID.Get() != "" && !a.needsCode() }, func() {
			ui.Textf("会话号  %s", a.sessionID).Style(note)
		})

		ui.Show(func() bool { return a.adbMiss.Get() }, func() {
			ui.Text("这台 Mac 还没有 adb。安装 Android platform-tools 后即可配对。").Style(note)
		})

		ui.Show(func() bool { return a.needsCode() }, func() {
			ui.Column().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
				ui.OneTimeCodeInput(a.pairCode).
					OnComplete(func(code string) { a.ctl.PairWithCode(code) })
				ui.Button("配对").Style(flat).OnClick(func() { a.ctl.PairWithCode(a.pairCode.Peek()) })
				ui.Show(func() bool { return len(a.pairing.Get()) > 1 }, func() {
					ui.Column().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
						ui.For(a.pairing, func(svc discover.Service) string { return svc.Name }, func(svc discover.Service) {
							ui.Button(svc.Name).Style(flat).OnClick(func() {
								a.selected.Set(svc.Name)
								a.ctl.SelectPair(svc.Name)
							})
						})
					})
				})
				ui.Show(func() bool { return a.showManual.Get() }, func() {
					ui.TextInput(a.manual).Placeholder("IP:端口").OnSubmit(func() {
						a.ctl.SetManual(a.manual.Peek())
					}).Style(quietField)
				})
				ui.Button("手动填写地址").Style(flat).OnClick(func() {
					a.showManual.Set(true)
					a.ctl.SetManual(a.manual.Peek())
				})
			})
		})

		ui.Show(func() bool { return !a.needsCode() && a.phase.Get() != phaseNeedLocalNet }, func() {
			ui.Row().Style(s.Gap(16), s.Justify(s.Center)).Children(func() {
				ui.Button("已有配对码").Style(flat).OnClick(func() { a.ctl.SkipScan() })
				ui.Button("重新生成").Style(flat).OnClick(func() { a.ctl.refreshGuide() })
			})
		})

		ui.Show(func() bool { return a.helper.Get() != "" }, func() {
			ui.Text(a.helper).Style(note)
		})
		ui.Show(func() bool { return a.openNote.Get() != "" }, func() {
			ui.Text(a.openNote).Style(note)
		})
	})
}

func (a *app) appsPane() {
	ui.Column().Style(s.Gap(16), s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Show(func() bool { return a.helper.Get() != "" }, func() {
			ui.Text(a.helper).Style(note)
		})
		ui.Show(func() bool { return len(a.apps.Get()) == 0 }, func() {
			ui.Text("连上手机后，这里会列出可以打开的应用。").Style(note)
		}, func() {
			ui.List(a.apps, func(app protocol.App) string { return app.Package }, func(app protocol.App, r ui.ListRow) {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(8, 4)).Children(func() {
					ui.Text(app.Label).Style(s.Grow(1))
					ui.Text(app.Package).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
				})
			}).Select(a.chosen).RowLabel(func(app protocol.App) string { return app.Label }).
				OnActivate(func(app protocol.App) { a.ctl.OpenApp(app.Package) }).
				Label("应用").Style(s.Grow(1), s.MinHeight(240))
		})
		ui.Row().Style(s.Gap(16), s.Justify(s.Center)).Children(func() {
			ui.Button("打开").Style(flat).OnClick(func() {
				pkg := a.chosen.Peek()
				if pkg != "" {
					a.ctl.OpenApp(pkg)
				}
			})
			ui.Button("刷新").Style(flat).OnClick(func() { a.ctl.RefreshApps() })
		})
		ui.Text(a.openNote).Style(note)
		ui.Show(func() bool { return a.hasStream.Get() }, func() {
			ui.Video(a.player).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(240))
		})
	})
}

func (a *app) videoView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Text("画面").Style(title)
		ui.Video(a.player).Fit(ui.Contain).Style(s.Width(s.Fill), s.Grow(1))
	})
}

func mygoNewVideoWindow(a *app) {
	openVideoWindow(a)
}
