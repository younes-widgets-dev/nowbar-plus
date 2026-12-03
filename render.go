package main

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/fogleman/gg"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
)

type Hit struct {
	Name           string
	X0, Y0, X1, Y1 float64
}

type DrawState struct {
	C         Content
	W, H      float64 // pill size in canvas px (already scaled)
	Hover     float64 // 0..1
	TextAlpha float64
	Scale     float64 // dpi*user scale
	Dim       float64 // 0..1 opacity multiplier
}

type Renderer struct {
	cfg        *Config
	ctx        *gg.Context
	cw, ch     int
	fonts      map[string]*truetype.Font
	faces      map[string]font.Face
	FontLoader func(name string) []byte
}

func NewRenderer(cfg *Config) *Renderer {
	return &Renderer{cfg: cfg, fonts: map[string]*truetype.Font{}, faces: map[string]font.Face{}}
}

func (r *Renderer) face(px float64) font.Face {
	name := r.cfg.S("font")
	key := name + "|" + ftoa(px)
	if f, ok := r.faces[key]; ok {
		return f
	}
	tf := r.fonts[name]
	if tf == nil {
		var data []byte
		if r.FontLoader != nil {
			data = r.FontLoader(name)
		}
		if data != nil {
			tf, _ = truetype.Parse(data)
		}
		if tf == nil {
			tf, _ = truetype.Parse(goregular.TTF)
		}
		r.fonts[name] = tf
	}
	if len(r.faces) > 40 {
		r.faces = map[string]font.Face{}
	}
	f := truetype.NewFace(tf, &truetype.Options{Size: px, Hinting: font.HintingFull})
	r.faces[key] = f
	return f
}

func ftoa(f float64) string { return strings.TrimRight(strings.TrimRight(strconvF(f), "0"), ".") }
func strconvF(f float64) string {
	return strings.TrimSpace(strings.Replace(floatStr(f), ",", ".", -1))
}

func (r *Renderer) accent(name string) color.NRGBA {
	switch name {
	case "good", "warn", "bad", "accent":
		return r.cfg.Col(name, 1)
	}
	return r.cfg.Col("text", 1)
}

func withA(c color.NRGBA, a float64) color.NRGBA {
	c.A = uint8(float64(c.A) * clamp(a, 0, 1))
	return c
}
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// CanvasSize returns the canvas used for the window (fixed for a given config+scale).
func (r *Renderer) CanvasSize(s float64) (int, int, float64) {
	m := (r.cfg.F("shadowsize")+10)*s + r.cfg.F("maxw")*s*(r.cfg.F("hoverscale")/100-1)/2 + 4*s
	w := r.cfg.F("maxw")*s*r.cfg.F("hoverscale")/100 + 2*m
	h := r.cfg.F("height")*s*r.cfg.F("hoverscale")/100 + 2*m
	return int(math.Ceil(w)), int(math.Ceil(h)), m
}

// Measure returns the natural pill width for content.
func (r *Renderer) Measure(c Content, s float64) float64 {
	cfg := r.cfg
	h := cfg.F("height") * s
	if c.Hidden {
		return 0
	}
	if c.Dot {
		return h * 0.55
	}
	pad := cfg.F("padx") * s
	gap := cfg.F("gap") * s
	f1 := r.face(cfg.F("fontsize") * s)
	f2 := r.face(cfg.F("fontsize2") * s)
	w := pad * 2
	n := 0
	item := func(iw float64) {
		if n > 0 {
			w += gap
		}
		w += iw
		n++
	}
	ic := cfg.F("icon") * s
	if c.Icon != "" {
		item(ic)
	}
	if c.Title != "" {
		item(textW(f1, c.Title))
	}
	if c.Sub != "" {
		item(textW(f2, r.sub(c.Sub)))
	}
	if c.Progress >= 0 {
		item(cfg.F("bar") * s)
	}
	if c.Right != "" {
		rw := textW(f1, c.Right)
		if c.RIcon != "" {
			rw += ic*0.9 + gap*0.5
		}
		item(rw)
	}
	if c.Buttons {
		item(ic * 3.6)
	}
	mw := cfg.F("minw") * s
	if w < mw {
		w = mw
	}
	if mx := cfg.F("maxw") * s; w > mx {
		w = mx
	}
	return w
}

