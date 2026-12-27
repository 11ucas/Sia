//go:build darwin

package main

import (
	"bytes"
	_ "embed"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"siamac/discover"
	"siamac/protocol"
	"siamac/vt"
)

//go:embed assets/logo.png
var logoPNG []byte

var logoBmp, _ = ui.DecodeBitmap(logoPNG)

var pinIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"/><path d="M9 10.76V6a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v4.76a2 2 0 0 0 .59 1.42L17 14H7l1.41-1.82A2 2 0 0 0 9 10.76z"/></svg>`))

type app struct {
	ctl     *controller
	mainWin *mygo.Window

	phase      *ui.Signal[string]
	detail     *ui.Signal[string]
	macName    *ui.Signal[string]
	sessionID  *ui.Signal[string]
	payload    *ui.Signal[string]
	qr         *ui.Signal[ui.ImageSource]
	adbMiss    *ui.Signal[bool]
	adbPath    *ui.Signal[string]
	denied     *ui.Signal[bool]
	pairCode   *ui.Signal[string]
	manual     *ui.Signal[string]
	selected   *ui.Signal[string]
	pairing    *ui.Signal[[]discover.Service]
	apps       *ui.Signal[[]protocol.App]
	chosen     *ui.Signal[string]
	openNote   *ui.Signal[string]
	helper     *ui.Signal[string]
	hasStream  *ui.Signal[bool]
	paired     *ui.Signal[bool]
	showManual *ui.Signal[bool]
	tabs       *ui.Signal[[]Tab]
	docked     *ui.Signal[[]Tab]
	tabIndex   *ui.Signal[int]
	focusPkg   *ui.Signal[string]
	matchedWin bool

	players map[uint32]*sessionPlayer
	torn    map[uint32]*tornWindow
}

type sessionPlayer struct {
	engine *liveEngine
	player *ui.VideoPlayer
}

type tornWindow struct {
	win     *mygo.Window
	pinned  *ui.Signal[bool]
	size    [2]int
	closing bool
}

func newApp() (*app, error) {
	ctl := newController()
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
		showManual: ui.NewSignal(false),
		tabs:       ui.NewSignalFunc([]Tab{}, tabsEqual),
		docked:     ui.NewSignalFunc([]Tab{}, tabsEqual),
		tabIndex:   ui.NewSignal(0),
		focusPkg:   ui.NewSignal(""),
		players:    map[uint32]*sessionPlayer{},
		torn:       map[uint32]*tornWindow{},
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
		if a[i].Package != b[i].Package || a[i].Label != b[i].Label || a[i].System != b[i].System || !bytes.Equal(a[i].IconPNG, b[i].IconPNG) {
			return false
		}
	}
	return true
}

func tabsEqual(a, b []Tab) bool {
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
	sidebar    = s.Of(
		s.Width(248),
		s.Height(s.Fill),
		s.Background(s.Palette.Surface),
		s.Padding(12, 10),
		s.Gap(10),
	)
	tabStyle = s.Of(
		s.Padding(6, 10),
		s.Gap(6),
		s.Align(s.Center),
		s.Radius(6),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.Surface)),
		s.Checked(s.Background(s.Palette.Surface), s.TextColor(s.Palette.Text)),
	)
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
	if len(snap.QRPNG) > 0 {
		if bmp, err := ui.DecodeBitmap(snap.QRPNG); err == nil {
			bmp.Pixelated()
			a.qr.Set(bmp)
		}
	}
	connected := snap.Phase == phaseConnected
	a.paired.Set(connected)
	a.focusPkg.Set(snap.FocusPackage)
	tabs := append([]Tab(nil), snap.Tabs...)
	a.tabs.Set(tabs)
	docked := make([]Tab, 0, len(tabs))
	live := map[uint32]bool{}
	for _, tab := range tabs {
		live[tab.SessionID] = true
		a.ensurePlayer(tab.SessionID)
		a.pumpVideo(tab.SessionID)
		if tab.TornOff {
			a.ensureTorn(tab)
		} else {
			docked = append(docked, tab)
		}
	}
	a.docked.Set(docked)
	a.dropClosed(live)
	a.selectFocused(docked, snap.FocusPackage)
	if connected && a.mainWin != nil && !a.matchedWin {
		a.matchedWin = true
		a.mainWin.SetSize(1120, 740)
		a.mainWin.SetMinimumSize(860, 560)
	}
}

func (a *app) ensurePlayer(id uint32) *sessionPlayer {
	if p := a.players[id]; p != nil {
		return p
	}
	eng := newLiveEngine()
	player := ui.NewEngineVideoPlayer(eng)
	player.SetMuted(true)
	p := &sessionPlayer{engine: eng, player: player}
	a.players[id] = p
	return p
}

