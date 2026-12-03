package main

import (
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type WeatherFetcher struct {
	mu   sync.Mutex
	w    Weather
	city string
	last time.Time
	busy bool
}

func (f *WeatherFetcher) Get() Weather { f.mu.Lock(); defer f.mu.Unlock(); return f.w }

// Poke starts a background refresh when due. Cheap to call often.
func (f *WeatherFetcher) Poke(cfg *Config, now time.Time) {
	if !cfg.B("weather") {
		return
	}
	f.mu.Lock()
	city := cfg.S("city")
	due := now.Sub(f.last) > time.Duration(cfg.F("wrefresh"))*time.Minute || city != f.city
	if f.busy || !due || (!f.last.IsZero() && now.Sub(f.last) < 30*time.Second) {
		f.mu.Unlock()
		return
	}
	f.busy = true
	f.last = now
	f.mu.Unlock()
	go func() {
		okk := false
		wr := time.Duration(cfg.F("wrefresh")) * time.Minute
		var w Weather
		defer func() {
			f.mu.Lock()
			f.busy = false
			if okk {
				f.w, f.city = w, city
			} else {
				f.last = now.Add(-wr + 2*time.Minute)
			}
			f.mu.Unlock()
			freeMem()
		}()
		body, ok := httpGet("wttr.in", "/"+url.PathEscape(city)+"?format=%25t%7C%25C&m")
		if !ok {
			return
		}
		w, okk = parseWttr(body)
	}()
}

// Plain-HTTP GET over a raw socket (no TLS / net/http: keeps memory tiny).
func httpGet(host, path string) (string, bool) {
	c, err := net.DialTimeout("tcp", host+":80", 8*time.Second)
	if err != nil {
		return "", false
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Write([]byte("GET " + path + " HTTP/1.0\r\nHost: " + host + "\r\nUser-Agent: curl/8.0\r\nConnection: close\r\n\r\n")); err != nil {
		return "", false
	}
	b, _ := io.ReadAll(io.LimitReader(c, 16384))
	s := string(b)
	if !strings.HasPrefix(s, "HTTP/1.") || !strings.Contains(strings.SplitN(s, "\r\n", 2)[0], " 200") {
		return "", false
	}
	_, body, ok := strings.Cut(s, "\r\n\r\n")
	return strings.TrimSpace(body), ok
}

func parseWttr(body string) (Weather, bool) {
	t, cond, ok := strings.Cut(body, "|")
	if !ok || !strings.Contains(t, "°") || len(body) > 120 {
		return Weather{}, false
	}
	t = strings.TrimSpace(strings.SplitN(t, "°", 2)[0])
	t = strings.TrimPrefix(t, "+")
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return Weather{}, false
	}
	return Weather{OK: true, Temp: v, Icon: condIcon(cond)}, true
}

func condIcon(c string) string {
	c = strings.ToLower(c)
	switch {
	case strings.Contains(c, "thunder"):
		return "storm"
	case strings.Contains(c, "snow"), strings.Contains(c, "sleet"), strings.Contains(c, "ice"), strings.Contains(c, "blizzard"):
		return "snow"
	case strings.Contains(c, "rain"), strings.Contains(c, "drizzle"), strings.Contains(c, "shower"):
		return "rain"
	case strings.Contains(c, "fog"), strings.Contains(c, "mist"), strings.Contains(c, "haze"):
		return "fog"
	case strings.Contains(c, "sunny"), strings.Contains(c, "clear"):
		return "sun"
	}
	return "cloud"
}
