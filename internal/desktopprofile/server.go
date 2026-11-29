// Package desktopprofile owns opt-in local heap and CPU capture. It never
// imports net/http/pprof or changes the process-wide HTTP mux.
package desktopprofile

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strconv"
	"sync"
	"time"
)

const MaxCPUSeconds = 30

// CPU profiling belongs to the process, including when several Apps exist.
var cpuSlot = make(chan struct{}, 1)

type Config struct {
	Enabled   bool
	Directory string
}

type receipt struct {
	PID   int    `json:"pid"`
	URL   string `json:"url"`
	Token string `json:"token"`
}

type Server struct {
	server   *http.Server
	listener net.Listener
	path     string
	cancel   context.CancelFunc
	done     chan struct{}
	served   chan struct{}
	once     sync.Once
	mu       sync.Mutex
	closed   bool
	requests sync.WaitGroup
}

func Start(parent context.Context, cfg Config) (*Server, error) {
	return start(parent, cfg, net.Listen)
}

func start(parent context.Context, cfg Config, listen func(string, string) (net.Listener, error)) (*Server, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, fmt.Errorf("profile token: %w", err)
	}
	token := hex.EncodeToString(secret[:])
	listener, err := listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("profile listener: %w", err)
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Server{listener: listener, cancel: cancel, done: make(chan struct{}), served: make(chan struct{})}
	fail := func(err error) (*Server, error) { cancel(); listener.Close(); return nil, err }
	if err := os.MkdirAll(cfg.Directory, 0700); err != nil {
		return fail(fmt.Errorf("profile receipt directory: %w", err))
	}
	// The filename nonce is independent of the bearer token and may be logged.
	s.path = filepath.Join(cfg.Directory, fmt.Sprintf("desktop-profile-%d-%s.json", os.Getpid(), rand.Text()))
	f, err := createPrivateReceipt(s.path)
	if err != nil {
		return fail(fmt.Errorf("profile receipt: %w", err))
	}
	err = json.NewEncoder(f).Encode(receipt{PID: os.Getpid(), URL: "http://" + listener.Addr().String(), Token: token})
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		os.Remove(s.path)
		if err == nil {
			err = closeErr
		}
		return fail(fmt.Errorf("profile receipt write: %w", err))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/heap", heap)
	mux.HandleFunc("/debug/pprof/profile", cpu)
	s.server = &http.Server{Handler: s.protect(mux, listener.Addr().String(), token), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: (MaxCPUSeconds + 5) * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 4096,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() { _ = s.server.Serve(listener); close(s.served); s.Close() }()
	go func() {
		select {
		case <-parent.Done():
			s.Close()
		case <-s.done:
		}
	}()
	return s, nil
}

func (s *Server) ReceiptPath() string { return s.path }

func (s *Server) Close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.cancel()
		s.mu.Unlock()
		_ = s.server.Close()
		<-s.served
		s.requests.Wait()
		_ = os.Remove(s.path)
		close(s.done)
	})
}

func (s *Server) protect(next http.Handler, host, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			http.Error(w, "profiling stopped", http.StatusServiceUnavailable)
			return
		}
		s.requests.Add(1)
		s.mu.Unlock()
		defer s.requests.Done()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != host || len(r.Header.Values("Origin")) > 0 || len(r.Header.Values("Referer")) > 0 || len(r.Header.Values("Sec-Fetch-Site")) > 0 || len(r.Header.Values("Sec-Fetch-Mode")) > 0 || len(r.Header.Values("Sec-Fetch-Dest")) > 0 {
			http.Error(w, "local non-browser requests only", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "bearer token required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func heap(w http.ResponseWriter, r *http.Request) {
	// No GC option, including gc=0, is admitted. Lookup.WriteTo does not
	// request a collection; the profile retains its normal GC-timing limits.
	if r.URL.RawQuery != "" {
		http.Error(w, "heap query options are refused; forced GC is unavailable", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="heap.pb.gz"`)
	_ = pprof.Lookup("heap").WriteTo(w, 0)
}

func cpu(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	seconds := 10
	if err == nil {
		for key, values := range query {
			if key != "seconds" || len(values) != 1 {
				err = fmt.Errorf("unsupported query")
				break
			}
			seconds, err = strconv.Atoi(values[0])
			if err != nil {
				break
			}
		}
	}
	if err != nil || seconds < 1 || seconds > MaxCPUSeconds {
		http.Error(w, "seconds must be one integer from 1 to 30; other options are refused", http.StatusBadRequest)
		return
	}
	select {
	case cpuSlot <- struct{}{}:
		defer func() { <-cpuSlot }()
	default:
		http.Error(w, "CPU capture is already running", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="cpu.pb.gz"`)
	if err := pprof.StartCPUProfile(w); err != nil {
		http.Error(w, "CPU profiling is already active or unavailable", http.StatusConflict)
		return
	}
	timer := time.NewTimer(time.Duration(seconds) * time.Second)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-r.Context().Done():
	}
	pprof.StopCPUProfile()
}