func (r *Renderer) sub(s string) string {
	if r.cfg.B("upper") {
		return strings.ToUpper(s)
	}
	return s
}

func textW(f font.Face, s string) float64 {
	return float64(font.MeasureString(f, s)) / 64
}

// Draw renders into the canvas image (cw x ch) and returns it plus hit boxes.
func (r *Renderer) Draw(cw, ch int, margin float64, st DrawState) (*image.RGBA, []Hit) {
	if r.ctx == nil || r.cw != cw || r.ch != ch {
		r.ctx = gg.NewContext(cw, ch)
		r.cw, r.ch = cw, ch
	}
	dc := r.ctx
	dc.SetRGBA(0, 0, 0, 0)
	dc.Clear()
	cfg := r.cfg
	var hits []Hit
	if st.C.Hidden || st.W < 1 {
		return dc.Image().(*image.RGBA), nil
	}
	s := st.Scale
	f := 1 + (cfg.F("hoverscale")/100-1)*st.Hover
	W, H := st.W, st.H
	var x, y float64
	switch cfg.S("anchor") {
	case "top-left", "bottom-left":
		x = margin
	case "top-right", "bottom-right":
		x = float64(cw) - margin - W
	default:
		x = (float64(cw) - W) / 2
	}
	if strings.HasPrefix(cfg.S("anchor"), "bottom") {
		y = float64(ch) - margin - H
	} else {
		y = margin
	}
	// grow around pill center
	cx, cy := x+W/2, y+H/2
	if f != 1 {
		// keep anchored edge: scale about center, margin has room for it
		dc.Push()
		dc.Translate(cx, cy)
		dc.Scale(f, f)
		dc.Translate(-cx, -cy)
		defer dc.Pop()
	}
	rad := cfg.F("radius") / 100 * H / 2
	dim := st.Dim
	// shadow
	if cfg.B("shadow") && cfg.F("shadowsize") > 0 {
		sc := cfg.Col("shadowcol", cfg.F("shadowalpha")/100)
		steps := int(cfg.F("shadowsize") * s / 2)
		if steps < 2 {
			steps = 2
		}
		for i := steps; i >= 1; i-- {
			t := float64(i) / float64(steps)
			grow := t * cfg.F("shadowsize") * s
			a := (1 - t) * (1 - t) * 0.5
			dc.SetColor(withA(sc, a*dim))
			dc.DrawRoundedRectangle(x-grow, y-grow+grow*0.3, W+2*grow, H+2*grow, rad+grow)
			dc.Fill()
		}
	}
	bga := cfg.F("bgalpha") / 100 * dim
	bg := withA(cfg.Col("bg", 1), bga)
	if cfg.B("grad") {
		g := gg.NewLinearGradient(x, y, x, y+H)
		g.AddColorStop(0, bg)
		g.AddColorStop(1, withA(cfg.Col("bg2", 1), bga))
		dc.SetFillStyle(g)
	} else {
		dc.SetColor(bg)
	}
	dc.DrawRoundedRectangle(x, y, W, H, rad)
	dc.Fill()
	if cfg.B("border") && cfg.F("borderw") > 0 {
		dc.SetColor(withA(cfg.Col("bordercol", 1), cfg.F("borderalpha")/100*dim))
		dc.SetLineWidth(cfg.F("borderw") * s)
		dc.DrawRoundedRectangle(x+0.5*s, y+0.5*s, W-s, H-s, rad)
		dc.Stroke()
	}
	c := st.C
	ta := st.TextAlpha * dim
	acc := r.accent(c.Accent)
	if c.Dot {
		dc.SetColor(withA(acc, ta))
		dc.DrawCircle(cx, cy, H*0.14)
		dc.Fill()
		return dc.Image().(*image.RGBA), nil
	}
	pad := cfg.F("padx") * s
	gap := cfg.F("gap") * s
	ic := cfg.F("icon") * s
	f1 := r.face(cfg.F("fontsize") * s)
	f2 := r.face(cfg.F("fontsize2") * s)
	main := withA(cfg.Col("text", 1), ta)
	sub := withA(cfg.Col("text2", 1), ta)
	// total content width to center it when the pill is wider than content
	need := r.Measure(Content{}, s) // unused, keeps API simple
	_ = need
	natural := r.contentWidth(c, s)
	cx0 := x + pad
	if W-2*pad > natural {
		cx0 = x + (W-natural)/2
	}
	left := cx0
	first := true
	next := func(w float64) float64 {
		if !first {
			left += gap
		}
		first = false
		p := left
		left += w
		return p
	}
	if c.Icon != "" {
		p := next(ic)
		drawIcon(dc, c.Icon, p+ic/2, cy, ic, withA(acc, ta), main, c.Level, c.Playing)
	}
	if c.Title != "" {
		w := textW(f1, c.Title)
		p := next(w)
		dc.SetFontFace(f1)
		dc.SetColor(main)
		dc.DrawStringAnchored(c.Title, p, cy, 0, 0.35)
	}
	if c.Sub != "" {
		t := r.sub(c.Sub)
		p := next(textW(f2, t))
		dc.SetFontFace(f2)
		dc.SetColor(sub)
		dc.DrawStringAnchored(t, p, cy, 0, 0.35)
	}
	if c.Progress >= 0 {
		bw := cfg.F("bar") * s
		bh := cfg.F("barh") * s
		p := next(bw)
		dc.SetColor(withA(cfg.Col("text", 1), 0.18*ta))
		dc.DrawRoundedRectangle(p, cy-bh/2, bw, bh, bh/2)
		dc.Fill()
		fw := bw * clamp(c.Progress, 0, 1)
		if fw > bh {
			dc.SetColor(withA(acc, ta))
			dc.DrawRoundedRectangle(p, cy-bh/2, fw, bh, bh/2)
			dc.Fill()
		} else if fw > 0 {
			dc.SetColor(withA(acc, ta))
			dc.DrawCircle(p+bh/2, cy, bh/2)
			dc.Fill()
		}
	}
	if c.Right != "" {
		w := textW(f1, c.Right)
		rw := w
		if c.RIcon != "" {
			rw += ic*0.9 + gap*0.5
		}
		p := next(rw)
		if c.RIcon != "" {
			drawWeather(dc, c.RIcon, p+ic*0.45, cy, ic*0.9, ta, acc)
			p += ic*0.9 + gap*0.5
		}
		dc.SetFontFace(f1)
		dc.SetColor(main)
		dc.DrawStringAnchored(c.Right, p, cy, 0, 0.35)
	}
	if c.Buttons {
		bw := ic * 3.6
		p := next(bw)
		step := bw / 3
		names := []string{"prev", "play", "next"}
		for i, n := range names {
			bx := p + step*float64(i) + step/2
			drawBtn(dc, n, bx, cy, ic*0.36, withA(cfg.Col("text", 1), ta), c.Playing)
			// hit boxes in canvas coordinates after hover transform (approximate, unscaled)
			hits = append(hits, Hit{n, bx - step/2, y, bx + step/2, y + H})
		}
	}
	return dc.Image().(*image.RGBA), hits
}

