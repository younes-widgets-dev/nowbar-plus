package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"runtime/debug"
	"sync"
	"time"
)

type WeatherFetcher struct {
	mu       sync.Mutex
	w        Weather
	lat, lon float64
	city     string
	last     time.Time
	busy     bool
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
		defer func() {
			f.mu.Lock()
			f.busy = false
			go debug.FreeOSMemory()
			if !okk {
				f.last = now.Add(-wr + 2*time.Minute)
			}
			f.mu.Unlock()
		}()
		cl := &http.Client{Timeout: 10 * time.Second}
		f.mu.Lock()
		lat, lon, same := f.lat, f.lon, f.city == city && f.lat != 0
		f.mu.Unlock()
		if !same {
			var g struct {
				Results []struct{ Latitude, Longitude float64 } `json:"results"`
			}
			if !getJSON(cl, "https://geocoding-api.open-meteo.com/v1/search?count=1&name="+url.QueryEscape(city), &g) || len(g.Results) == 0 {
				return
			}
			lat, lon = g.Results[0].Latitude, g.Results[0].Longitude
		}
		var r struct {
			Current struct {
				T float64 `json:"temperature_2m"`
				C int     `json:"weather_code"`
			} `json:"current"`
		}
		u := "https://api.open-meteo.com/v1/forecast?current=temperature_2m,weather_code&latitude=" + floatStr(lat) + "&longitude=" + floatStr(lon)
		if !getJSON(cl, u, &r) {
			return
		}
		f.mu.Lock()
		f.lat, f.lon, f.city = lat, lon, city
		okk = true
		f.w = Weather{OK: true, Temp: r.Current.T, Code: r.Current.C}
		f.mu.Unlock()
	}()
}

func getJSON(cl *http.Client, u string, v interface{}) bool {
	resp, err := cl.Get(u)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200 && json.NewDecoder(resp.Body).Decode(v) == nil
}
