package main

import (
	"fmt"
	"strings"
	"time"
)

type Weather struct {
	OK   bool
	Temp float64
	Code int
}

type Inputs struct {
	Now          time.Time
	VolKnown     bool
	Vol          float64
	Muted        bool
	BattKnown    bool
	Batt         int
	AC           bool
	BattSecs     int
	Mic, Cam     bool
	Caps, Num    bool
	CPU, RAM     float64
	MediaActive  bool
	MediaPlaying bool
	MediaTitle   string
	MediaArtist  string
	Weather      Weather
}

type Content struct {
	Kind     string
	Icon     string
	Level    float64 // battery level 0..1
	Title    string
	Sub      string
	Right    string
	RIcon    string
	Progress float64 // <0 none
	Accent   string
	Buttons  bool
	Hidden   bool
	Dot      bool
	Playing  bool
}

func (c Content) Key() string { return c.Kind + "|" + c.Icon + "|" + c.Title + "|" + c.Sub }

type activity struct {
	c     Content
	until time.Time
	prio  int
	seq   int
}

type Cmd struct {
	Name string
	Arg  string
	Num  float64
}

type Engine struct {
	prev      Inputs
	havePrev  bool
	trans     map[string]*activity
	pers      map[string]*activity
	seq       int
	timerOn   bool
	timerEnd  time.Time
	timerTot  time.Duration
	swOn      bool
	swStart   time.Time
	lowAt     time.Time
	lowFired  bool
	fullFired bool
	lastTitle string
	lastBreak time.Time
	cpuAt     time.Time
	ramAt     time.Time
	Beep      bool
	Hidden    bool
	started   time.Time
}

func NewEngine(now time.Time) *Engine {
	return &Engine{trans: map[string]*activity{}, pers: map[string]*activity{}, lastBreak: now, started: now}
}

func (e *Engine) pushT(id string, c Content, d float64, prio int, now time.Time) {
	e.seq++
	e.trans[id] = &activity{c: c, until: now.Add(time.Duration(d * float64(time.Second))), prio: prio, seq: e.seq}
}
func (e *Engine) setP(id string, c Content, prio int) {
	if a, ok := e.pers[id]; ok {
		a.c = c
		return
	}
	e.seq++
	e.pers[id] = &activity{c: c, prio: prio, seq: e.seq}
}