func (r *Renderer) contentWidth(c Content, s float64) float64 {
	cfg := r.cfg
	pad := cfg.F("padx") * s
	save := cfg.vals["minw"]
	cfg.mu.Lock()
	cfg.vals["minw"] = 0.0
	cfg.mu.Unlock()
	w := r.Measure(c, s)
	cfg.mu.Lock()
	cfg.vals["minw"] = save
	cfg.mu.Unlock()
	return w - 2*pad
}

func drawBtn(dc *gg.Context, n string, x, y, r float64, col color.NRGBA, playing bool) {
	dc.SetColor(col)
	switch n {
	case "play":
		if playing {
			dc.DrawRectangle(x-r*0.6, y-r, r*0.5, r*2)
			dc.DrawRectangle(x+r*0.1, y-r, r*0.5, r*2)
			dc.Fill()
		} else {
			dc.MoveTo(x-r*0.6, y-r)
			dc.LineTo(x+r, y)
			dc.LineTo(x-r*0.6, y+r)
			dc.ClosePath()
			dc.Fill()
		}
	case "next":
		dc.MoveTo(x-r, y-r*0.9)
		dc.LineTo(x+r*0.4, y)
		dc.LineTo(x-r, y+r*0.9)
		dc.ClosePath()
		dc.Fill()
		dc.DrawRectangle(x+r*0.5, y-r*0.9, r*0.4, r*1.8)
		dc.Fill()
	case "prev":
		dc.MoveTo(x+r, y-r*0.9)
		dc.LineTo(x-r*0.4, y)
		dc.LineTo(x+r, y+r*0.9)
		dc.ClosePath()
		dc.Fill()
		dc.DrawRectangle(x-r*0.9, y-r*0.9, r*0.4, r*1.8)
		dc.Fill()
	}
}

