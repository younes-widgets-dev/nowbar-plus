package main

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

type Opt struct {
	Key     string      `json:"key"`
	Label   string      `json:"label"`
	Section string      `json:"section"`
	Type    string      `json:"type"` // bool, num, color, select, text, font
	Def     interface{} `json:"def"`
	Min     float64     `json:"min,omitempty"`
	Max     float64     `json:"max,omitempty"`
	Step    float64     `json:"step,omitempty"`
	Choices []string    `json:"choices,omitempty"`
	Hint    string      `json:"hint,omitempty"`
}

var schema []Opt
var schemaIdx = map[string]*Opt{}
var curSec string

func sec(s string) { curSec = s }
func add(o Opt) {
	o.Section = curSec
	schema = append(schema, o)
}
func sB(k, l string, d bool) { add(Opt{Key: k, Label: l, Type: "bool", Def: d}) }
func sN(k, l string, d, mn, mx, st float64) {
	add(Opt{Key: k, Label: l, Type: "num", Def: d, Min: mn, Max: mx, Step: st})
}
func sC(k, l, d string) { add(Opt{Key: k, Label: l, Type: "color", Def: d}) }
func sS(k, l, d string, ch ...string) {
	add(Opt{Key: k, Label: l, Type: "select", Def: d, Choices: ch})
}
func sT(k, l, d, hint string) { add(Opt{Key: k, Label: l, Type: "text", Def: d, Hint: hint}) }

var actionChoices = []string{"none", "expand", "settings", "playpause", "next", "prev", "mute", "hide", "dismiss", "lock", "screenshot", "taskmgr", "timer", "run"}

