//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	pRegisterClassEx    = user32.NewProc("RegisterClassExW")
	pCreateWindowEx     = user32.NewProc("CreateWindowExW")
	pDefWindowProc      = user32.NewProc("DefWindowProcW")
	pGetMessage         = user32.NewProc("GetMessageW")
	pTranslateMessage   = user32.NewProc("TranslateMessage")
	pDispatchMessage    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage    = user32.NewProc("PostQuitMessage")
	pSetTimer           = user32.NewProc("SetTimer")
	pKillTimer          = user32.NewProc("KillTimer")
	pShowWindow         = user32.NewProc("ShowWindow")
	pUpdateLayered      = user32.NewProc("UpdateLayeredWindow")
	pGetDC              = user32.NewProc("GetDC")
	pReleaseDC          = user32.NewProc("ReleaseDC")
	pSetProcessDPIAw    = user32.NewProc("SetProcessDPIAware")
	pGetDpiForSystem    = user32.NewProc("GetDpiForSystem")
	pLoadCursor         = user32.NewProc("LoadCursorW")
	pTrackMouseEvent    = user32.NewProc("TrackMouseEvent")
	pSetWindowPos       = user32.NewProc("SetWindowPos")
	pGetWindowLongPtr   = user32.NewProc("GetWindowLongPtrW")
	pSetWindowLongPtr   = user32.NewProc("SetWindowLongPtrW")
	pFindWindow         = user32.NewProc("FindWindowW")
	pPostMessage        = user32.NewProc("PostMessageW")
	pRegisterWinMsg     = user32.NewProc("RegisterWindowMessageW")
	pCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	pAppendMenu         = user32.NewProc("AppendMenuW")
	pTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	pDestroyMenu        = user32.NewProc("DestroyMenu")
	pGetCursorPos       = user32.NewProc("GetCursorPos")
	pSetForeground      = user32.NewProc("SetForegroundWindow")
	pKeybdEvent         = user32.NewProc("keybd_event")
	pGetKeyState        = user32.NewProc("GetKeyState")
	pRegisterHotKey     = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	pGetForeground      = user32.NewProc("GetForegroundWindow")
	pGetWindowRect      = user32.NewProc("GetWindowRect")
	pGetClassName       = user32.NewProc("GetClassNameW")
	pMonitorFromWindow  = user32.NewProc("MonitorFromWindow")
	pMonitorFromPoint   = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfo     = user32.NewProc("GetMonitorInfoW")
	pEnumDisplayMon     = user32.NewProc("EnumDisplayMonitors")
	pEnumWindows        = user32.NewProc("EnumWindows")
	pIsWindowVisible    = user32.NewProc("IsWindowVisible")
	pGetWindowText      = user32.NewProc("GetWindowTextW")
	pGetWindowThreadPI  = user32.NewProc("GetWindowThreadProcessId")
	pCreateIconIndirect = user32.NewProc("CreateIconIndirect")
	pLockWorkStation    = user32.NewProc("LockWorkStation")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pCreateBitmap       = gdi32.NewProc("CreateBitmap")

	pShellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
	pShellExecute    = shell32.NewProc("ShellExecuteW")

	pCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")

	pGetSystemPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
	pGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	pGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	pGetModuleHandle      = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex          = kernel32.NewProc("CreateMutexW")
	pBeep                 = kernel32.NewProc("Beep")
	pSetWorkingSetSize    = kernel32.NewProc("SetProcessWorkingSetSize")
)

type POINT struct{ X, Y int32 }
type SIZE struct{ CX, CY int32 }
type RECT struct{ Left, Top, Right, Bottom int32 }
type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}
type WNDCLASSEX struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}
type BLEND struct{ Op, Flags, Alpha, Format byte }
type BITMAPINFOHEADER struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	SizeImage     uint32
	XPels, YPels  int32
	ClrUsed       uint32
	ClrImportant  uint32
}
type MONITORINFO struct {
	Size    uint32
	Monitor RECT
	Work    RECT
	Flags   uint32
}
type NOTIFYICONDATA struct {
	Size            uint32
	Hwnd            uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        windows.GUID
	BalloonIcon     uintptr
}
type ICONINFO struct {
	IsIcon int32
	XHot   uint32
	YHot   uint32
	Mask   uintptr
	Color  uintptr
}
type TRACKMOUSE struct {
	Size  uint32
	Flags uint32
	Hwnd  uintptr
	Hover uint32
}
type POWERSTATUS struct {
	AC, Flag, Percent, Sys byte
	LifeTime, FullLife     uint32
}
type MEMSTATUS struct {
	Length, Load                                                         uint32
	TotalPhys, AvailPhys, TotalPage, AvailPage, TotalV, AvailV, AvailExt uint64
}

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// ---------- COM volume ----------

