//go:build windows

package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/fogleman/gg"
	"golang.org/x/sys/windows"
)

const (
	wmTimer      = 0x113
	wmMouseMove  = 0x200
	wmLUp        = 0x202
	wmLDbl       = 0x203
	wmRUp        = 0x205
	wmMUp        = 0x208
	wmWheel      = 0x20A
	wmMouseLeave = 0x2A3
	wmMouseAct   = 0x21
	wmHotkey     = 0x312
	wmDestroy    = 2
	wmTray       = 0x8001
	wmOpenSet    = 0x8002
)

type App struct {
	hwnd       uintptr
	cfg        *Config
	srv        *Server
	eng        *Engine
	rend       *Renderer
	wf         *WeatherFetcher
	vol        Volume
	cpu        cpuSampler
	media      mediaScan
	dib, dc    uintptr
	bits       unsafe.Pointer
	dibW       int
	dibH       int
	dpi        float64
	cfgVer     int64
	lastDraw   string
	visible    bool
	hover      bool
	tracking   bool
	hoverAmt   float64
	lastTick   time.Time
	curID      string
	fromW      float64
	toW        float64
	curW       float64
	animStart  time.Time
	idStart    time.Time
	hits       []Hit
	hasContent bool
	interval   uint32
	taskbarMsg uint32
	icon       uintptr
	// cached sensors
	in                                            Inputs
	tPower, tPriv, tMedia, tStat, tFS, tTop, tVol time.Time
	fs                                            bool
	hideApp                                       bool
	autoSet                                       int // -1 unknown, 0 off, 1 on
	hotkeyCur                                     string
	clickthru                                     bool
	lastLeft                                      time.Time
}

var app *App

func main() {
	runtime.LockOSThread()
	debug.SetGCPercent(50)
	runtime.GOMAXPROCS(2)
	notrim := os.Getenv("NOWBAR_NOTRIM") != ""
	freeMem = func() {
		debug.FreeOSMemory()
		if notrim {
			return
		}
		pSetWorkingSetSize.Call(^uintptr(0), ^uintptr(0), ^uintptr(0))
	}
	go func() {
		time.Sleep(4 * time.Second)
		freeMem()
		for {
			time.Sleep(60 * time.Second)
			freeMem()
		}
	}()
	mtx, _, err := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(u16("NowBarPlusSingleton"))))
	_ = mtx
	if err == windows.ERROR_ALREADY_EXISTS {
		h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(u16("NowBarPlusWnd"))), 0)
		if h != 0 {
			pPostMessage.Call(h, wmOpenSet, 0, 0)
		}
		return
	}
	pSetProcessDPIAw.Call()
	pCoInitializeEx.Call(0, 2)
	dir, _ := os.UserConfigDir()
	cfg := NewConfig(filepath.Join(dir, "NowBarPlus", "config.json"))
	cfg.Save()
	a := &App{cfg: cfg, srv: NewServer(cfg), wf: &WeatherFetcher{}, autoSet: -1, dpi: 1}
	app = a
	a.eng = NewEngine(time.Now())
	a.rend = NewRenderer(cfg)
	a.rend.FontLoader = loadFont
	a.srv.Fonts = listFonts
	a.srv.Status = func() map[string]interface{} { return map[string]interface{}{"ok": true} }
	if r, _, _ := pGetDpiForSystem.Call(); r != 0 {
		a.dpi = float64(r) / 96
	}
	a.createWindow()
	a.addTray()
	a.cfgVer = -1
	a.eng.Hidden = cfg.B("starthidden")
	pSetTimer.Call(a.hwnd, 1, 100, 0)
	a.interval = 100
	var m MSG
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (a *App) createWindow() {
	hInst, _, _ := pGetModuleHandle.Call(0)
	cur, _, _ := pLoadCursor.Call(0, 32512)
	cls := u16("NowBarPlusWnd")
	wc := WNDCLASSEX{Size: uint32(unsafe.Sizeof(WNDCLASSEX{})), Style: 8, WndProc: syscall.NewCallback(wndProc), Instance: hInst, Cursor: cur, ClassName: cls}
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	// WS_EX_LAYERED|TOPMOST|TOOLWINDOW|NOACTIVATE
	h, _, _ := pCreateWindowEx.Call(0x80000|0x8|0x80|0x8000000, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("Now Bar Plus"))), 0x80000000, 0, 0, 1, 1, 0, 0, hInst, 0)
	a.hwnd = h
	a.taskbarMsg = uint32(regMsg("TaskbarCreated"))
}

