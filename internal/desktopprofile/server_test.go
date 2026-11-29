package desktopprofile

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func startFixture(t *testing.T) (*Server, receipt) {
	t.Helper()
	s, err := Start(context.Background(), Config{Enabled: true, Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	data, err := os.ReadFile(s.ReceiptPath())
	if err != nil {
		t.Fatal(err)
	}
	var r receipt
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	return s, r
}

func getProfile(t *testing.T, r receipt, path, token string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, r.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestDisabledCreatesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent")
	s, err := start(context.Background(), Config{Directory: dir}, func(string, string) (net.Listener, error) {
		t.Fatal("disabled setting opened a listener")
		return nil, nil
	})
	if err != nil || s != nil {
		t.Fatalf("disabled: server=%v err=%v", s, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("disabled touched receipt directory: %v", err)
	}
}

func TestPrivateRoutesAndAuthentication(t *testing.T) {
	s, r := startFixture(t)
	host, _, err := net.SplitHostPort(strings.TrimPrefix(r.URL, "http://"))
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("not IPv4 loopback: %q %v", host, err)
	}
	if len(r.Token) < 32 {
		t.Fatal("token is too short")
	}
	for _, token := range []string{"", "incorrect"} {
		if got := getProfile(t, r, "/debug/pprof/heap", token).StatusCode; got != http.StatusUnauthorized {
			t.Fatalf("unauthenticated status %d", got)
		}
	}
	for _, path := range []string{"/debug/pprof/", "/debug/pprof/cmdline", "/debug/pprof/trace", "/debug/pprof/goroutine"} {
		if got := getProfile(t, r, path, r.Token).StatusCode; got != http.StatusNotFound {
			t.Fatalf("unexpected route %s: %d", path, got)
		}
	}
	for _, path := range []string{"/debug/pprof/", "/debug/pprof/heap", "/debug/pprof/profile", "/debug/pprof/cmdline"} {
		w := httptest.NewRecorder()
		http.DefaultServeMux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("global mux exposes %s: %d", path, w.Code)
		}
	}
	for _, change := range []func(*http.Request){
		func(req *http.Request) { req.Host = "foreign.example" },
		func(req *http.Request) { req.Header.Set("Origin", "http://127.0.0.1") },
		func(req *http.Request) { req.Header.Set("Sec-Fetch-Site", "same-origin") },
		func(req *http.Request) { req.Method = "POST" },
	} {
		req := httptest.NewRequest("GET", r.URL+"/debug/pprof/heap", nil)
		req.Header.Set("Authorization", "Bearer "+r.Token)
		change(req)
		w := httptest.NewRecorder()
		s.server.Handler.ServeHTTP(w, req)
		if w.Code < 400 {
			t.Fatalf("unsafe request accepted: %d", w.Code)
		}
	}
}

func TestHeapNeverForcesGC(t *testing.T) {
	_, r := startFixture(t)
	for _, query := range []string{"?gc=1", "?gc=0", "?debug=1", "?seconds=1"} {
		if got := getProfile(t, r, "/debug/pprof/heap"+query, r.Token).StatusCode; got != http.StatusBadRequest {
			t.Fatalf("query accepted %s: %d", query, got)
		}
	}
	previous := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(previous)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	resp := getProfile(t, r, "/debug/pprof/heap", r.Token)
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if resp.StatusCode != 200 || len(data) < 2 || data[0] != 0x1f || data[1] != 0x8b {
		t.Fatalf("invalid heap profile: status %d length %d", resp.StatusCode, len(data))
	}
	if after.NumGC != before.NumGC {
		t.Fatalf("heap forced GC: %d -> %d", before.NumGC, after.NumGC)
	}
	if out := os.Getenv("DESKTOP_PROFILE_TEST_OUT"); out != "" {
		if err := os.WriteFile(filepath.Join(out, "heap.pb.gz"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCPUBoundsBusyAndShutdown(t *testing.T) {
	s, r := startFixture(t)
	for _, query := range []string{"?seconds=0", "?seconds=31", "?seconds=-1", "?seconds=no", "?seconds=1&seconds=2", "?gc=1"} {
		if got := getProfile(t, r, "/debug/pprof/profile"+query, r.Token).StatusCode; got != http.StatusBadRequest {
			t.Fatalf("bad CPU query %s status %d", query, got)
		}
	}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		req, _ := http.NewRequest("GET", r.URL+"/debug/pprof/profile?seconds=30", nil)
		req.Header.Set("Authorization", "Bearer "+r.Token)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(time.Millisecond)
	defer poll.Stop()
	for len(cpuSlot) == 0 {
		select {
		case <-deadline.C:
			t.Fatal("CPU request did not start")
		case <-poll.C:
		}
	}
	if got := getProfile(t, r, "/debug/pprof/profile?seconds=1", r.Token).StatusCode; got != http.StatusConflict {
		t.Fatalf("second CPU status %d", got)
	}
	path := s.ReceiptPath()
	s.Close()
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown left capture running")
	}
	if len(cpuSlot) != 0 {
		t.Fatal("CPU slot retained after shutdown")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("receipt retained after shutdown: %v", err)
	}
	conn, err := net.DialTimeout("tcp", strings.TrimPrefix(r.URL, "http://"), time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("listener survived shutdown")
	}
}

func TestCPUProfileAndTokenRotation(t *testing.T) {
	s, first := startFixture(t)
	stop := make(chan struct{})
	finished := make(chan [32]byte, 1)
	go func() {
		var sum [32]byte
		for {
			select {
			case <-stop:
				finished <- sum
				return
			default:
				sum = sha256.Sum256(sum[:])
			}
		}
	}()
	resp := getProfile(t, first, "/debug/pprof/profile?seconds=1", first.Token)
	data, err := io.ReadAll(resp.Body)
	close(stop)
	<-finished
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || len(data) < 2 || data[0] != 0x1f || data[1] != 0x8b {
		t.Fatalf("invalid CPU profile: status %d length %d", resp.StatusCode, len(data))
	}
	if out := os.Getenv("DESKTOP_PROFILE_TEST_OUT"); out != "" {
		if err := os.WriteFile(filepath.Join(out, "cpu.pb.gz"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	_, second := startFixture(t)
	if first.Token == second.Token {
		t.Fatal("token reused")
	}
}

func TestReceiptFailureAndParentCancellation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	var opened net.Listener
	if s, err := start(context.Background(), Config{Enabled: true, Directory: file}, func(network, address string) (net.Listener, error) {
		var err error
		opened, err = net.Listen(network, address)
		return opened, err
	}); err == nil || s != nil {
		if s != nil {
			s.Close()
		}
		t.Fatal("receipt failure accepted")
	}
	conn, err := net.DialTimeout("tcp", opened.Addr().String(), time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("receipt failure leaked listener")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s, err := Start(ctx, Config{Enabled: true, Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-s.done:
	case <-time.After(3 * time.Second):
		t.Fatal("parent cancellation did not close service")
	}
}
