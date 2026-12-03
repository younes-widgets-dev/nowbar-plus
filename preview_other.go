//go:build !windows

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"time"
)

func main() {
	cfg := NewConfig("")
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		srv := NewServer(cfg)
		srv.Token = "test"
		srv.Start()
		fmt.Println(srv.URL())
		select {}
	}
	r := NewRenderer(cfg)
	r.FontLoader = func(n string) []byte {
		b, _ := os.ReadFile("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf")
		return b
	}
	eng := NewEngine(time.Now())
	in := Inputs{Now: time.Date(2026, 12, 3, 20, 42, 0, 0, time.UTC), BattKnown: true, Batt: 80, AC: true, Weather: Weather{OK: true, Temp: 18, Icon: "cloud"}}
	states := []string{"idle", "volume", "charging", "low", "mic", "camera", "media", "caps", "break", "cpu", "timerend"}
	s := 2.0
	cw, ch, m := r.CanvasSize(s)
	out := image.NewRGBA(image.Rect(0, 0, cw, ch*len(states)))
	draw.Draw(out, out.Bounds(), &image.Uniform{color.RGBA{60, 70, 110, 255}}, image.Point{}, draw.Src)
	for i, k := range states {
		var c Content
		if k == "idle" {
			c = eng.idle(in, cfg)
		} else {
			eng.test(k, cfg, in.Now)
			for _, a := range eng.trans {
				c = a.c
			}
			eng.trans = map[string]*activity{}
		}
		w := r.Measure(c, s)
		img, _ := r.Draw(cw, ch, m, DrawState{C: c, W: w, H: cfg.F("height") * s, TextAlpha: 1, Scale: s, Dim: 1, Hover: 0})
		draw.Draw(out, image.Rect(0, i*ch, cw, (i+1)*ch), img, image.Point{}, draw.Over)
	}
	f, _ := os.Create("/tmp/preview.png")
	png.Encode(f, out)
	f.Close()
	fmt.Println("ok", cw, ch)
}