func regMsg(s string) uintptr {
	r, _, _ := pRegisterWinMsg.Call(uintptr(unsafe.Pointer(u16(s))))
	return r
}

// ---------- tray ----------

func (a *App) makeIcon() uintptr {
	const n = 32
	dc := gg.NewContext(n, n)
	dc.SetRGBA(0, 0, 0, 0)
	dc.Clear()
	dc.SetRGB(0.08, 0.09, 0.12)
	dc.DrawRoundedRectangle(1, 9, 30, 14, 7)
	dc.Fill()
	dc.SetRGB(0.23, 0.63, 1)
	dc.DrawCircle(9, 16, 3)
	dc.Fill()
	dc.SetRGB(1, 1, 1)
	dc.DrawRoundedRectangle(15, 14.5, 11, 3, 1.5)
	dc.Fill()
	img := dc.Image().(*image.RGBA)
	px := make([]byte, n*n*4)
	for i := 0; i < n*n*4; i += 4 {
		px[i], px[i+1], px[i+2], px[i+3] = img.Pix[i+2], img.Pix[i+1], img.Pix[i], img.Pix[i+3]
	}
	color, _, _ := pCreateBitmap.Call(n, n, 1, 32, uintptr(unsafe.Pointer(&px[0])))
	mask, _, _ := pCreateBitmap.Call(n, n, 1, 1, 0)
	ii := ICONINFO{IsIcon: 1, Mask: mask, Color: color}
	h, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	pDeleteObject.Call(color)
	pDeleteObject.Call(mask)
	return h
}

func (a *App) addTray() {
	if a.icon == 0 {
		a.icon = a.makeIcon()
	}
	nd := NOTIFYICONDATA{Hwnd: a.hwnd, ID: 1, Flags: 1 | 2 | 4, CallbackMessage: wmTray, Icon: a.icon}
	nd.Size = uint32(unsafe.Sizeof(nd))
	copy(nd.Tip[:], windows.StringToUTF16("Now Bar Plus"))
	pShellNotifyIcon.Call(0, uintptr(unsafe.Pointer(&nd)))
}

func (a *App) removeTray() {
	nd := NOTIFYICONDATA{Hwnd: a.hwnd, ID: 1}
	nd.Size = uint32(unsafe.Sizeof(nd))
	pShellNotifyIcon.Call(2, uintptr(unsafe.Pointer(&nd)))
}

func (a *App) trayMenu() {
	m, _, _ := pCreatePopupMenu.Call()
	add := func(id uintptr, text string, checked bool) {
		fl := uintptr(0)
		if checked {
			fl = 8
		}
		pAppendMenu.Call(m, fl, id, uintptr(unsafe.Pointer(u16(text))))
	}
	add(1, "Settings", false)
	add(2, "Show / hide the pill", a.eng.Hidden)
	add(3, "Do not disturb", a.cfg.B("dnd"))
	timerTxt := fmt.Sprintf("Start %d min timer", int(a.cfg.F("timerdefault")))
	if a.eng.timerOn {
		timerTxt = "Stop timer"
	}
	add(4, timerTxt, false)
	swTxt := "Start stopwatch"
	if a.eng.swOn {
		swTxt = "Stop stopwatch"
	}
	add(5, swTxt, false)
	pAppendMenu.Call(m, 0x800, 0, 0)
	add(9, "Quit", false)
	var pt POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForeground.Call(a.hwnd)
	id, _, _ := pTrackPopupMenu.Call(m, 0x100|0x80|2|0x20, uintptr(pt.X), uintptr(pt.Y), 0, a.hwnd, 0)
	pPostMessage.Call(a.hwnd, 0, 0, 0)
	pDestroyMenu.Call(m)
	now := time.Now()
	switch id {
	case 1:
		a.openSettings()
	case 2:
		a.eng.Hidden = !a.eng.Hidden
	case 3:
		a.eng.Command(Cmd{Name: "dnd"}, a.cfg, now)
	case 4:
		if a.eng.timerOn {
			a.eng.Command(Cmd{Name: "timerstop"}, a.cfg, now)
		} else {
			a.eng.Command(Cmd{Name: "timer"}, a.cfg, now)
		}
	case 5:
		if a.eng.swOn {
			a.eng.Command(Cmd{Name: "sw", Arg: "stop"}, a.cfg, now)
		} else {
			a.eng.Command(Cmd{Name: "sw", Arg: "start"}, a.cfg, now)
		}
	case 9:
		a.removeTray()
		pPostQuitMessage.Call(0)
	}
}

