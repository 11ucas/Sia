//go:build darwin

package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"siamac/adb"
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
		ctl:       ctl,
		phase:     ui.NewSignal("等待扫码"),
		detail:    ui.NewSignal(""),
		macName:   ui.NewSignal(""),
		sessionID: ui.NewSignal(""),
		payload:   ui.NewSignal(""),
		qr:        ui.NewSignal[ui.ImageSource](nil),
		adbMiss:   ui.NewSignal(false),
		adbPath:   ui.NewSignal(""),
		denied:    ui.NewSignal(false),
		pairCode:  ui.NewSignal(""),
		manual:    ui.NewSignal(""),
		selected:  ui.NewSignal(""),
		pairing:   ui.NewSignalFunc([]discover.Service{}, servicesEqual),
		apps:      ui.NewSignalFunc([]protocol.App{}, appsEqual),
		chosen:    ui.NewSignal(""),
		openNote:  ui.NewSignal(""),
		helper:    ui.NewSignal(""),
		hasStream: ui.NewSignal(false),
		paired:    ui.NewSignal(false),
		videoNote: ui.NewSignal(""),
		engine:    eng,
		player:    player,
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
	page  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Gap(10), s.Padding(16))
	title = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	muted = s.TextColor(s.Palette.TextMuted)
	warn  = s.TextColor(s.Palette.Danger)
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

func (a *app) view() {
	c := ui.Current()
	a.ctl.onChange = func(snap Snapshot) {
		c.Post(func() { a.apply(snap) })
	}
	a.ctl.Start()
	ui.OnCleanup(func() { a.ctl.Stop() })

	ui.ScrollView().Style(page).Children(func() {
		ui.Text("Sia").Style(title)
		ui.Text(a.phase).Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text(a.detail).Style(muted)

		ui.Show(func() bool { return a.adbMiss.Get() }, func() {
			ui.Text(adb.MissingError{}.Error()).Style(warn)
		}, func() {
			ui.Textf("adb：%s", a.adbPath).Style(muted)
		})

		ui.Show(func() bool { return a.denied.Get() }, func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("本地网络被拒绝。请打开 系统设置 → 隐私与安全性 → 本地网络，允许 Sia。").Style(warn)
				ui.Button("打开本地网络设置").OnClick(func() {
					c.OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_LocalNetwork")
				})
			})
		})

		ui.Show(func() bool {
			p := a.phase.Get()
			return p != phaseConnected
		}, func() {
			a.pairPane(c)
		}, func() {
			a.appsPane()
		})
	})
}

func (a *app) pairPane(c *ui.Context) {
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text("用 Sia Android 应用扫描此引导码。这不是系统无线调试码。").Style(muted)
		ui.Show(func() bool { return a.qr.Get() != nil }, func() {
			ui.Image(a.qr).Fit(ui.Contain).Style(s.Width(280), s.Height(280))
		})
		ui.Textf("Mac：%s", a.macName)
		ui.Textf("会话号：%s", a.sessionID).Style(s.FontWeight(s.Bold))
		ui.Text(a.payload).Style(s.FontSize(11), muted)

		ui.Text("扫码后，在手机上打开「使用配对码配对设备」，把 6 位码输入这里。")
		ui.OneTimeCodeInput(a.pairCode).
			OnComplete(func(code string) { a.ctl.PairWithCode(code) })
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("配对").OnClick(func() { a.ctl.PairWithCode(a.pairCode.Peek()) })
			ui.Button("跳过扫码，改用配对码").OnClick(func() { a.ctl.SkipScan() })
			ui.Button("重新生成引导码").OnClick(func() { a.ctl.refreshGuide() })
		})

		ui.Text("当前配对服务").Style(s.FontWeight(s.Bold))
		ui.Show(func() bool { return len(a.pairing.Get()) == 0 }, func() {
			ui.Text("尚未看到 _adb-tls-pairing._tcp。请确认同一 Wi-Fi、无线调试已开、已允许当前网络。").Style(muted)
		}, func() {
			ui.For(a.pairing, func(svc discover.Service) string { return svc.Name }, func(svc discover.Service) {
				ui.Button(svc.Name + "  " + svc.Addr()).OnClick(func() {
					a.selected.Set(svc.Name)
					a.ctl.SelectPair(svc.Name)
				})
			})
		})
		ui.Text("mDNS 失败时可手动填写配对地址（最后手段）").Style(muted)
		ui.TextInput(a.manual).Placeholder("IP:端口").OnSubmit(func() {
			a.ctl.SetManual(a.manual.Peek())
		})
		ui.Button("使用手动地址").OnClick(func() { a.ctl.SetManual(a.manual.Peek()) })
		ui.Show(func() bool { return a.helper.Get() != "" }, func() {
			ui.Text(a.helper).Style(warn)
		})
		ui.Show(func() bool { return a.openNote.Get() != "" }, func() {
			ui.Text(a.openNote).Style(muted)
		})
	})
}

func (a *app) appsPane() {
	ui.Column().Style(s.Gap(8), s.Grow(1)).Children(func() {
		ui.Text("应用列表").Style(s.FontWeight(s.Bold))
		ui.Show(func() bool { return a.helper.Get() != "" }, func() {
			ui.Text(a.helper).Style(warn)
		}, nil)
		ui.Show(func() bool { return len(a.apps.Get()) == 0 }, func() {
			ui.Text("会话建立后会请求 LIST_APPS。helper 尚未就绪时列表为空。").Style(muted)
		}, func() {
			ui.List(a.apps, func(app protocol.App) string { return app.Package }, func(app protocol.App, r ui.ListRow) {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 8)).Children(func() {
					ui.Text(app.Label).Style(s.Grow(1))
					ui.Text(app.Package).Style(muted)
					ui.Show(func() bool { return app.System }, func() {
						ui.Text("系统").Style(muted)
					})
				})
			}).Select(a.chosen).RowLabel(func(app protocol.App) string { return app.Label }).
				OnActivate(func(app protocol.App) { a.ctl.OpenApp(app.Package) }).
				Label("应用").Style(s.Grow(1), s.MinHeight(240))
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button("打开所选应用").OnClick(func() {
				pkg := a.chosen.Peek()
				if pkg != "" {
					a.ctl.OpenApp(pkg)
				}
			})
			ui.Button("刷新列表").OnClick(func() { a.ctl.RefreshApps() })
		})
		ui.Text(a.openNote).Style(muted)
		ui.Show(func() bool { return a.hasStream.Get() }, func() {
			ui.Text("已收到视频流，画面在独立窗口中硬解显示。")
			ui.Video(a.player).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(240))
		})
	})
}

func (a *app) videoView() {
	ui.Column().Style(page).Children(func() {
		ui.Text("Sia 画面").Style(title)
		ui.Text(a.videoNote).Style(muted)
		ui.Video(a.player).Fit(ui.Contain).Style(s.Width(s.Fill), s.Grow(1))
	})
}

func mygoNewVideoWindow(a *app) {
	openVideoWindow(a)
}