func init() {
	sec("Position")
	sN("monitor", "Monitor (0 = primary, 1,2... = others)", 0, 0, 8, 1)
	sS("anchor", "Anchor", "top-center", "top-center", "top-left", "top-right", "bottom-center", "bottom-left", "bottom-right")
	sN("offx", "Horizontal offset (px)", 0, -2000, 2000, 1)
	sN("offy", "Distance from screen edge (px)", 10, -100, 1500, 1)
	sN("scale", "Overall size (%)", 100, 50, 250, 1)
	sB("topmost", "Always on top of other windows", true)

	sec("Size & shape")
	sN("height", "Pill height (px)", 36, 22, 100, 1)
	sN("minw", "Minimum width (px)", 120, 30, 600, 1)
	sN("maxw", "Maximum width (px)", 520, 150, 1200, 10)
	sN("padx", "Side padding (px)", 14, 2, 50, 1)
	sN("gap", "Gap between items (px)", 9, 0, 30, 1)
	sN("radius", "Roundness (100 = full pill, 0 = square)", 100, 0, 100, 1)
	sN("icon", "Icon size (px)", 18, 8, 50, 1)
	sN("bar", "Progress bar length (px)", 90, 30, 300, 5)
	sN("barh", "Progress bar thickness (px)", 5, 2, 16, 1)

	sec("Colors")
	sC("bg", "Background", "#000000")
	sN("bgalpha", "Background opacity (%)", 92, 5, 100, 1)
	sB("grad", "Use gradient background", false)
	sC("bg2", "Gradient second color", "#2a2a3d")
	sB("border", "Show border", true)
	sC("bordercol", "Border color", "#ffffff")
	sN("borderw", "Border thickness (px)", 1, 0, 8, 0.5)
	sN("borderalpha", "Border opacity (%)", 14, 0, 100, 1)
	sB("shadow", "Show shadow / glow", true)
	sC("shadowcol", "Shadow color", "#000000")
	sN("shadowsize", "Shadow size (px)", 14, 0, 40, 1)
	sN("shadowalpha", "Shadow strength (%)", 45, 0, 100, 1)
	sC("text", "Main text", "#ffffff")
	sC("text2", "Secondary text", "#b4b4c0")
	sC("accent", "Accent", "#3aa0ff")
	sC("good", "Good / charging", "#34d058")
	sC("warn", "Warning", "#ffb020")
	sC("bad", "Alert / recording", "#ff4d4f")

	sec("Text")
	add(Opt{Key: "font", Label: "Font (installed .ttf)", Type: "font", Def: "segoeui.ttf"})
	sN("fontsize", "Main text size", 13, 8, 32, 0.5)
	sN("fontsize2", "Small text size", 11, 7, 28, 0.5)
	sB("upper", "UPPERCASE secondary text", false)

	sec("Animation")
	sN("animms", "Expand / shrink time (ms, 0 = instant)", 380, 0, 1500, 10)
	sS("easing", "Motion style", "smooth", "smooth", "bounce", "snappy", "linear")
	sN("overshoot", "Bounce amount", 12, 0, 40, 1)
	sN("fadems", "Text fade time (ms)", 180, 0, 800, 10)
	sB("hover", "Grow slightly when mouse is over it", true)
	sN("hoverscale", "Hover size (%)", 108, 100, 160, 1)
	sN("idleop", "Opacity when idle (%)", 100, 10, 100, 1)

	sec("Idle pill (clock & weather)")
	sS("idlemode", "What to show when nothing is happening", "clock", "clock", "date", "stats", "dot", "hidden")
	sB("seconds", "Show seconds", false)
	sB("h24", "24-hour clock", false)
	sS("dateformat", "Date format", "ddd d MMM", "ddd d MMM", "d MMM", "ddd", "dd/MM", "none")
	sB("weather", "Show weather", true)
	sT("city", "Weather city", "Mansoura", "City name in English")
	sS("units", "Temperature unit", "C", "C", "F")
	sN("wrefresh", "Weather refresh (minutes)", 30, 10, 180, 5)

	sec("Volume")
	sB("vol", "Show when volume changes", true)
	sN("voldur", "Show for (seconds)", 1.5, 0.5, 10, 0.5)
	sB("volbar", "Show volume bar", true)
	sB("volscroll", "Mouse wheel over pill changes volume", true)
	sN("volnotch", "Wheel steps per notch", 1, 1, 5, 1)

	sec("Battery & charging")
	sB("chg", "Show when charger is plugged / unplugged", true)
	sN("chgdur", "Show for (seconds)", 3, 1, 15, 0.5)
	sB("chgtime", "Show time remaining if known", true)
	sB("full", "Notify when fully charged", true)
	sB("low", "Warn on low battery", true)
	sN("lowth", "Low battery level (%)", 15, 5, 50, 1)
	sN("lowdur", "Low battery warning time (seconds)", 4, 1, 15, 0.5)
	sN("lowrepeat", "Repeat warning every (min, 0 = once)", 5, 0, 60, 1)

	sec("Mic & camera")
	sB("mic", "Show when a program uses the microphone", true)
	sB("cam", "Show when a program uses the camera", true)

	sec("Media")
	sB("media", "Show current song", true)
	sT("mediaapps", "Apps to read the song from", "Spotify.exe", "Comma separated process names, e.g. Spotify.exe,Music.UI.exe")
	sN("mediadur", "Show on song change for (seconds)", 5, 1, 20, 0.5)
	sB("mediapersist", "Keep it in the pill while playing", false)
	sB("mediactrl", "Show previous / play / next buttons", true)
	sN("mediamax", "Max title length (characters)", 32, 10, 80, 1)

	sec("Timer & stopwatch")
	sB("timer", "Enable timer", true)
	sN("timerdefault", "Default timer (minutes)", 10, 1, 180, 1)
	sB("timerbeep", "Beep when time is up", true)
	sN("timerend", "Time's-up message for (seconds)", 8, 2, 60, 1)

	sec("Keys")
	sB("caps", "Show Caps Lock on/off", true)
	sB("num", "Show Num Lock on/off", false)
	sN("keydur", "Show for (seconds)", 1.5, 0.5, 6, 0.5)

	sec("System load")
	sB("cpu", "Warn when CPU is high", false)
	sN("cputh", "CPU level (%)", 90, 40, 100, 1)
	sB("ram", "Warn when RAM is high", false)
	sN("ramth", "RAM level (%)", 90, 40, 100, 1)
	sN("statdur", "Show for (seconds)", 4, 1, 15, 0.5)

	sec("Break reminder")
	sB("breakremind", "Remind me to take a break", false)
	sN("breakmins", "Every (minutes)", 45, 10, 240, 5)
	sN("breakdur", "Show for (seconds)", 8, 2, 60, 1)

	sec("Clicks & behavior")
	sS("lclick", "Left click", "expand", actionChoices...)
	sS("rclick", "Right click", "settings", actionChoices...)
	sS("mclick", "Middle click", "playpause", actionChoices...)
	sS("dclick", "Double click", "none", actionChoices...)
	sT("runcmd", "Command for the 'run' action", "", "Program or link to open")
	sB("fshide", "Hide when a full-screen app / game is open", true)
	sT("hideapps", "Also hide while these apps are in front", "", "Comma separated, e.g. vlc.exe,mpc-hc64.exe")
	sB("clickthru", "Never catch clicks (mouse goes through)", false)
	sB("dnd", "Do not disturb (no pop-ups, clock only)", false)
	sB("starthidden", "Start hidden", false)
	sS("hotkey", "Hide / show hotkey", "Ctrl+Alt+N", "none", "Ctrl+Alt+N", "Ctrl+Alt+Space", "Ctrl+Shift+N", "Win+Shift+N", "Ctrl+Alt+B")
	sB("autostart", "Start with Windows", true)

	for i := range schema {
		schemaIdx[schema[i].Key] = &schema[i]
	}
}

