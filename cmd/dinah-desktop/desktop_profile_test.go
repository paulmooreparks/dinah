package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDesktopProfileSettingAndLifetime(t *testing.T) {
	old := configOverride
	configOverride = t.TempDir()
	t.Cleanup(func() { configOverride = old })
	a := &App{}
	for _, value := range []string{"", "0", "false"} {
		t.Setenv(product.EnvPrefix+"DESKTOP_PROFILE", value)
		if err := a.startDesktopProfile(context.Background()); err != nil {
			t.Fatal(err)
		}
		if a.profileServer != nil {
			t.Fatal("disabled App started profiling")
		}
	}
	t.Setenv(product.EnvPrefix+"DESKTOP_PROFILE", "invalid")
	if err := a.startDesktopProfile(context.Background()); err == nil {
		t.Fatal("invalid setting accepted")
	}
	if a.profileServer != nil {
		t.Fatal("invalid setting opened profiling")
	}
	t.Setenv(product.EnvPrefix+"DESKTOP_PROFILE", "1")
	if err := a.startDesktopProfile(context.Background()); err != nil {
		t.Fatal(err)
	}
	if a.profileServer == nil {
		t.Fatal("enabled setting did not start profiling")
	}
	path := a.profileServer.ReceiptPath()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var receipt struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &receipt); err != nil {
		t.Fatal(err)
	}
	diagnostic, err := json.Marshal(diagnosticsRuntime())
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Token == "" || strings.Contains(string(diagnostic), receipt.Token) {
		t.Fatal("diagnostics expose the profiling token")
	}
	a.closeDesktopProfile()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("App did not remove receipt: %v", err)
	}
	if err := a.startDesktopProfile(context.Background()); err == nil {
		t.Fatal("closed App restarted profiler")
	}
}

func TestDesktopProfileDoesNotRegisterGlobalRoutes(t *testing.T) {
	for _, path := range []string{"/debug/pprof/", "/debug/pprof/heap", "/debug/pprof/profile", "/debug/pprof/cmdline"} {
		w := httptest.NewRecorder()
		http.DefaultServeMux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatalf("DefaultServeMux exposes %s: %d", path, w.Code)
		}
	}
}