func (a *app) pumpVideo(id uint32) {
	p := a.players[id]
	if p == nil {
		return
	}
	cfg, codec, frames := a.ctl.TakeVideo(id)
	if len(cfg) > 0 {
		c := vt.H264
		if codec == 2 {
			c = vt.HEVC
		}
		_ = p.engine.SetConfig(c, cfg)
	}
	for _, au := range frames {
		p.engine.PushAnnexB(au)
	}
}

func (a *app) dropClosed(live map[uint32]bool) {
	for id, p := range a.players {
		if live[id] {
			continue
		}
		_ = p.engine.Close()
		delete(a.players, id)
	}
	for id, tw := range a.torn {
		if live[id] {
			continue
		}
		delete(a.torn, id)
		if tw.win != nil {
			tw.closing = true
			tw.win.Close()
		}
	}
}

func (a *app) selectFocused(docked []Tab, pkg string) {
	if pkg == "" {
		return
	}
	for i, tab := range docked {
		if tab.Package == pkg {
			a.tabIndex.Set(i)
			return
		}
	}
	for _, tab := range a.tabs.Peek() {
		if tab.Package == pkg && tab.TornOff {
			if tw := a.torn[tab.SessionID]; tw != nil && tw.win != nil {
				tw.win.Focus()
			}
		}
	}
}

func (a *app) ensureTorn(tab Tab) {
	tw := a.torn[tab.SessionID]
	if tw == nil {
		tw = &tornWindow{pinned: ui.NewSignal(false)}
		a.torn[tab.SessionID] = tw
		tw.win = openTornWindow(a, tab)
	}
	if tw.win != nil && (tw.size[0] != tab.Width || tw.size[1] != tab.Height) && tab.Width > 0 && tab.Height > 0 {
		tw.size = [2]int{tab.Width, tab.Height}
		w, h := tornWindowSize(tab.Width, tab.Height)
		tw.win.SetAspectRatio(float64(tab.Width) / float64(tab.Height))
		tw.win.SetSize(w, h)
	}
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

	ui.Show(func() bool { return a.paired.Get() }, func() {
		a.matchedView()
	}, func() {
		a.unpairedView()
	})
}

func (a *app) unpairedView() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Column().Style(page).Children(func() {
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			return s.Of(s.Height(maxf(b.Height, 36)), s.Width(s.Fill))
		}))
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24, 32)).Children(func() {
			ui.Column().Style(column).Children(func() {
				if logoBmp != nil {
					ui.Image(logoBmp).Fit(ui.Contain).Style(s.Width(88), s.Height(88))
				}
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
				a.pairPane()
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
			ui.Text("这个应用包不完整，缺少内置的 adb。").Style(note)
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

func (a *app) matchedView() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Column().Style(page).Children(func() {
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			return s.Of(
				s.Height(maxf(b.Height, 36)),
				s.Width(s.Fill),
				s.Padding(0, 12, 0, b.Left+8),
				s.Align(s.Center),
				s.Gap(10),
			)
		})).Children(func() {
			if logoBmp != nil {
				ui.Image(logoBmp).Fit(ui.Contain).Style(s.Width(18), s.Height(18))
			}
			ui.Text("Sia").Style(s.FontWeight(s.Semibold), s.FontSize(13))
			ui.Text(func() string {
				if a.helper.Get() != "" {
					return a.helper.Get()
				}
				return "已连接"
			}).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12), s.Grow(1))
			ui.Button("刷新").Style(flat).OnClick(func() { a.ctl.RefreshApps() })
		})
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
			a.appSidebar()
			a.tabWorkspace()
		})
	})
}

func (a *app) appSidebar() {
	ui.Column().Style(sidebar).Children(func() {
		ui.Text("应用").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(4, 6))
		ui.Show(func() bool { return len(a.apps.Get()) == 0 }, func() {
			ui.Text("连上手机后，这里会列出可以打开的应用。").Style(note)
		}, func() {
			ui.GridView(a.apps, func(app protocol.App) string { return app.Package }, func(app protocol.App, r ui.ListRow) {
				ui.Column().Style(s.Align(s.Center), s.Gap(6), s.Padding(8, 4)).Children(func() {
					a.appIcon(app, 40)
					ui.Text(app.Label).Style(s.FontSize(11), s.TextAlign(s.Center), s.MaxLines(2))
				})
			}).CellSize(72, 84).
				ItemLabel(func(app protocol.App) string { return app.Label }).
				OnActivate(func(app protocol.App) { a.ctl.OpenApp(app.Package) }).
				Label("应用").
				Style(s.Grow(1), s.Width(s.Fill))
		})
	})
}

func (a *app) appForPackage(pkg, label string) protocol.App {
	for _, app := range a.apps.Get() {
		if app.Package == pkg {
			return app
		}
	}
	return protocol.App{Package: pkg, Label: label}
}