var (
	clsidEnum = windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidEnum   = windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidEPV    = windows.GUID{Data1: 0x5CDF2C82, Data2: 0x841E, Data3: 0x4546, Data4: [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
)

func vcall(obj uintptr, idx int, args ...uintptr) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vt + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

type Volume struct {
	epv  uintptr
	last int64
}

func (v *Volume) release() {
	if v.epv != 0 {
		vcall(v.epv, 2)
		v.epv = 0
	}
}

func (v *Volume) acquire() bool {
	var en, dev, epv uintptr
	hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidEnum)), 0, 23, uintptr(unsafe.Pointer(&iidEnum)), uintptr(unsafe.Pointer(&en)))
	if hr != 0 || en == 0 {
		return false
	}
	defer vcall(en, 2)
	if vcall(en, 4, 0, 1, uintptr(unsafe.Pointer(&dev))) != 0 || dev == 0 {
		return false
	}
	defer vcall(dev, 2)
	if vcall(dev, 3, uintptr(unsafe.Pointer(&iidEPV)), 23, 0, uintptr(unsafe.Pointer(&epv))) != 0 || epv == 0 {
		return false
	}
	v.epv = epv
	return true
}

// Read returns volume 0..100 and mute.
func (v *Volume) Read(nowUnix int64) (float64, bool, bool) {
	if v.epv != 0 && nowUnix-v.last > 15 {
		v.release() // re-acquire periodically so a changed default device is followed
	}
	if v.epv == 0 {
		if nowUnix-v.last < 2 && v.last != 0 {
			return 0, false, false
		}
		v.last = nowUnix
		if !v.acquire() {
			return 0, false, false
		}
	}
	var f float32
	var m int32
	if vcall(v.epv, 9, uintptr(unsafe.Pointer(&f))) != 0 {
		v.release()
		return 0, false, false
	}
	vcall(v.epv, 15, uintptr(unsafe.Pointer(&m)))
	return float64(f) * 100, m != 0, true
}

// ---------- simple sensors ----------

func readPower() (known bool, pct int, ac bool, secs int) {
	var p POWERSTATUS
	r, _, _ := pGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&p)))
	if r == 0 || p.Percent > 100 || p.Flag == 128 {
		return false, 0, false, 0
	}
	s := 0
	if p.LifeTime != 0xFFFFFFFF {
		s = int(p.LifeTime)
	}
	return true, int(p.Percent), p.AC == 1, s
}

type cpuSampler struct{ idle, total uint64 }

func (c *cpuSampler) Read() float64 {
	var i, k, u [2]uint32
	r, _, _ := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	if r == 0 {
		return 0
	}
	idle := uint64(i[0]) | uint64(i[1])<<32
	tot := (uint64(k[0]) | uint64(k[1])<<32) + (uint64(u[0]) | uint64(u[1])<<32)
	first := c.total == 0
	di, dt := idle-c.idle, tot-c.total
	c.idle, c.total = idle, tot
	if first || dt == 0 {
		return 0
	}
	return (1 - float64(di)/float64(dt)) * 100
}

func readRAM() float64 {
	m := MEMSTATUS{}
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0
	}
	return float64(m.Load)
}

func keyOn(vk uintptr) bool {
	r, _, _ := pGetKeyState.Call(vk)
	return r&1 == 1
}

