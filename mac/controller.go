package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"siamac/adb"
	"siamac/discover"
	"siamac/helper"
	"siamac/pair"
	"siamac/protocol"
	"siamac/session"
	"siamac/store"
)

const (
	phaseNeedLocalNet = "需要本地网络权限"
	phaseSearching    = "正在查找手机"
	phaseWaitScan     = "等待扫码"
	phaseWaitCode     = "等待配对码"
	phasePairing      = "正在配对"
	phaseConnecting   = "正在连接"
	phaseStarting     = "正在启动会话"
	phaseConnected    = "已连接"
	phaseWaitWireless = "等待无线调试"
	phaseRepair       = "需要重新配对"
)

// Snapshot is the UI-facing state of the Mac client.
type Snapshot struct {
	Phase          string
	Detail         string
	MacName        string
	SessionID      string
	Payload        string
	QRPNG          []byte
	ADBPath        string
	ADBMissing     bool
	LocalNetDenied bool
	Pairing        []discover.Service
	Connect        []discover.Service
	SelectedPair   string
	ManualAddr     string
	PairedName     string
	Apps           []protocol.App
	HelperNote     string
	OpenNote       string
	HasStream      bool
	Tabs           []Tab
	FocusPackage   string
}

// Tab is one opened app session shown in the main window or a torn-off window.
type Tab struct {
	SessionID uint32
	Package   string
	Label     string
	Width     int
	Height    int
	Rotation  byte
	TornOff   bool
}

type controller struct {
	mu       sync.Mutex
	snap     Snapshot
	guide    pair.Guide
	browser  *discover.Browser
	adb      *adb.Client
	store    *store.Store
	session  *session.Client
	serial   string
	phoneIP  string
	onChange func(Snapshot)
	cancel   context.CancelFunc
	pending  []string
	sessions map[uint32]*liveSession
	order    []uint32
}

type liveSession struct {
	tab    Tab
	cfg    []byte
	codec  byte
	frames [][]byte
}

func newController() *controller {
	path, _ := store.DefaultPath()
	c := &controller{
		browser: discover.NewBrowser(),
		store:   &store.Store{Path: path},
	}
	if client, err := adb.New(); err == nil {
		c.adb = client
		c.snap.ADBPath = client.Bin
	} else {
		c.snap.ADBMissing = true
	}
	return c
}

func (c *controller) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return copySnapshot(c.snap)
}

func copySnapshot(s Snapshot) Snapshot {
	s.Pairing = append([]discover.Service(nil), s.Pairing...)
	s.Connect = append([]discover.Service(nil), s.Connect...)
	s.Apps = append([]protocol.App(nil), s.Apps...)
	s.Tabs = append([]Tab(nil), s.Tabs...)
	s.QRPNG = append([]byte(nil), s.QRPNG...)
	return s
}

func (c *controller) set(fn func(*Snapshot)) {
	c.mu.Lock()
	fn(&c.snap)
	snap := copySnapshot(c.snap)
	cb := c.onChange
	c.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

func (c *controller) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	discover.TriggerLocalNetwork()
	c.browser.Start(ctx)
	c.refreshGuide()
	go c.loop(ctx)
}

func (c *controller) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
	c.browser.Stop()
	if c.session != nil {
		_ = c.session.Close()
	}
}

func (c *controller) refreshGuide() {
	name, _ := os.Hostname()
	g, err := pair.NewGuide(name, time.Now())
	if err != nil {
		c.set(func(s *Snapshot) { s.Detail = err.Error() })
		return
	}
	png, err := pair.QRPNG(g.Payload(), 280)
	if err != nil {
		c.set(func(s *Snapshot) { s.Detail = err.Error() })
		return
	}
	c.mu.Lock()
	c.guide = g
	c.mu.Unlock()
	paired := c.store.Paired()
	c.set(func(s *Snapshot) {
		s.MacName = g.MacName
		s.SessionID = g.SessionID
		s.Payload = g.Payload()
		s.QRPNG = png
		if paired {
			devs, _ := c.store.Load()
			if len(devs) > 0 {
				s.PairedName = devs[0].DisplayName
				s.Phase = phaseWaitWireless
			}
		} else {
			s.Phase = phaseWaitScan
			if s.Detail == "" {
				s.Detail = "用 Sia Android 应用扫描此引导码，然后在手机上打开「使用配对码配对设备」，把 6 位码输入这里。"
			}
		}
	})
}

