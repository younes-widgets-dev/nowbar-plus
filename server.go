package main

import (
	"bufio"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html
var uiHTML []byte

// Tiny HTTP server (no net/http) that only runs while the settings page is in use.
type Server struct {
	cfg    *Config
	cmds   chan Cmd
	Token  string
	Port   int
	Fonts  func() []string
	Status func() map[string]interface{}

	mu   sync.Mutex
	ln   net.Listener
	last time.Time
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

// Start is kept for the preview tool; it runs the server until Stop.
func (s *Server) Start() error { return s.EnsureRunning() }

func (s *Server) EnsureRunning() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = time.Now()
	if s.ln != nil {
		return nil
	}
	var err error
	for p := 47832; p < 47860; p++ {
		var ln net.Listener
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			s.ln, s.Port = ln, p
			go s.accept(ln)
			go s.reaper(ln)
			return nil
		}
	}
	return err
}

func (s *Server) reaper(ln net.Listener) {
	for {
		time.Sleep(30 * time.Second)
		s.mu.Lock()
		stop := s.ln == ln && time.Since(s.last) > 5*time.Minute && os.Getenv("NOWBAR_TOKEN") == ""
		if stop {
			s.ln = nil
		}
		gone := s.ln != ln
		s.mu.Unlock()
		if stop {
			ln.Close()
			freeMem()
		}
		if gone {
			return
		}
	}
}

func (s *Server) accept(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go s.serve(c)
	}
}

func reply(c net.Conn, code int, ctype string, body []byte) {
	st := map[int]string{200: "OK", 400: "Bad Request", 403: "Forbidden", 404: "Not Found", 405: "Method Not Allowed"}[code]
	fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: %s\r\nContent-Length: %d\r\nCache-Control: no-store\r\nConnection: close\r\n\r\n", code, st, ctype, len(body))
	c.Write(body)
}

func (s *Server) serve(c net.Conn) {
	defer c.Close()
	defer func() { recover() }()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReaderSize(c, 4096)
	line, err := br.ReadString('\n')
	if err != nil {
		return
	}
	parts := strings.Fields(line)
	if len(parts) < 2 {
		return
	}
	method, target := parts[0], parts[1]
	hdr := map[string]string{}
	for i := 0; i < 40; i++ {
		l, err := br.ReadString('\n')
		if err != nil {
			return
		}
		l = strings.TrimRight(l, "\r\n")
		if l == "" {
			break
		}
		if k, v, ok := strings.Cut(l, ":"); ok {
			hdr[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	var body []byte
	if n, _ := strconv.Atoi(hdr["content-length"]); n > 0 {
		if n > 1<<16 {
			reply(c, 400, "text/plain", []byte("too big"))
			return
		}
		body = make([]byte, n)
		if _, err := io.ReadFull(br, body); err != nil {
			return
		}
	}
	host := hdr["host"]
	if host != fmt.Sprintf("127.0.0.1:%d", s.Port) && host != fmt.Sprintf("localhost:%d", s.Port) {
		reply(c, 403, "text/plain", []byte("bad host"))
		return
	}
	u, err := url.ParseRequestURI(target)
	if err != nil {
		reply(c, 400, "text/plain", nil)
		return
	}
	t := hdr["x-t"]
	if t == "" {
		t = u.Query().Get("t")
	}
	if t != s.Token {
		reply(c, 403, "text/plain", []byte("forbidden"))
		return
	}
	s.mu.Lock()
	s.last = time.Now()
	s.mu.Unlock()
	js := func(v interface{}) { b, _ := json.Marshal(v); reply(c, 200, "application/json", b) }
	switch u.Path {
	case "/":
		reply(c, 200, "text/html; charset=utf-8", uiHTML)
	case "/api/schema":
		fonts := []string{}
		if s.Fonts != nil {
			fonts = s.Fonts()
		}
		js(map[string]interface{}{"schema": schema, "values": s.cfg.Values(), "fonts": fonts})
	case "/api/status":
		st := map[string]interface{}{"ok": true}
		if s.Status != nil {
			st = s.Status()
		}
		js(st)
	case "/api/set":
		var m map[string]interface{}
		if method != "POST" || json.Unmarshal(body, &m) != nil {
			reply(c, 400, "text/plain", []byte("bad"))
			return
		}
		s.cfg.Set(m)
		js(s.cfg.Values())
	case "/api/reset":
		if method != "POST" {
			reply(c, 405, "text/plain", nil)
			return
		}
		s.cfg.Reset(u.Query().Get("section"))
		js(s.cfg.Values())
	case "/api/cmd":
		var cm Cmd
		if method != "POST" || json.Unmarshal(body, &cm) != nil || strings.TrimSpace(cm.Name) == "" {
			reply(c, 400, "text/plain", []byte("bad"))
			return
		}
		select {
		case s.cmds <- cm:
		default:
		}
		js(map[string]interface{}{})
	default:
		reply(c, 404, "text/plain", []byte("not found"))
	}
}