func drawIcon(dc *gg.Context, name string, x, y, sz float64, col, neutral color.NRGBA, level float64, playing bool) {
	r := sz / 2
	dc.SetColor(col)
	dc.SetLineWidth(math.Max(1.5, sz/10))
	switch name {
	case "speaker", "mute":
		dc.MoveTo(x-r, y-r*0.35)
		dc.LineTo(x-r*0.4, y-r*0.35)
		dc.LineTo(x+r*0.1, y-r*0.8)
		dc.LineTo(x+r*0.1, y+r*0.8)
		dc.LineTo(x-r*0.4, y+r*0.35)
		dc.LineTo(x-r, y+r*0.35)
		dc.ClosePath()
		dc.Fill()
		if name == "speaker" {
			dc.DrawArc(x+r*0.1, y, r*0.55, -0.9, 0.9)
			dc.Stroke()
			dc.DrawArc(x+r*0.1, y, r*0.95, -0.9, 0.9)
			dc.Stroke()
		} else {
			dc.MoveTo(x+r*0.4, y-r*0.4)
			dc.LineTo(x+r*1.0, y+r*0.4)
			dc.MoveTo(x+r*1.0, y-r*0.4)
			dc.LineTo(x+r*0.4, y+r*0.4)
			dc.Stroke()
		}
	case "battery":
		bw, bh := sz*0.95, sz*0.52
		dc.SetColor(neutral)
		dc.SetLineWidth(math.Max(1.2, sz/12))
		dc.DrawRoundedRectangle(x-bw/2, y-bh/2, bw, bh, bh*0.22)
		dc.Stroke()
		dc.DrawRectangle(x+bw/2+1, y-bh*0.2, sz*0.07, bh*0.4)
		dc.Fill()
		fc := col
		if level < 0.2 {
			fc = color.NRGBA{255, 77, 79, col.A}
		}
		dc.SetColor(fc)
		pw := (bw - 4) * clamp(level, 0, 1)
		if pw > 1 {
			dc.DrawRoundedRectangle(x-bw/2+2, y-bh/2+2, pw, bh-4, bh*0.12)
			dc.Fill()
		}
	case "mic":
		dc.DrawRoundedRectangle(x-r*0.3, y-r, r*0.6, r*1.3, r*0.3)
		dc.Fill()
		dc.DrawArc(x, y+r*0.05, r*0.62, 0, math.Pi)
		dc.Stroke()
		dc.MoveTo(x, y+r*0.67)
		dc.LineTo(x, y+r*0.95)
		dc.Stroke()
	case "camera":
		dc.DrawRoundedRectangle(x-r, y-r*0.55, r*1.4, r*1.1, r*0.2)
		dc.Fill()
		dc.MoveTo(x+r*0.5, y)
		dc.LineTo(x+r, y-r*0.5)
		dc.LineTo(x+r, y+r*0.5)
		dc.ClosePath()
		dc.Fill()
	case "music":
		dc.DrawEllipse(x-r*0.35, y+r*0.5, r*0.4, r*0.3)
		dc.Fill()
		dc.DrawRectangle(x-r*0.05, y-r*0.8, r*0.12, r*1.35)
		dc.Fill()
		dc.MoveTo(x+r*0.07, y-r*0.8)
		dc.LineTo(x+r*0.8, y-r*0.5)
		dc.LineTo(x+r*0.07, y-r*0.2)
		dc.Fill()
	case "timer":
		dc.DrawCircle(x, y+r*0.1, r*0.8)
		dc.Stroke()
		dc.MoveTo(x, y+r*0.1)
		dc.LineTo(x, y-r*0.45)
		dc.MoveTo(x, y+r*0.1)
		dc.LineTo(x+r*0.35, y+r*0.3)
		dc.Stroke()
		dc.DrawRectangle(x-r*0.2, y-r*0.95, r*0.4, r*0.15)
		dc.Fill()
	case "caps":
		dc.MoveTo(x, y-r*0.9)
		dc.LineTo(x+r*0.8, y+r*0.1)
		dc.LineTo(x+r*0.35, y+r*0.1)
		dc.LineTo(x+r*0.35, y+r*0.7)
		dc.LineTo(x-r*0.35, y+r*0.7)
		dc.LineTo(x-r*0.35, y+r*0.1)
		dc.LineTo(x-r*0.8, y+r*0.1)
		dc.ClosePath()
		dc.Fill()
	case "cpu":
		dc.DrawRoundedRectangle(x-r*0.6, y-r*0.6, r*1.2, r*1.2, r*0.12)
		dc.Fill()
		for i := -1; i <= 1; i++ {
			fi := float64(i) * r * 0.45
			dc.DrawLine(x+fi, y-r*0.95, x+fi, y-r*0.6)
			dc.DrawLine(x+fi, y+r*0.6, x+fi, y+r*0.95)
			dc.DrawLine(x-r*0.95, y+fi, x-r*0.6, y+fi)
			dc.DrawLine(x+r*0.6, y+fi, x+r*0.95, y+fi)
		}
		dc.Stroke()
	}
}