func (c *controller) loop(ctx context.Context) {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c.tick()
		}
	}
}

func (c *controller) tick() {
	c.mu.Lock()
	guide := c.guide
	phase := c.snap.Phase
	c.mu.Unlock()
	if !guide.Expiry.IsZero() && guide.Expired(time.Now()) && (phase == phaseWaitScan || phase == phaseWaitCode || phase == phaseSearching) {
		c.refreshGuide()
	}
	denied := c.browser.Denied()
	pairing := c.browser.Pairing()
	connect := c.browser.Connect()
	c.set(func(s *Snapshot) {
		s.LocalNetDenied = denied
		s.Pairing = pairing
		s.Connect = connect
		if denied {
			s.Phase = phaseNeedLocalNet
			s.Detail = "本地网络被拒绝。打开 系统设置 → 隐私与安全性 → 本地网络，允许 Sia。发现、配对、连接和会话直连都会失败。"
			return
		}
		if s.Phase == phaseNeedLocalNet {
			if c.store.Paired() {
				s.Phase = phaseWaitWireless
			} else {
				s.Phase = phaseWaitScan
			}
		}
		if len(pairing) == 1 && s.SelectedPair == "" {
			s.SelectedPair = pairing[0].Name
		}
		if (s.Phase == phaseWaitScan || s.Phase == phaseSearching) && len(pairing) > 0 {
			s.Phase = phaseWaitCode
			s.Detail = "已看到配对服务。请把手机上的 6 位配对码输入下方。"
		}
		if s.Phase == phaseWaitWireless && len(connect) > 0 {
			s.Detail = "已发现无线调试连接端口，正在重连。"
		}
	})
	c.mu.Lock()
	phase = c.snap.Phase
	c.mu.Unlock()
	if phase == phaseWaitWireless {
		c.tryReconnect()
	}
}

func (c *controller) SelectPair(name string) {
	c.set(func(s *Snapshot) { s.SelectedPair = name })
}

func (c *controller) SetManual(addr string) {
	c.set(func(s *Snapshot) { s.ManualAddr = addr })
}

func (c *controller) SkipScan() {
	c.set(func(s *Snapshot) {
		s.Phase = phaseWaitCode
		s.Detail = "已跳过扫码。请在手机无线调试中打开「使用配对码配对设备」，并把 6 位码输入这里。"
	})
}