const consent = `Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\`

func inUse(k registry.Key) bool {
	st, _, e1 := k.GetIntegerValue("LastUsedTimeStart")
	sp, _, e2 := k.GetIntegerValue("LastUsedTimeStop")
	return e1 == nil && e2 == nil && st > 0 && sp == 0
}

func privacyInUse(kind string) bool {
	root, err := registry.OpenKey(registry.CURRENT_USER, consent+kind, registry.READ)
	if err != nil {
		return false
	}
	defer root.Close()
	scan := func(parent registry.Key) bool {
		names, _ := parent.ReadSubKeyNames(-1)
		for _, n := range names {
			if n == "NonPackaged" {
				continue
			}
			sk, err := registry.OpenKey(parent, n, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			u := inUse(sk)
			sk.Close()
			if u {
				return true
			}
		}
		return false
	}
	if scan(root) {
		return true
	}
	np, err := registry.OpenKey(root, "NonPackaged", registry.READ)
	if err != nil {
		return false
	}
	defer np.Close()
	return scan(np)
}

// ---------- windows helpers ----------

func procName(pid uint32) string {
	h, err := windows.OpenProcess(0x1000, false, pid) // QUERY_LIMITED_INFORMATION
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var buf [520]uint16
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:n])))
}

func fgProcess() string {
	hw, _, _ := pGetForeground.Call()
	if hw == 0 {
		return ""
	}
	var pid uint32
	pGetWindowThreadPI.Call(hw, uintptr(unsafe.Pointer(&pid)))
	return procName(pid)
}

func fullscreenFG(self uintptr) bool {
	hw, _, _ := pGetForeground.Call()
	if hw == 0 || hw == self {
		return false
	}
	var cls [64]uint16
	pGetClassName.Call(hw, uintptr(unsafe.Pointer(&cls[0])), 64)
	switch windows.UTF16ToString(cls[:]) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "NowBarPlusWnd":
		return false
	}
	var r RECT
	pGetWindowRect.Call(hw, uintptr(unsafe.Pointer(&r)))
	mon, _, _ := pMonitorFromWindow.Call(hw, 2)
	mi := MONITORINFO{Size: uint32(unsafe.Sizeof(MONITORINFO{}))}
	if ok, _, _ := pGetMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return false
	}
	m := mi.Monitor
	return r.Left <= m.Left && r.Top <= m.Top && r.Right >= m.Right && r.Bottom >= m.Bottom
}

type wnd struct {
	pid   uint32
	title string
}

var enumBuf []wnd
var enumCB = syscall.NewCallback(func(hwnd, lp uintptr) uintptr {
	if v, _, _ := pIsWindowVisible.Call(hwnd); v == 0 {
		return 1
	}
	var t [256]uint16
	n, _, _ := pGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&t[0])), 256)
	if n == 0 {
		return 1
	}
	var pid uint32
	pGetWindowThreadPI.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	enumBuf = append(enumBuf, wnd{pid, windows.UTF16ToString(t[:n])})
	return 1
})

type mediaScan struct{ names map[uint32]string }

func (m *mediaScan) Scan(apps []string) (active, playing bool, title, artist string) {
	enumBuf = enumBuf[:0]
	pEnumWindows.Call(enumCB, 0)
	if m.names == nil {
		m.names = map[uint32]string{}
	}
	for _, w := range enumBuf {
		pn, ok := m.names[w.pid]
		if !ok {
			pn = procName(w.pid)
			if len(m.names) > 400 {
				m.names = map[uint32]string{}
			}
			m.names[w.pid] = pn
		}
		match := false
		for _, a := range apps {
			if a != "" && pn == a {
				match = true
			}
		}
		if !match {
			continue
		}
		active = true
		t := w.title
		if pn == "spotify.exe" {
			lt := strings.ToLower(t)
			if lt == "spotify" || strings.HasPrefix(lt, "spotify ") {
				continue
			}
		}
		playing = true
		if i := strings.Index(t, " - "); i > 0 {
			artist, title = t[:i], t[i+3:]
		} else {
			title = t
		}
		return
	}
	return
}

func monitors() []RECT {
	var out []RECT
	cb := syscall.NewCallback(func(h, hdc, rc, lp uintptr) uintptr {
		mi := MONITORINFO{Size: uint32(unsafe.Sizeof(MONITORINFO{}))}
		pGetMonitorInfo.Call(h, uintptr(unsafe.Pointer(&mi)))
		out = append(out, mi.Monitor)
		return 1
	})
	pEnumDisplayMon.Call(0, 0, cb, 0)
	return out
}

func primaryMonitor() RECT {
	h, _, _ := pMonitorFromPoint.Call(0, 0, 1)
	mi := MONITORINFO{Size: uint32(unsafe.Sizeof(MONITORINFO{}))}
	pGetMonitorInfo.Call(h, uintptr(unsafe.Pointer(&mi)))
	if mi.Monitor.Right == 0 {
		return RECT{0, 0, 1920, 1080}
	}
	return mi.Monitor
}

func pickMonitor(idx int) RECT {
	if idx <= 0 {
		return primaryMonitor()
	}
	ms := monitors()
	if idx-1 < len(ms) {
		return ms[idx-1]
	}
	return primaryMonitor()
}

func keyTap(vks ...byte) {
	for _, k := range vks {
		pKeybdEvent.Call(uintptr(k), 0, 0, 0)
	}
	for i := len(vks) - 1; i >= 0; i-- {
		pKeybdEvent.Call(uintptr(vks[i]), 0, 2, 0)
	}
}

func shellOpen(target string) {
	pShellExecute.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(target))), 0, 0, 1)
}

func listFonts() []string {
	dir := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	es, _ := os.ReadDir(dir)
	var out []string
	for _, e := range es {
		if strings.HasSuffix(strings.ToLower(e.Name()), ".ttf") {
			out = append(out, e.Name())
		}
	}
	return out
}

func loadFont(name string) []byte {
	b, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "Fonts", filepath.Base(name)))
	if err != nil {
		return nil
	}
	return b
}

func setAutostart(on bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if on {
		exe, _ := os.Executable()
		k.SetStringValue("NowBarPlus", `"`+exe+`"`)
	} else {
		k.DeleteValue("NowBarPlus")
	}
}