type Config struct {
	mu   sync.RWMutex
	vals map[string]interface{}
	path string
	Ver  atomic.Int64
}

func NewConfig(path string) *Config {
	c := &Config{vals: map[string]interface{}{}, path: path}
	for _, o := range schema {
		c.vals[o.Key] = o.Def
	}
	if path != "" {
		if b, err := os.ReadFile(path); err == nil {
			var m map[string]interface{}
			if json.Unmarshal(b, &m) == nil {
				c.setLocked(m)
			}
		}
	}
	c.Ver.Store(1)
	return c
}

func (c *Config) setLocked(m map[string]interface{}) {
	for k, v := range m {
		o := schemaIdx[k]
		if o == nil {
			continue
		}
		switch o.Type {
		case "bool":
			if bv, ok := v.(bool); ok {
				c.vals[k] = bv
			}
		case "num":
			if f, ok := v.(float64); ok {
				if f < o.Min {
					f = o.Min
				}
				if f > o.Max {
					f = o.Max
				}
				c.vals[k] = f
			}
		case "color":
			if s, ok := v.(string); ok && len(s) == 7 && s[0] == '#' {
				if _, err := strconv.ParseUint(s[1:], 16, 32); err == nil {
					c.vals[k] = s
				}
			}
		case "select":
			if s, ok := v.(string); ok {
				for _, ch := range o.Choices {
					if ch == s {
						c.vals[k] = s
					}
				}
			}
		case "text", "font":
			if s, ok := v.(string); ok && len(s) < 400 {
				c.vals[k] = s
			}
		}
	}
}

func (c *Config) Set(m map[string]interface{}) {
	c.mu.Lock()
	c.setLocked(m)
	c.mu.Unlock()
	c.Ver.Add(1)
	c.Save()
}

func (c *Config) Reset(section string) {
	c.mu.Lock()
	for _, o := range schema {
		if section == "" || o.Section == section {
			c.vals[o.Key] = o.Def
		}
	}
	c.mu.Unlock()
	c.Ver.Add(1)
	c.Save()
}

func (c *Config) Save() {
	if c.path == "" {
		return
	}
	c.mu.RLock()
	b, _ := json.MarshalIndent(c.vals, "", " ")
	c.mu.RUnlock()
	os.MkdirAll(filepath.Dir(c.path), 0o755)
	os.WriteFile(c.path, b, 0o644)
}

func (c *Config) Values() map[string]interface{} {
	c.mu.RLock()
	defer c.mu.RUnlock()
	m := make(map[string]interface{}, len(c.vals))
	for k, v := range c.vals {
		m[k] = v
	}
	return m
}

func (c *Config) B(k string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, _ := c.vals[k].(bool)
	return v
}
func (c *Config) F(k string) float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, _ := c.vals[k].(float64)
	return v
}
func (c *Config) S(k string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, _ := c.vals[k].(string)
	return v
}
func (c *Config) Col(k string, alpha float64) color.NRGBA {
	s := c.S(k)
	n, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	a := alpha * 255
	if a > 255 {
		a = 255
	}
	if a < 0 {
		a = 0
	}
	return color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), uint8(a)}
}