func (a *App) openSettings() {
	if a.srv.EnsureRunning() != nil || os.Getenv("NOWBAR_NOBROWSER") != "" {
		return
	}
	url := a.srv.URL()
	pf := []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LOCALAPPDATA")}
	for _, base := range pf {
		if base == "" {
			continue
		}
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			p := filepath.Join(base, rel)
			if _, err := os.Stat(p); err == nil {
				if exec.Command(p, "--app="+url, "--window-size=1060,820").Start() == nil {
					return
				}
			}
		}
	}
	shellOpen(url)
}

// ---------- actions ----------

func (a *App) action(name string, now time.Time) {
	switch name {
	case "expand":
		c := Content{Kind: "info", Progress: -1, Accent: "accent"}
		in := a.in
		if in.BattKnown {
			c.Icon = "battery"
			c.Level = float64(in.Batt) / 100
			c.Title = fmt.Sprintf("%d%%", in.Batt)
			if in.AC {
				c.Accent = "good"
			}
		} else {
			c.Icon = "cpu"
		}
		c.Sub = fmt.Sprintf("CPU %d%%  RAM %d%%", int(in.CPU), int(in.RAM))
		if in.Weather.OK {
			t := in.Weather.Temp
			if a.cfg.S("units") == "F" {
				t = t*9/5 + 32
			}
			c.Right = fmt.Sprintf("%d°", int(math.Round(t)))
			c.RIcon = in.Weather.Icon
		}
		a.eng.pushT("info", c, 4, 58, now)
	case "settings":
		a.openSettings()
	case "playpause":
		keyTap(0xB3)
	case "next":
		keyTap(0xB0)
	case "prev":
		keyTap(0xB1)
	case "mute":
		keyTap(0xAD)
	case "hide":
		a.eng.Hidden = !a.eng.Hidden
	case "dismiss":
		a.eng.Command(Cmd{Name: "dismiss"}, a.cfg, now)
	case "lock":
		pLockWorkStation.Call()
	case "screenshot":
		keyTap(0x5B, 0x10, 'S')
	case "taskmgr":
		shellOpen("taskmgr.exe")
	case "timer":
		if a.eng.timerOn {
			a.eng.Command(Cmd{Name: "timerstop"}, a.cfg, now)
		} else {
			a.eng.Command(Cmd{Name: "timer"}, a.cfg, now)
		}
	case "run":
		if c := strings.TrimSpace(a.cfg.S("runcmd")); c != "" {
			shellOpen(c)
		}
	}
}

func (a *App) click(kind string, lp uintptr) {
	x, y := float64(int16(lp&0xFFFF)), float64(int16((lp>>16)&0xFFFF))
	for _, h := range a.hits {
		if x >= h.X0 && x <= h.X1 && y >= h.Y0 && y <= h.Y1 {
			switch h.Name {
			case "prev":
				keyTap(0xB1)
			case "next":
				keyTap(0xB0)
			case "play":
				keyTap(0xB3)
			}
			return
		}
	}
	a.action(a.cfg.S(kind), time.Now())
}

