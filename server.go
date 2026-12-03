package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
)

//go:embed ui.html
var uiHTML []byte

type Server struct {
	cfg    *Config
	cmds   chan Cmd
	Token  string
	Port   int
	Fonts  func() []string
	Status func() map[string]interface{}
}

func NewServer(cfg *Config) *Server {
	b := make([]byte, 12)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	if t := os.Getenv("NOWBAR_TOKEN"); t != "" {
		tok = t
	}
	return &Server{cfg: cfg, cmds: make(chan Cmd, 32), Token: tok}
}

func (s *Server) URL() string { return fmt.Sprintf("http://127.0.0.1:%d/?t=%s", s.Port, s.Token) }

func (s *Server) Start() error {
	var ln net.Listener
	var err error
	for p := 47832; p < 47860; p++ {
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			s.Port = p
			break
		}
	}
	if ln == nil {
		return err
	}
	mux := http.NewServeMux()
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			host := r.Host
			if host != fmt.Sprintf("127.0.0.1:%d", s.Port) && host != fmt.Sprintf("localhost:%d", s.Port) {
				http.Error(w, "bad host", 403)
				return
			}
			t := r.Header.Get("X-T")
			if t == "" {
				t = r.URL.Query().Get("t")
			}
			if t != s.Token {
				http.Error(w, "forbidden", 403)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("/", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(uiHTML)
	}))
	mux.HandleFunc("/api/schema", guard(func(w http.ResponseWriter, r *http.Request) {
		fonts := []string{}
		if s.Fonts != nil {
			fonts = s.Fonts()
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"schema": schema, "values": s.cfg.Values(), "fonts": fonts})
	}))
	mux.HandleFunc("/api/status", guard(func(w http.ResponseWriter, r *http.Request) {
		st := map[string]interface{}{}
		if s.Status != nil {
			st = s.Status()
		}
		json.NewEncoder(w).Encode(st)
	}))
	mux.HandleFunc("/api/set", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "post", 405)
			return
		}
		var m map[string]interface{}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&m) != nil {
			http.Error(w, "bad json", 400)
			return
		}
		s.cfg.Set(m)
		json.NewEncoder(w).Encode(s.cfg.Values())
	}))
	mux.HandleFunc("/api/reset", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "post", 405)
			return
		}
		s.cfg.Reset(r.URL.Query().Get("section"))
		json.NewEncoder(w).Encode(s.cfg.Values())
	}))
	mux.HandleFunc("/api/cmd", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "post", 405)
			return
		}
		var c Cmd
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&c) != nil || strings.TrimSpace(c.Name) == "" {
			http.Error(w, "bad", 400)
			return
		}
		select {
		case s.cmds <- c:
		default:
		}
		w.Write([]byte("{}"))
	}))
	go http.Serve(ln, mux)
	return nil
}
