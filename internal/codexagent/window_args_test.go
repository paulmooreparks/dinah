package codexagent

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/places"
)

func TestWindowArgsOnlySuppressDefinedLegacyServer(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		defined    bool
	}{
		{"absent", "[mcp_servers.other]\ncommand='other'\n", false},
		{"defined", "[mcp_servers.dinah]\ncommand='legacy'\n[mcp_servers.other]\ncommand='other'\n", true},
		{"quoted", "[mcp_servers.\"dinah\"]\ncommand='legacy'\n", true},
		{"inline", "mcp_servers = { dinah = { command = 'legacy' } }\n", true},
		{"comment", "# [mcp_servers.dinah]\ntext='mcp_servers.dinah'\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("CODEX_HOME", home)
			file := filepath.Join(home, "config.toml")
			if err := os.WriteFile(file, []byte(tc.text), 0600); err != nil {
				t.Fatal(err)
			}
			args, err := WindowArgs()
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"app-server"}
			if tc.defined {
				want = append(want, "-c", "mcp_servers.dinah.enabled=false")
			}
			if !reflect.DeepEqual(args, want) {
				t.Fatalf("args=%q want=%q", args, want)
			}
			data, err := os.ReadFile(file)
			if err != nil || string(data) != tc.text {
				t.Fatal("user configuration changed")
			}
			config, err := mcpConfig([]any{map[string]string{"name": "dinah-bus", "command": "bus-helper"}, map[string]string{"name": "dinah-applets", "command": "applet-helper"}})
			if err != nil {
				t.Fatal(err)
			}
			servers := config["mcp_servers"].(map[string]any)
			if len(servers) != 2 || servers["dinah-bus"] == nil || servers["dinah-applets"] == nil {
				t.Fatal("managed servers changed")
			}
		})
	}
	t.Run("default-home", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("CODEX_HOME", "")
		if runtime.GOOS == "windows" {
			t.Setenv("USERPROFILE", home)
		} else {
			t.Setenv("HOME", home)
		}
		if err := os.Mkdir(filepath.Join(home, ".codex"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("[mcp_servers.dinah]\ncommand='legacy'\n"), 0600); err != nil {
			t.Fatal(err)
		}
		args, err := WindowArgs()
		if err != nil || len(args) != 3 {
			t.Fatalf("%q %v", args, err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		t.Setenv("CODEX_HOME", t.TempDir())
		args, err := WindowArgs()
		if err != nil || !reflect.DeepEqual(args, []string{"app-server"}) {
			t.Fatalf("%q %v", args, err)
		}
	})
	t.Run("invalid", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "config.toml")
		os.WriteFile(file, []byte("private = ["), 0600)
		_, err := windowArgsFromConfig(file)
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("invalid config must fail without including its contents")
		}
	})
}

// The isolated installed CLI verifies documented config inheritance without a
// model turn, credentials, or any read of the person's configuration.
func TestWindowArgsInstalledConfigInheritance(t *testing.T) {
	if os.Getenv("DINAH_CODEX_SMOKE") != "1" {
		t.Skip("set DINAH_CODEX_SMOKE=1 for the isolated installed CLI check")
	}
	executable, err := places.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	for _, defined := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "defined"}[defined], func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("CODEX_HOME", home)
			t.Setenv("OPENAI_API_KEY", "")
			t.Setenv("CODEX_API_KEY", "")
			text := "[mcp_servers.other]\ncommand='unstarted-external'\n[mcp_servers.dinah-bus]\ncommand='unstarted-bus'\n[mcp_servers.dinah-applets]\ncommand='unstarted-applet'\n"
			if defined {
				text += "[mcp_servers.dinah]\ncommand='unstarted-legacy'\n"
			}
			file := filepath.Join(home, "config.toml")
			if err := os.WriteFile(file, []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
			args, err := WindowArgs()
			if err != nil {
				t.Fatal(err)
			}
			c, err := Start(executable, args, t.TempDir(), &testHandler{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if err = c.Call(ctx, "initialize", acp.InitializeParams{ProtocolVersion: 1}, nil); err != nil {
				t.Fatal(err)
			}
			var effective struct {
				Config struct {
					Servers map[string]map[string]any `json:"mcp_servers"`
				} `json:"config"`
			}
			if err = c.Conn.Call(ctx, "config/read", map[string]any{"cwd": t.TempDir(), "includeLayers": false}, &effective); err != nil {
				t.Fatal(err)
			}
			for name, command := range map[string]string{"other": "unstarted-external", "dinah-bus": "unstarted-bus", "dinah-applets": "unstarted-applet"} {
				if effective.Config.Servers[name]["command"] != command || effective.Config.Servers[name]["enabled"] == false {
					t.Fatalf("server %s changed", name)
				}
			}
			legacy, exists := effective.Config.Servers["dinah"]
			if exists != defined || (defined && legacy["enabled"] != false) {
				t.Fatal("legacy suppression did not match definition")
			}
			data, err := os.ReadFile(file)
			if err != nil || string(data) != text {
				t.Fatal("user configuration changed")
			}
		})
	}
}