func wndProc(hwnd, msg, wp, lp uintptr) (ret uintptr) {
	defer func() {
		if r := recover(); r != nil {
			logErr(r)
			ret = 0
		}
	}()
	a := app
	if a == nil {
		r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
		return r
	}
	switch uint32(msg) {
	case wmTimer:
		a.tick()
		return 0
	case wmMouseAct:
		return 3
	case wmMouseMove:
		if !a.tracking {
			tm := TRACKMOUSE{Size: uint32(unsafe.Sizeof(TRACKMOUSE{})), Flags: 2, Hwnd: hwnd}
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tm)))
			a.tracking = true
		}
		a.hover = true
		return 0
	case wmMouseLeave:
		a.hover, a.tracking = false, false
		return 0
	case wmLUp:
		a.click("lclick", lp)
		return 0
	case wmLDbl:
		a.action(a.cfg.S("dclick"), time.Now())
		return 0
	case wmRUp:
		a.click("rclick", lp)
		return 0
	case wmMUp:
		a.click("mclick", lp)
		return 0
	case wmWheel:
		if a.cfg.B("volscroll") {
			d := int16(wp >> 16)
			n := int(a.cfg.F("volnotch"))
			for i := 0; i < n; i++ {
				if d > 0 {
					keyTap(0xAF)
				} else {
					keyTap(0xAE)
				}
			}
		}
		return 0
	case wmHotkey:
		a.eng.Hidden = !a.eng.Hidden
		return 0
	case wmTray:
		switch lp & 0xFFFF {
		case wmLUp:
			a.openSettings()
		case wmRUp:
			a.trayMenu()
		}
		return 0
	case wmOpenSet:
		a.openSettings()
		return 0
	case wmDestroy:
		a.removeTray()
		pPostQuitMessage.Call(0)
		return 0
	}
	if a.taskbarMsg != 0 && uint32(msg) == a.taskbarMsg {
		a.addTray()
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

// ---------- hotkey / config apply ----------

func (a *App) applyCfg() {
	cfg := a.cfg
	// autostart
	want := 0
	if cfg.B("autostart") {
		want = 1
	}
	if want != a.autoSet {
		setAutostart(want == 1)
		a.autoSet = want
	}
	// hotkey
	hk := cfg.S("hotkey")
	if hk != a.hotkeyCur {
		pUnregisterHotKey.Call(a.hwnd, 1)
		if hk != "none" && hk != "" {
			mods := uintptr(0x4000)
			var vk uintptr
			for _, p := range strings.Split(hk, "+") {
				switch p {
				case "Ctrl":
					mods |= 2
				case "Alt":
					mods |= 1
				case "Shift":
					mods |= 4
				case "Win":
					mods |= 8
				case "Space":
					vk = 0x20
				default:
					if len(p) == 1 {
						vk = uintptr(p[0])
					}
				}
			}
			if vk != 0 {
				pRegisterHotKey.Call(a.hwnd, 1, mods, vk)
			}
		}
		a.hotkeyCur = hk
	}
	// click-through
	ct := cfg.B("clickthru")
	if ct != a.clickthru {
		ex, _, _ := pGetWindowLongPtr.Call(a.hwnd, ^uintptr(19)) // GWL_EXSTYLE = -20
		if ct {
			ex |= 0x20
		} else {
			ex &^= 0x20
		}
		pSetWindowLongPtr.Call(a.hwnd, ^uintptr(19), ex)
		a.clickthru = ct
	}
}

// ---------- tick ----------

func (a *App) sample(now time.Time) Inputs {
	in := a.in
	in.Now = now
	cfg := a.cfg
	if now.Sub(a.tVol) > 80*time.Millisecond {
		a.tVol = now
		v, m, ok := a.vol.Read(now.Unix())
		in.Vol, in.Muted, in.VolKnown = v, m, ok
	}
	if now.Sub(a.tPower) > 2*time.Second {
		a.tPower = now
		in.BattKnown, in.Batt, in.AC, in.BattSecs = readPower()
		in.Caps, in.Num = keyOn(0x14), keyOn(0x90)
	}
	if now.Sub(a.tPriv) > 2*time.Second {
		a.tPriv = now
		in.Mic = cfg.B("mic") && privacyInUse("microphone")
		in.Cam = cfg.B("cam") && privacyInUse("webcam")
	}
	if now.Sub(a.tMedia) > 2*time.Second {
		a.tMedia = now
		if cfg.B("media") {
			var apps []string
			for _, p := range strings.Split(cfg.S("mediaapps"), ",") {
				apps = append(apps, strings.ToLower(strings.TrimSpace(p)))
			}
			in.MediaActive, in.MediaPlaying, in.MediaTitle, in.MediaArtist = a.media.Scan(apps)
		} else {
			in.MediaActive, in.MediaPlaying = false, false
		}
	}
	if now.Sub(a.tStat) > 3*time.Second {
		a.tStat = now
		if cfg.B("cpu") || cfg.B("ram") || cfg.S("idlemode") == "stats" {
			in.CPU = a.cpu.Read()
			in.RAM = readRAM()
		}
	}
	if now.Sub(a.tFS) > 600*time.Millisecond {
		a.tFS = now
		a.fs = cfg.B("fshide") && fullscreenFG(a.hwnd)
		a.hideApp = false
		if h := strings.ToLower(strings.TrimSpace(cfg.S("hideapps"))); h != "" {
			fg := fgProcess()
			for _, p := range strings.Split(h, ",") {
				if strings.TrimSpace(p) == fg && fg != "" {
					a.hideApp = true
				}
			}
		}
	}
	a.wf.Poke(cfg, now)
	in.Weather = a.wf.Get()
	return in
}

func ease(style string, p, over float64) float64 {
	p = clamp(p, 0, 1)
	switch style {
	case "linear":
		return p
	case "snappy":
		if p >= 1 {
			return 1
		}
		return 1 - math.Pow(2, -10*p)
	case "bounce":
		c1 := 1.70158 * over / 12
		q := p - 1
		return 1 + (c1+1)*q*q*q + c1*q*q
	}
	if p < 0.5 {
		return 4 * p * p * p
	}
	return 1 - math.Pow(-2*p+2, 3)/2
}

func logErr(v interface{}) {
	dir, _ := os.UserConfigDir()
	f, err := os.OpenFile(filepath.Join(dir, "NowBarPlus", "error.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		fmt.Fprintf(f, "%s %v\n", time.Now().Format(time.RFC3339), v)
		f.Close()
	}
}

func (a *App) tick() {
	defer func() {
		if r := recover(); r != nil {
			logErr(r)
			a.lastDraw = ""
		}
	}()
	now := time.Now()
	cfg := a.cfg
	for {
		select {
		case c := <-a.srv.cmds:
			a.eng.Command(c, cfg, now)
			continue
		default:
		}
		break
	}
	cfgChanged := false
	if v := cfg.Ver.Load(); v != a.cfgVer {
		a.cfgVer = v
		a.applyCfg()
		cfgChanged = true
	}
	in := a.sample(now)
	a.in = in
	a.eng.Update(in, cfg)
	if a.eng.Beep {
		a.eng.Beep = false
		go func() {
			for i := 0; i < 3; i++ {
				pBeep.Call(880, 180)
				time.Sleep(120 * time.Millisecond)
			}
		}()
	}
	cont := a.eng.Current(in, cfg)
	hide := a.eng.Hidden || cont.Hidden || a.fs || a.hideApp
	if hide {
		if a.visible {
			pShowWindow.Call(a.hwnd, 0)
			a.visible = false
		}
		a.setInterval(250)
		return
	}
	s := a.dpi * cfg.F("scale") / 100
	h := cfg.F("height") * s
	w := a.rend.Measure(cont, s)
	// identity decides whether we play the grow + fade transition
	id := cont.Kind + "|" + cont.Icon
	switch cont.Kind {
	case "media", "charging", "low", "caps", "num", "cpu", "ram", "full", "break", "info":
		id += "|" + cont.Title
	}
	dt := now.Sub(a.lastTick).Seconds()
	a.lastTick = now
	animMs := cfg.F("animms")
	if !a.hasContent {
		a.curW, a.fromW, a.toW = w, w, w
		a.curID, a.idStart, a.animStart = id, now.Add(-time.Hour), now.Add(-time.Hour)
		a.hasContent = true
	}
	if id != a.curID {
		a.curID = id
		a.idStart = now
		a.fromW, a.toW, a.animStart = a.curW, w, now
	} else if math.Abs(w-a.toW) > 0.5 {
		a.fromW, a.toW, a.animStart = a.curW, w, now
	}
	p := 1.0
	if animMs > 0 {
		p = now.Sub(a.animStart).Seconds() * 1000 / animMs
	}
	animating := p < 1
	a.curW = a.fromW + (a.toW-a.fromW)*ease(cfg.S("easing"), p, cfg.F("overshoot"))
	if a.curW < 4 {
		a.curW = 4
	}
	alpha := 1.0
	if fm := cfg.F("fadems"); fm > 0 {
		alpha = clamp(now.Sub(a.idStart).Seconds()*1000/fm, 0, 1)
		if alpha < 1 {
			animating = true
		}
	}
	// hover
	target := 0.0
	if a.hover && cfg.B("hover") && !cfg.B("clickthru") {
		target = 1
	}
	if a.hoverAmt != target {
		step := dt / 0.15
		if a.hoverAmt < target {
			a.hoverAmt = math.Min(target, a.hoverAmt+step)
		} else {
			a.hoverAmt = math.Max(target, a.hoverAmt-step)
		}
		animating = true
	}
	dim := 1.0
	if cont.Kind == "idle" {
		dim = cfg.F("idleop") / 100
	}
	cw, ch, margin := a.rend.CanvasSize(s)
	mons := pickMonitor(int(cfg.F("monitor")))
	var px, py int
	offx, offy := cfg.F("offx")*s, cfg.F("offy")*s
	switch cfg.S("anchor") {
	case "top-left", "bottom-left":
		px = int(float64(mons.Left) + offx - margin)
	case "top-right", "bottom-right":
		px = int(float64(mons.Right) - float64(cw) - offx + margin)
	default:
		px = int(float64(mons.Left+mons.Right)/2 - float64(cw)/2 + offx)
	}
	if strings.HasPrefix(cfg.S("anchor"), "bottom") {
		py = int(float64(mons.Bottom) - float64(ch) - offy + margin)
	} else {
		py = int(float64(mons.Top) + offy - margin)
	}
	key := fmt.Sprintf("%s|%s|%s|%s|%s|%.3f|%.1f|%.2f|%.2f|%.2f|%d|%d|%d|%d|%d|%v|%v", cont.Title, cont.Sub, cont.Right, cont.Icon, cont.RIcon, cont.Progress, a.curW, a.hoverAmt, alpha, dim, px, py, cw, ch, a.cfgVer, cont.Level, cont.Playing)
	if key != a.lastDraw || cfgChanged {
		a.lastDraw = key
		img, hits := a.rend.Draw(cw, ch, margin, DrawState{C: cont, W: a.curW, H: h, Hover: a.hoverAmt, TextAlpha: alpha, Scale: s, Dim: dim})
		a.hits = hits
		a.present(img, cw, ch, px, py)
	}
	if !a.visible {
		pShowWindow.Call(a.hwnd, 4)
		a.visible = true
	}
	if cfg.B("topmost") && now.Sub(a.tTop) > 3*time.Second {
		a.tTop = now
		pSetWindowPos.Call(a.hwnd, ^uintptr(0), 0, 0, 0, 0, 0x13)
	}
	if animating {
		a.setInterval(16)
	} else {
		a.setInterval(100)
	}
}

func (a *App) setInterval(ms uint32) {
	if a.interval != ms {
		pSetTimer.Call(a.hwnd, 1, uintptr(ms), 0)
		a.interval = ms
	}
}

func (a *App) present(img *image.RGBA, cw, ch, px, py int) {
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	if a.dc == 0 {
		a.dc, _, _ = pCreateCompatibleDC.Call(screen)
	}
	if a.dibW != cw || a.dibH != ch || a.bits == nil {
		if a.dib != 0 {
			pDeleteObject.Call(a.dib)
		}
		bmi := BITMAPINFOHEADER{Size: 40, Width: int32(cw), Height: -int32(ch), Planes: 1, Bits: 32}
		var bits unsafe.Pointer
		hb, _, _ := pCreateDIBSection.Call(a.dc, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		a.dib, a.bits, a.dibW, a.dibH = hb, bits, cw, ch
		pSelectObject.Call(a.dc, a.dib)
	}
	if a.bits == nil {
		return
	}
	dst := unsafe.Slice((*byte)(a.bits), cw*ch*4)
	src := img.Pix
	for i := 0; i+3 < len(src) && i+3 < len(dst); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
	}
	pt := POINT{int32(px), int32(py)}
	sz := SIZE{int32(cw), int32(ch)}
	src0 := POINT{}
	bl := BLEND{Op: 0, Alpha: 255, Format: 1}
	pUpdateLayered.Call(a.hwnd, screen, uintptr(unsafe.Pointer(&pt)), uintptr(unsafe.Pointer(&sz)), a.dc, uintptr(unsafe.Pointer(&src0)), 0, uintptr(unsafe.Pointer(&bl)), 2)
}