func (c *controller) PairWithCode(code string) {
	code = strings.TrimSpace(code)
	if !pair.ValidPairingCode(code) {
		c.set(func(s *Snapshot) { s.Detail = "请输入手机上显示的 6 位配对码。" })
		return
	}
	c.mu.Lock()
	client := c.adb
	manual := c.snap.ManualAddr
	selected := c.snap.SelectedPair
	pairing := append([]discover.Service(nil), c.snap.Pairing...)
	c.mu.Unlock()
	if client == nil {
		c.set(func(s *Snapshot) {
			s.ADBMissing = true
			s.Detail = adb.MissingError{}.Error()
		})
		return
	}
	addr := strings.TrimSpace(manual)
	var chosen discover.Service
	if addr == "" {
		if selected == "" && len(pairing) == 1 {
			chosen = pairing[0]
		}
		for _, p := range pairing {
			if p.Name == selected {
				chosen = p
			}
		}
		if chosen.Port == 0 {
			c.set(func(s *Snapshot) {
				s.Phase = phaseWaitCode
				s.Detail = "还没有配对端口。请保持手机配对码对话框开着，或在下方手动填写 IP:端口。"
			})
			return
		}
		addr = chosen.Addr()
		c.phoneIP = chosen.IPv4
		if c.phoneIP == "" {
			c.phoneIP = chosen.Host
		}
	} else {
		host, _, err := net.SplitHostPort(addr)
		if err == nil {
			c.phoneIP = host
		}
	}
	c.set(func(s *Snapshot) {
		s.Phase = phasePairing
		s.Detail = "正在配对 " + addr + "。请保持手机配对页开着。"
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := client.Pair(ctx, addr, code); err != nil {
			c.set(func(s *Snapshot) {
				s.Phase = phaseWaitCode
				s.Detail = "配对失败：" + err.Error() + "。请重新打开配对码对话框并使用新码。"
			})
			return
		}
		guid := discover.GUID(chosen.Name)
		_ = c.store.Save([]store.Device{{GUID: guid, Serial: guid, DisplayName: chosen.Name}})
		c.connectAfterPair(guid)
	}()
}

func (c *controller) connectAfterPair(guid string) {
	c.set(func(s *Snapshot) {
		s.Phase = phaseConnecting
		s.Detail = "配对完成，正在查找当前连接端口。"
	})
	deadline := time.Now().Add(30 * time.Second)
	var target discover.Service
	for time.Now().Before(deadline) {
		for _, svc := range c.browser.Connect() {
			if guid == "" || strings.Contains(svc.Name, guid) || (c.phoneIP != "" && svc.IPv4 == c.phoneIP) {
				target = svc
				break
			}
		}
		if target.Port != 0 {
			break
		}
		time.Sleep(400 * time.Millisecond)
	}
	if target.Port == 0 {
		c.set(func(s *Snapshot) {
			s.Phase = phaseWaitWireless
			s.Detail = "配对成功，但还没看到连接端口。请保持无线调试开启。"
		})
		return
	}
	c.connectAndStart(target)
}

func (c *controller) tryReconnect() {
	c.mu.Lock()
	if c.snap.Phase == phaseConnecting || c.snap.Phase == phaseStarting || c.snap.Phase == phaseConnected {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	devs, err := c.store.Load()
	if err != nil || len(devs) == 0 {
		return
	}
	dev := devs[0]
	for _, svc := range c.browser.Connect() {
		if strings.Contains(svc.Name, dev.GUID) || strings.Contains(svc.Name, dev.Serial) {
			c.connectAndStart(svc)
			return
		}
	}
}

func (c *controller) connectAndStart(target discover.Service) {
	c.mu.Lock()
	client := c.adb
	c.mu.Unlock()
	if client == nil {
		c.set(func(s *Snapshot) {
			s.ADBMissing = true
			s.Detail = adb.MissingError{}.Error()
		})
		return
	}
	addr := target.Addr()
	c.phoneIP = target.IPv4
	c.set(func(s *Snapshot) {
		s.Phase = phaseConnecting
		s.Detail = "正在连接 " + addr
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := client.Connect(ctx, addr); err != nil {
			c.set(func(s *Snapshot) {
				s.Phase = phaseWaitWireless
				s.Detail = "连接失败：" + err.Error()
			})
			return
		}
		c.serial = addr
		c.startSession()
	}()
}

func (c *controller) startSession() {
	c.set(func(s *Snapshot) {
		s.Phase = phaseStarting
		s.Detail = "控制面已连接，正在启动 helper。"
	})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		c.mu.Lock()
		client := c.adb
		serial := c.serial
		ip := c.phoneIP
		c.mu.Unlock()
		ready, token, err := helper.Start(ctx, client, serial, "")
		if err != nil {
			c.set(func(s *Snapshot) {
				s.Phase = phaseConnected
				s.HelperNote = err.Error()
				s.Detail = "无线调试已连接。会话尚未建立。"
				s.PairedName = serial
			})
			return
		}
		addr := net.JoinHostPort(ip, fmt.Sprintf("%d", ready.Port))
		cli, err := session.Dial(addr, ready.CertSHA256, 8*time.Second)
		if err != nil {
			c.set(func(s *Snapshot) {
				s.Phase = phaseConnected
				s.HelperNote = "会话 TLS 失败：" + err.Error()
				s.Detail = "helper 已启动，但会话连接失败。"
			})
			return
		}
		if _, err := cli.Handshake(token); err != nil {
			_ = cli.Close()
			c.set(func(s *Snapshot) {
				s.Phase = phaseRepair
				s.Detail = "会话握手失败：" + err.Error()
			})
			return
		}
		cli.Start(c.handleFrame)
		apps, err := cli.ListApps()
		if err != nil {
			_ = cli.Close()
			c.set(func(s *Snapshot) {
				s.Phase = phaseConnected
				s.Detail = "会话已建立，但读取应用列表失败：" + err.Error()
			})
			return
		}
		c.mu.Lock()
		c.session = cli
		c.sessions = map[uint32]*liveSession{}
		c.order = nil
		c.pending = nil
		c.mu.Unlock()
		c.set(func(s *Snapshot) {
			s.Phase = phaseConnected
			s.Apps = apps
			s.Detail = "已连接。双击一个应用即可打开。"
			s.HelperNote = ""
			s.Tabs = nil
		})
		go c.fetchIcons(cli, apps)
	}()
}

func (c *controller) fetchIcons(cli *session.Client, apps []protocol.App) {
	for i, app := range apps {
		png, err := cli.GetAppIcon(app.Package)
		if err != nil || len(png) == 0 {
			continue
		}
		apps[i].IconPNG = png
		copied := append([]protocol.App(nil), apps...)
		c.set(func(s *Snapshot) { s.Apps = copied })
	}
}

func (c *controller) handleFrame(f protocol.Frame) {
	switch f.Type {
	case protocol.TypeGOODBYE:
		return
	case protocol.TypeSESSIONOPENED:
		opened, err := protocol.DecodeSessionOpened(f.Payload)
		if err != nil {
			return
		}
		c.mu.Lock()
		pkg := ""
		if len(c.pending) > 0 {
			pkg = c.pending[0]
			c.pending = c.pending[1:]
		}
		label := pkg
		for _, app := range c.snap.Apps {
			if app.Package == pkg {
				label = app.Label
				break
			}
		}
		if c.sessions == nil {
			c.sessions = map[uint32]*liveSession{}
		}
		c.sessions[f.SessionID] = &liveSession{tab: Tab{
			SessionID: f.SessionID,
			Package:   pkg,
			Label:     label,
			Width:     int(opened.Width),
			Height:    int(opened.Height),
		}}
		c.order = append(c.order, f.SessionID)
		tabs := c.tabListLocked()
		c.mu.Unlock()
		c.set(func(s *Snapshot) {
			s.Tabs = tabs
			s.FocusPackage = pkg
			s.OpenNote = ""
			s.HasStream = true
		})
	case protocol.TypeSESSIONCLOSED:
		c.mu.Lock()
		delete(c.sessions, f.SessionID)
		c.order = removeID(c.order, f.SessionID)
		tabs := c.tabListLocked()
		c.mu.Unlock()
		c.set(func(s *Snapshot) { s.Tabs = tabs })
	case protocol.TypeVIDEOCONFIG:
		cfg, err := protocol.DecodeVideoConfig(f.Payload)
		if err != nil {
			return
		}
		c.mu.Lock()
		sess := c.sessions[f.SessionID]
		if sess != nil {
			sess.cfg = append([]byte(nil), cfg.Config...)
			sess.codec = cfg.Codec
			if cfg.Width > 0 {
				sess.tab.Width = int(cfg.Width)
			}
			if cfg.Height > 0 {
				sess.tab.Height = int(cfg.Height)
			}
			sess.tab.Rotation = cfg.Rotation
		}
		tabs := c.tabListLocked()
		c.mu.Unlock()
		c.set(func(s *Snapshot) {
			s.HasStream = true
			s.Tabs = tabs
		})
	case protocol.TypeVIDEOFRAME:
		if f.Flags&protocol.FlagEnd != 0 {
			return
		}
		fr, err := protocol.DecodeVideoFrame(f.Payload)
		if err != nil {
			return
		}
		c.mu.Lock()
		sess := c.sessions[f.SessionID]
		if sess != nil {
			sess.frames = append(sess.frames, fr.NAL)
			if len(sess.frames) > 4 {
				sess.frames = sess.frames[len(sess.frames)-4:]
			}
		}
		c.mu.Unlock()
		c.set(func(s *Snapshot) { s.HasStream = true })
	case protocol.TypeDISPLAYEVENT:
		ev, err := protocol.DecodeDisplayEvent(f.Payload)
		if err != nil {
			return
		}
		c.mu.Lock()
		sess := c.sessions[f.SessionID]
		if sess != nil {
			if ev.Width > 0 {
				sess.tab.Width = int(ev.Width)
			}
			if ev.Height > 0 {
				sess.tab.Height = int(ev.Height)
			}
			sess.tab.Rotation = ev.Rotation
		}
		tabs := c.tabListLocked()
		c.mu.Unlock()
		c.set(func(s *Snapshot) { s.Tabs = tabs })
	case protocol.TypeERROR:
		c.set(func(s *Snapshot) { s.OpenNote = "helper 返回错误" })
	}
}

func (c *controller) tabListLocked() []Tab {
	out := make([]Tab, 0, len(c.order))
	for _, id := range c.order {
		if sess := c.sessions[id]; sess != nil {
			out = append(out, sess.tab)
		}
	}
	return out
}

func removeID(ids []uint32, id uint32) []uint32 {
	out := ids[:0]
	for _, v := range ids {
		if v != id {
			out = append(out, v)
		}
	}
	return append([]uint32(nil), out...)
}

func (c *controller) TakeVideo(sessionID uint32) (cfg []byte, codec byte, frames [][]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	sess := c.sessions[sessionID]
	if sess == nil {
		return nil, 0, nil
	}
	cfg = append([]byte(nil), sess.cfg...)
	codec = sess.codec
	frames = sess.frames
	sess.frames = nil
	sess.cfg = nil
	return cfg, codec, frames
}

func (c *controller) OpenApp(pkg string) {
	c.mu.Lock()
	cli := c.session
	for _, sess := range c.sessions {
		if sess.tab.Package == pkg {
			c.mu.Unlock()
			c.set(func(s *Snapshot) {
				s.FocusPackage = pkg
				s.OpenNote = ""
			})
			return
		}
	}
	n := len(c.sessions) + len(c.pending)
	c.mu.Unlock()
	if cli == nil {
		c.set(func(s *Snapshot) {
			s.OpenNote = "helper 尚未可用，无法建立虚拟屏会话。已准备发送 OPEN_SESSION（" + pkg + "）。"
		})
		return
	}
	if n >= protocol.MaxSessions {
		c.set(func(s *Snapshot) { s.OpenNote = "最多同时打开 4 个应用。" })
		return
	}
	c.mu.Lock()
	c.pending = append(c.pending, pkg)
	c.mu.Unlock()
	if err := cli.OpenSession(pkg); err != nil {
		c.set(func(s *Snapshot) { s.OpenNote = "OPEN_SESSION 失败：" + err.Error() })
		return
	}
	c.set(func(s *Snapshot) {
		s.OpenNote = ""
		s.FocusPackage = pkg
	})
}

func (c *controller) CloseTab(sessionID uint32) {
	c.mu.Lock()
	cli := c.session
	delete(c.sessions, sessionID)
	c.order = removeID(c.order, sessionID)
	tabs := c.tabListLocked()
	c.mu.Unlock()
	if cli != nil {
		_ = cli.CloseSession(sessionID)
	}
	c.set(func(s *Snapshot) { s.Tabs = tabs })
}

func (c *controller) TearOff(sessionID uint32) {
	c.mu.Lock()
	if sess := c.sessions[sessionID]; sess != nil {
		sess.tab.TornOff = true
	}
	tabs := c.tabListLocked()
	c.mu.Unlock()
	c.set(func(s *Snapshot) { s.Tabs = tabs })
}

func (c *controller) FocusPackage(pkg string) {
	c.set(func(s *Snapshot) { s.FocusPackage = pkg })
}

func (c *controller) ReorderTabs(from, to int) {
	c.mu.Lock()
	docked := make([]uint32, 0, len(c.order))
	torn := make([]uint32, 0)
	for _, id := range c.order {
		sess := c.sessions[id]
		if sess == nil {
			continue
		}
		if sess.tab.TornOff {
			torn = append(torn, id)
		} else {
			docked = append(docked, id)
		}
	}
	if from < 0 || from >= len(docked) {
		c.mu.Unlock()
		return
	}
	id := docked[from]
	docked = append(docked[:from], docked[from+1:]...)
	if to > from {
		to--
	}
	if to < 0 {
		to = 0
	}
	if to > len(docked) {
		to = len(docked)
	}
	docked = append(docked[:to], append([]uint32{id}, docked[to:]...)...)
	c.order = append(docked, torn...)
	tabs := c.tabListLocked()
	c.mu.Unlock()
	c.set(func(s *Snapshot) { s.Tabs = tabs })
}

func (c *controller) RefreshApps() {
	c.mu.Lock()
	cli := c.session
	c.mu.Unlock()
	if cli == nil {
		c.set(func(s *Snapshot) { s.Detail = "会话尚未建立，不能列举应用。" })
		return
	}
	apps, err := cli.ListApps()
	if err != nil {
		c.set(func(s *Snapshot) { s.Detail = err.Error() })
		return
	}
	c.set(func(s *Snapshot) { s.Apps = apps })
	go c.fetchIcons(cli, apps)
}