func drawWeather(dc *gg.Context, name string, x, y, sz float64, ta float64, acc color.NRGBA) {
	r := sz / 2
	sun := color.NRGBA{255, 200, 60, uint8(255 * ta)}
	cl := color.NRGBA{200, 208, 222, uint8(255 * ta)}
	dr := color.NRGBA{90, 170, 255, uint8(255 * ta)}
	cloud := func(cx, cy, k float64) {
		dc.SetColor(cl)
		dc.DrawCircle(cx-r*0.35*k, cy, r*0.38*k)
		dc.DrawCircle(cx+r*0.1*k, cy-r*0.2*k, r*0.48*k)
		dc.DrawCircle(cx+r*0.5*k, cy+r*0.05*k, r*0.34*k)
		dc.DrawRectangle(cx-r*0.35*k, cy, r*0.85*k, r*0.4*k)
		dc.Fill()
	}
	switch name {
	case "sun":
		dc.SetColor(sun)
		dc.DrawCircle(x, y, r*0.45)
		dc.Fill()
		dc.SetLineWidth(math.Max(1, sz/12))
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			dc.DrawLine(x+math.Cos(a)*r*0.65, y+math.Sin(a)*r*0.65, x+math.Cos(a)*r*0.95, y+math.Sin(a)*r*0.95)
		}
		dc.Stroke()
	case "cloud", "fog":
		cloud(x, y, 1)
	case "rain", "storm":
		cloud(x, y-r*0.2, 0.9)
		dc.SetColor(dr)
		dc.SetLineWidth(math.Max(1, sz/12))
		for i := -1; i <= 1; i++ {
			dc.DrawLine(x+float64(i)*r*0.4, y+r*0.35, x+float64(i)*r*0.4-r*0.12, y+r*0.8)
		}
		dc.Stroke()
	case "snow":
		cloud(x, y-r*0.2, 0.9)
		dc.SetColor(color.NRGBA{255, 255, 255, uint8(255 * ta)})
		for i := -1; i <= 1; i++ {
			dc.DrawCircle(x+float64(i)*r*0.4, y+r*0.6, r*0.1)
		}
		dc.Fill()
	}
}
