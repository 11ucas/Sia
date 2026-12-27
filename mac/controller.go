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
	videoCfg []byte
	videoAU  [][]byte
	codec    byte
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
	return c.snap
}

func (c *controller) set(fn func(*Snapshot)) {
	c.mu.Lock()
	fn(&c.snap)
	snap := c.snap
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
		c.mu.Unlock()
		c.set(func(s *Snapshot) {
			s.Phase = phaseConnected
			s.Apps = apps
			s.Detail = "已连接。选择一个应用即可打开。"
			s.HelperNote = ""
		})
		go c.readSession(cli)
	}()
}

func (c *controller) readSession(cli *session.Client) {
	for {
		f, err := cli.ReadFrame()
		if err != nil {
			return
		}
		switch f.Type {
		case protocol.TypeVIDEOCONFIG:
			cfg, err := protocol.DecodeVideoConfig(f.Payload)
			if err != nil {
				continue
			}
			c.mu.Lock()
			c.videoCfg = cfg.Config
			c.codec = cfg.Codec
			c.mu.Unlock()
			c.set(func(s *Snapshot) { s.HasStream = true })
		case protocol.TypeVIDEOFRAME:
			fr, err := protocol.DecodeVideoFrame(f.Payload)
			if err != nil {
				continue
			}
			c.mu.Lock()
			c.videoAU = append(c.videoAU, fr.NAL)
			if len(c.videoAU) > 4 {
				c.videoAU = c.videoAU[len(c.videoAU)-4:]
			}
			c.mu.Unlock()
			c.set(func(s *Snapshot) { s.HasStream = true })
		}
	}
}

func (c *controller) TakeVideo() (cfg []byte, codec byte, frames [][]byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg = append([]byte(nil), c.videoCfg...)
	codec = c.codec
	frames = c.videoAU
	c.videoAU = nil
	return cfg, codec, frames
}

func (c *controller) OpenApp(pkg string) {
	c.mu.Lock()
	cli := c.session
	c.mu.Unlock()
	if cli == nil {
		c.set(func(s *Snapshot) {
			s.OpenNote = "helper 尚未可用，无法建立虚拟屏会话。已准备发送 OPEN_SESSION（" + pkg + "）。"
		})
		return
	}
	if err := cli.OpenSession(pkg); err != nil {
		c.set(func(s *Snapshot) { s.OpenNote = "OPEN_SESSION 失败：" + err.Error() })
		return
	}
	c.set(func(s *Snapshot) {
		s.OpenNote = "已发送 OPEN_SESSION：" + pkg
	})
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
}
