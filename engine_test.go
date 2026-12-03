package main

import (
	"testing"
	"time"
)

func TestEngine(t *testing.T) {
	cfg := NewConfig("")
	now := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
	e := NewEngine(now)
	in := Inputs{Now: now, VolKnown: true, Vol: 40, BattKnown: true, Batt: 50, AC: false, Weather: Weather{OK: true, Temp: 20, Icon: "sun"}}
	e.Update(in, cfg)
	if c := e.Current(in, cfg); c.Kind != "idle" || c.Right != "20°" {
		t.Fatal("idle", c)
	}
	in.Now = now.Add(time.Second)
	in.Vol = 45
	e.Update(in, cfg)
	if c := e.Current(in, cfg); c.Kind != "volume" || c.Right != "45%" {
		t.Fatal("vol", c)
	}
	in.Now = now.Add(5 * time.Second)
	e.Update(in, cfg)
	if c := e.Current(in, cfg); c.Kind != "idle" {
		t.Fatal("expire", c)
	}
	in.AC = true
	in.Now = now.Add(6 * time.Second)
	e.Update(in, cfg)
	if c := e.Current(in, cfg); c.Kind != "charging" {
		t.Fatal("chg", c)
	}
	in.Mic = true
	in.Now = now.Add(20 * time.Second)
	e.Update(in, cfg)
	if c := e.Current(in, cfg); c.Kind != "mic" {
		t.Fatal("mic", c)
	}
	in.Mic = false
	e.Command(Cmd{Name: "timer", Num: 1}, cfg, in.Now)
	in.Now = in.Now.Add(time.Second)
	e.Update(in, cfg)
	if c := e.Current(in, cfg); c.Kind != "timer" || c.Title != "01:00" && c.Title != "00:59" {
		t.Fatal("timer", c)
	}
	in.Now = in.Now.Add(61 * time.Second)
	e.Update(in, cfg)
	if c := e.Current(in, cfg); c.Kind != "timerend" || !e.Beep {
		t.Fatal("timerend", c)
	}
	in.AC = false
	in.Batt = 10
	in.Now = in.Now.Add(30 * time.Second)
	e.Update(in, cfg)
	if c := e.Current(in, cfg); c.Kind != "low" {
		t.Fatal("low", c)
	}
}