func fmtDur(d time.Duration) string {
	s := int(d.Seconds() + 0.999)
	if s < 0 {
		s = 0
	}
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, (s/60)%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (e *Engine) Command(c Cmd, cfg *Config, now time.Time) {
	switch c.Name {
	case "timer":
		m := c.Num
		if m <= 0 {
			m = cfg.F("timerdefault")
		}
		e.timerTot = time.Duration(m * float64(time.Minute))
		e.timerEnd = now.Add(e.timerTot)
		e.timerOn = true
	case "timerstop":
		e.timerOn = false
		delete(e.pers, "timer")
	case "sw":
		switch c.Arg {
		case "start":
			e.swOn = true
			e.swStart = now
		default:
			e.swOn = false
			delete(e.pers, "sw")
		}
	case "hide":
		e.Hidden = !e.Hidden
	case "dismiss":
		e.trans = map[string]*activity{}
	case "dnd":
		cfg.Set(map[string]interface{}{"dnd": !cfg.B("dnd")})
	case "test":
		e.test(c.Arg, cfg, now)
	}
}

func (e *Engine) test(kind string, cfg *Config, now time.Time) {
	switch kind {
	case "volume":
		e.pushT("volume", e.volContent(62, false, cfg), 2.5, 50, now)
	case "charging":
		e.pushT("chg", Content{Kind: "charging", Icon: "battery", Level: 0.8, Title: "Charging", Right: "80%", Progress: -1, Accent: "good"}, 3, 55, now)
	case "low":
		e.pushT("low", Content{Kind: "low", Icon: "battery", Level: 0.12, Title: "Low battery", Right: "12%", Progress: -1, Accent: "bad"}, 4, 80, now)
	case "mic":
		e.pushT("mic", Content{Kind: "mic", Icon: "mic", Title: "Microphone in use", Progress: -1, Accent: "warn"}, 3, 60, now)
	case "camera":
		e.pushT("cam", Content{Kind: "cam", Icon: "camera", Title: "Camera in use", Progress: -1, Accent: "bad"}, 3, 60, now)
	case "media":
		e.pushT("media", Content{Kind: "media", Icon: "music", Title: "Sample Song", Sub: "Sample Artist", Progress: -1, Accent: "accent", Buttons: cfg.B("mediactrl"), Playing: true}, 6, 40, now)
	case "caps":
		e.pushT("caps", Content{Kind: "caps", Icon: "caps", Title: "Caps Lock On", Progress: -1, Accent: "accent"}, 2, 45, now)
	case "break":
		e.pushT("break", Content{Kind: "break", Icon: "timer", Title: "Take a break", Sub: "You've been on for a while", Progress: -1, Accent: "good"}, 5, 70, now)
	case "cpu":
		e.pushT("cpu", Content{Kind: "cpu", Icon: "cpu", Title: "CPU high", Right: "95%", Progress: 0.95, Accent: "warn"}, 4, 45, now)
	case "timerend":
		e.pushT("timerend", Content{Kind: "timerend", Icon: "timer", Title: "Time's up", Progress: -1, Accent: "good"}, 5, 95, now)
	}
}

func (e *Engine) volContent(v float64, muted bool, cfg *Config) Content {
	c := Content{Kind: "volume", Icon: "speaker", Title: "Volume", Right: fmt.Sprintf("%d%%", int(v+0.5)), Progress: -1, Accent: "accent"}
	if cfg.B("volbar") {
		c.Progress = v / 100
		c.Title = ""
	}
	if muted || v < 0.5 {
		c.Icon = "mute"
		c.Right = "Muted"
		if c.Title == "" {
			c.Title = "Volume"
			c.Progress = -1
		}
	}
	return c
}

func (e *Engine) Update(in Inputs, cfg *Config) {
	now := in.Now
	if cfg.B("dnd") {
		// keep persistent state in sync but suppress new pop-ups
		e.trans = map[string]*activity{}
		e.prev, e.havePrev = in, true
		e.updateTimer(now, cfg)
		return
	}
	p := e.prev
	if e.havePrev {
		if cfg.B("vol") && in.VolKnown && p.VolKnown && (abs(in.Vol-p.Vol) >= 0.5 || in.Muted != p.Muted) {
			e.pushT("volume", e.volContent(in.Vol, in.Muted, cfg), cfg.F("voldur"), 50, now)
		}
		if cfg.B("chg") && in.BattKnown && p.BattKnown && in.AC != p.AC {
			c := Content{Kind: "charging", Icon: "battery", Level: float64(in.Batt) / 100, Right: fmt.Sprintf("%d%%", in.Batt), Progress: -1, Accent: "good"}
			if in.AC {
				c.Title = "Charging"
			} else {
				c.Title = "Unplugged"
				c.Accent = "accent"
				if cfg.B("chgtime") && in.BattSecs > 0 {
					c.Sub = fmt.Sprintf("%dh %02dm left", in.BattSecs/3600, (in.BattSecs/60)%60)
				}
			}
			e.pushT("chg", c, cfg.F("chgdur"), 55, now)
		}
		if cfg.B("caps") && in.Caps != p.Caps {
			t := "Caps Lock Off"
			if in.Caps {
				t = "Caps Lock On"
			}
			e.pushT("caps", Content{Kind: "caps", Icon: "caps", Title: t, Progress: -1, Accent: "accent"}, cfg.F("keydur"), 45, now)
		}
		if cfg.B("num") && in.Num != p.Num {
			t := "Num Lock Off"
			if in.Num {
				t = "Num Lock On"
			}
			e.pushT("num", Content{Kind: "num", Icon: "caps", Title: t, Progress: -1, Accent: "accent"}, cfg.F("keydur"), 45, now)
		}
	}
	// battery warnings (state based)
	if in.BattKnown {
		th := int(cfg.F("lowth"))
		if cfg.B("low") && !in.AC && in.Batt <= th {
			rep := time.Duration(cfg.F("lowrepeat") * float64(time.Minute))
			if !e.lowFired || (rep > 0 && now.Sub(e.lowAt) >= rep) {
				e.lowFired = true
				e.lowAt = now
				e.pushT("low", Content{Kind: "low", Icon: "battery", Level: float64(in.Batt) / 100, Title: "Low battery", Right: fmt.Sprintf("%d%%", in.Batt), Progress: -1, Accent: "bad"}, cfg.F("lowdur"), 80, now)
			}
		} else if in.AC || in.Batt > th {
			e.lowFired = false
		}
		if cfg.B("full") && in.AC && in.Batt >= 100 {
			if !e.fullFired {
				e.fullFired = true
				e.pushT("full", Content{Kind: "full", Icon: "battery", Level: 1, Title: "Fully charged", Right: "100%", Progress: -1, Accent: "good"}, cfg.F("chgdur"), 55, now)
			}
		} else if in.Batt < 98 || !in.AC {
			e.fullFired = false
		}
	}
	// mic / camera (persistent)
	if cfg.B("mic") && in.Mic {
		e.setP("mic", Content{Kind: "mic", Icon: "mic", Title: "Microphone in use", Progress: -1, Accent: "warn"}, 60)
	} else {
		delete(e.pers, "mic")
	}
	if cfg.B("cam") && in.Cam {
		e.setP("cam", Content{Kind: "cam", Icon: "camera", Title: "Camera in use", Progress: -1, Accent: "bad"}, 61)
	} else {
		delete(e.pers, "cam")
	}
	// media
	if cfg.B("media") && in.MediaActive && in.MediaPlaying {
		mc := Content{Kind: "media", Icon: "music", Title: trunc(in.MediaTitle, int(cfg.F("mediamax"))), Sub: trunc(in.MediaArtist, int(cfg.F("mediamax"))), Progress: -1, Accent: "accent", Buttons: cfg.B("mediactrl"), Playing: true}
		if in.MediaTitle != e.lastTitle {
			if e.lastTitle != "" || e.havePrev {
				e.pushT("media", mc, cfg.F("mediadur"), 40, now)
			}
			e.lastTitle = in.MediaTitle
		}
		if cfg.B("mediapersist") {
			e.setP("media", mc, 20)
		} else {
			delete(e.pers, "media")
		}
	} else {
		delete(e.pers, "media")
		if !in.MediaPlaying {
			e.lastTitle = ""
		}
	}
	// system load
	if cfg.B("cpu") && in.CPU >= cfg.F("cputh") && now.Sub(e.cpuAt) > time.Minute {
		e.cpuAt = now
		e.pushT("cpu", Content{Kind: "cpu", Icon: "cpu", Title: "CPU high", Right: fmt.Sprintf("%d%%", int(in.CPU)), Progress: in.CPU / 100, Accent: "warn"}, cfg.F("statdur"), 45, now)
	}
	if cfg.B("ram") && in.RAM >= cfg.F("ramth") && now.Sub(e.ramAt) > time.Minute {
		e.ramAt = now
		e.pushT("ram", Content{Kind: "ram", Icon: "cpu", Title: "RAM high", Right: fmt.Sprintf("%d%%", int(in.RAM)), Progress: in.RAM / 100, Accent: "warn"}, cfg.F("statdur"), 45, now)
	}
	// break reminder
	if cfg.B("breakremind") && now.Sub(e.lastBreak) >= time.Duration(cfg.F("breakmins")*float64(time.Minute)) {
		e.lastBreak = now
		e.pushT("break", Content{Kind: "break", Icon: "timer", Title: "Take a break", Sub: fmt.Sprintf("%d min on screen", int(now.Sub(e.started).Minutes())), Progress: -1, Accent: "good"}, cfg.F("breakdur"), 70, now)
	}
	e.updateTimer(now, cfg)
	e.prev, e.havePrev = in, true
	for k, a := range e.trans {
		if now.After(a.until) {
			delete(e.trans, k)
		}
	}
}

func (e *Engine) updateTimer(now time.Time, cfg *Config) {
	if e.timerOn && cfg.B("timer") {
		rem := e.timerEnd.Sub(now)
		if rem <= 0 {
			e.timerOn = false
			delete(e.pers, "timer")
			e.pushT("timerend", Content{Kind: "timerend", Icon: "timer", Title: "Time's up", Progress: -1, Accent: "good"}, cfg.F("timerend"), 95, now)
			if cfg.B("timerbeep") {
				e.Beep = true
			}
		} else {
			e.setP("timer", Content{Kind: "timer", Icon: "timer", Title: fmtDur(rem), Sub: "Timer", Progress: float64(rem) / float64(e.timerTot), Accent: "accent"}, 70)
		}
	}
	if e.swOn {
		e.setP("sw", Content{Kind: "sw", Icon: "timer", Title: fmtDur(now.Sub(e.swStart)), Sub: "Stopwatch", Progress: -1, Accent: "accent"}, 30)
	}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

var dateLayouts = map[string]string{"ddd d MMM": "Mon 2 Jan", "d MMM": "2 Jan", "ddd": "Monday", "dd/MM": "02/01"}

func (e *Engine) Current(in Inputs, cfg *Config) Content {
	now := in.Now
	var best *activity
	for _, a := range e.trans {
		if now.Before(a.until) && (best == nil || a.prio > best.prio || (a.prio == best.prio && a.seq > best.seq)) {
			best = a
		}
	}
	if best == nil {
		for _, a := range e.pers {
			if best == nil || a.prio > best.prio {
				best = a
			}
		}
	}
	if best != nil {
		return best.c
	}
	return e.idle(in, cfg)
}

func (e *Engine) idle(in Inputs, cfg *Config) Content {
	switch cfg.S("idlemode") {
	case "hidden":
		return Content{Kind: "idle", Hidden: true, Progress: -1}
	case "dot":
		return Content{Kind: "idle", Dot: true, Progress: -1, Accent: "accent"}
	case "stats":
		t := fmt.Sprintf("CPU %d%%   RAM %d%%", int(in.CPU), int(in.RAM))
		c := Content{Kind: "idle", Title: t, Progress: -1}
		if in.BattKnown {
			c.Icon = "battery"
			c.Level = float64(in.Batt) / 100
			c.Right = fmt.Sprintf("%d%%", in.Batt)
			if in.AC {
				c.Accent = "good"
			}
		}
		return c
	case "date":
		return Content{Kind: "idle", Title: in.Now.Format("Monday"), Sub: in.Now.Format("2 January"), Progress: -1}
	}
	f := "3:04 PM"
	if cfg.B("h24") {
		f = "15:04"
	}
	if cfg.B("seconds") {
		f = strings.Replace(f, "04", "04:05", 1)
	}
	c := Content{Kind: "idle", Title: in.Now.Format(f), Progress: -1}
	if l := dateLayouts[cfg.S("dateformat")]; l != "" {
		c.Sub = in.Now.Format(l)
	}
	if cfg.B("weather") && in.Weather.OK {
		t := in.Weather.Temp
		if cfg.S("units") == "F" {
			t = t*9/5 + 32
		}
		c.Right = fmt.Sprintf("%d°", int(t+0.5*sign(t)))
		c.RIcon = weatherIcon(in.Weather.Code)
	}
	return c
}

func sign(f float64) float64 {
	if f < 0 {
		return -1
	}
	return 1
}

func weatherIcon(code int) string {
	switch {
	case code == 0 || code == 1:
		return "sun"
	case code == 2 || code == 3:
		return "cloud"
	case code == 45 || code == 48:
		return "fog"
	case code >= 51 && code <= 67, code >= 80 && code <= 82:
		return "rain"
	case code >= 71 && code <= 77, code == 85 || code == 86:
		return "snow"
	case code >= 95:
		return "storm"
	}
	return "cloud"
}