func (a *app) appIcon(app protocol.App, size float32) {
	ui.Show(func() bool { return len(app.IconPNG) > 0 }, func() {
		if bmp, err := ui.DecodeBitmap(app.IconPNG); err == nil {
			ui.Image(bmp).Fit(ui.Contain).Style(s.Width(size), s.Height(size), s.Radius(10))
			return
		}
		a.letterIcon(app.Label, size)
	}, func() {
		a.letterIcon(app.Label, size)
	})
}

func (a *app) letterIcon(label string, size float32) {
	letter := "?"
	if label != "" {
		r, _ := utf8.DecodeRuneInString(label)
		letter = string(r)
	}
	ui.Column().Style(s.Width(size), s.Height(size), s.Radius(10), s.Background(s.Palette.Background), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(letter).Style(s.FontSize(16), s.FontWeight(s.Semibold))
	})
}

func (a *app) tabWorkspace() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		tabs := ui.TabsBase(a.tabIndex)
		tabs.Reorder(func(from, to int) { a.ctl.ReorderTabs(from, to) })
		tabs.OnClose(func(i int) {
			docked := a.docked.Peek()
			if i >= 0 && i < len(docked) {
				a.ctl.CloseTab(docked[i].SessionID)
			}
		})
		tabs.List.Style(s.Direction(s.Horizontal), s.Gap(2), s.Padding(6, 8), s.Overflow(s.ScrollX), s.MinHeight(36)).
			ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 3, ThumbWidth: 3}).
			Children(func() {
				ui.For(a.docked, func(tab Tab) uint32 { return tab.SessionID }, func(tab Tab) {
					id := tab.SessionID
					pkg := tab.Package
					label := tab.Label
					tabs.Tab().Label(tab.Label).Style(tabStyle).
						OnDragMissed(func(ui.Point) { a.tearOff(id) }).
						Children(func() {
							ui.Dynamic(func() {
								a.appIcon(a.appForPackage(pkg, label), 14)
							})
							ui.Text(label).Style(s.FontSize(12), s.NoWrap(true))
							tabs.CloseButton().Style(s.Padding(0, 2)).Children(func() {
								ui.Text("×").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							})
						})
				})
			})
		ui.Show(func() bool { return a.openNote.Get() != "" && len(a.docked.Get()) > 0 }, func() {
			ui.Text(a.openNote).Style(s.Padding(4, 12), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
		})
		ui.Show(func() bool { return len(a.docked.Get()) == 0 }, func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text("从左侧双击应用，在这里打开。").Style(muted)
				ui.Show(func() bool { return a.openNote.Get() != "" }, func() {
					ui.Text(a.openNote).Style(note)
				})
			})
		}, func() {
			ui.Dynamic(func() {
				docked := a.docked.Get()
				i := a.tabIndex.Get()
				if i < 0 || i >= len(docked) {
					return
				}
				a.sessionPane(docked[i])
			})
		})
	})
}

func (a *app) sessionPane(tab Tab) {
	p := a.ensurePlayer(tab.SessionID)
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Video(p.player).Fit(ui.Contain).Style(s.Width(s.Fill), s.Grow(1))
	})
}

func (a *app) tearOff(id uint32) {
	a.ctl.TearOff(id)
}

func (a *app) tornView(sessionID uint32) {
	c := ui.Current()
	bar := c.TitleBar()
	tw := a.torn[sessionID]
	if tw == nil {
		tw = &tornWindow{pinned: ui.NewSignal(false)}
		a.torn[sessionID] = tw
	}
	p := a.ensurePlayer(sessionID)
	ui.Column().Style(page).Children(func() {
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			return s.Of(
				s.Height(maxf(b.Height, 36)),
				s.Width(s.Fill),
				s.Padding(0, 10, 0, b.Left+8),
				s.Align(s.Center),
			)
		})).Children(func() {
			ui.Text(func() string {
				for _, tab := range a.tabs.Get() {
					if tab.SessionID == sessionID {
						return tab.Label
					}
				}
				return "Sia"
			}).Style(s.FontSize(12), s.Grow(1), s.TextColor(s.Palette.TextMuted))
			ui.Button("").Label("置顶").Style(s.Dynamic(func() s.Attr {
				st := flat
				if tw.pinned.Get() {
					st = s.Of(flat, s.TextColor(s.Palette.Text))
				}
				return st
			})).OnClick(func() {
				next := !tw.pinned.Peek()
				tw.pinned.Set(next)
				if tw.win != nil {
					tw.win.SetAlwaysOnTop(next)
				}
			}).Children(func() {
				ui.Icon(pinIcon).Style(s.Width(14), s.Height(14))
			})
		})
		ui.Video(p.player).Fit(ui.Contain).Style(s.Width(s.Fill), s.Grow(1), s.Background(s.RGB(0x11, 0x11, 0x11)))
	})
}

func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
