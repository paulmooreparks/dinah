package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"studio/internal/acp"
	"studio/internal/foundation"
)

type refusalEntry struct {
	Mode fs.FileMode
	Size int64
	Hash string
	Link string
}

func refusalInventory(t *testing.T, root string) map[string]refusalEntry {
	t.Helper()
	out := map[string]refusalEntry{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if os.IsNotExist(err) && path == root {
			return nil
		}
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		record := refusalEntry{Mode: info.Mode(), Size: info.Size()}
		if entry.Type()&os.ModeSymlink != 0 {
			record.Link, err = os.Readlink(path)
		} else if info.Mode().IsRegular() {
			file, e := os.Open(path)
			if e != nil {
				return e
			}
			hash := sha256.New()
			_, err = io.Copy(hash, file)
			closeErr := file.Close()
			if err == nil {
				err = closeErr
			}
			record.Hash = hex.EncodeToString(hash.Sum(nil))
		}
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = record
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The binary is built by the receiving runner with desktop,production tags.
// All fixtures and process data are confined to this test's temporary directory.
func TestFoundationProductionEntryRefusal(t *testing.T) {
	binary := os.Getenv("DINAH_FOUNDATION_REFUSAL_BINARY")
	if binary == "" {
		t.Skip("no owned production executable supplied")
	}
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"absent", "unmarked", "unsupported"} {
		t.Run(kind, func(t *testing.T) {
			sandbox := t.TempDir()
			profile := filepath.Join(sandbox, "selected-profile")
			for _, name := range []string{"user", "appdata", "local", "tmp"} {
				if err := os.Mkdir(filepath.Join(sandbox, name), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if kind != "absent" {
				for path, body := range map[string]string{"settings.json": "invented settings must remain unchanged", "conversations/keep.json": "invented original JSON bytes", "logs/keep.txt": "existing diagnostic bytes"} {
					path = filepath.Join(profile, filepath.FromSlash(path))
					if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(body), 0600); err != nil {
						t.Fatal(err)
					}
				}
				if kind == "unsupported" {
					if err := os.WriteFile(filepath.Join(profile, foundation.MarkerName), []byte("{\"format\":\"dinah-foundation\",\"version\":999}\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			before := refusalInventory(t, profile)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, binary)
			command.Dir = sandbox
			acp.HideWindow(command)
			for _, key := range []string{"SystemRoot", "WINDIR", "COMSPEC", "PATH"} {
				if value := os.Getenv(key); value != "" {
					command.Env = append(command.Env, key+"="+value)
				}
			}
			for key, value := range map[string]string{"USERPROFILE": filepath.Join(sandbox, "user"), "HOME": filepath.Join(sandbox, "user"), "APPDATA": filepath.Join(sandbox, "appdata"), "LOCALAPPDATA": filepath.Join(sandbox, "local"), "TEMP": filepath.Join(sandbox, "tmp"), "TMP": filepath.Join(sandbox, "tmp"), product.EnvPrefix + "HOME": profile, product.ShellEntryVar(): filepath.Join(sandbox, "entry.txt")} {
				command.Env = append(command.Env, key+"="+value)
			}
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("refusal process failed: %v", err)
			}
			if !strings.Contains(string(output), foundation.ErrProfileFormat.Error()) {
				t.Fatalf("normal entry did not report marker refusal: %s", output)
			}
			after := refusalInventory(t, profile)
			t.Logf("profile inventory before=%v after=%v", before, after)
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("refusal mutated profile inventory: before=%v after=%v", before, after)
			}
			if _, err := os.Stat(filepath.Join(sandbox, "entry.txt")); !os.IsNotExist(err) {
				t.Fatal("rejected profile started the shell", err)
			}
			if kind == "absent" {
				if _, err := os.Lstat(profile); !os.IsNotExist(err) {
					t.Fatal("absent profile was created", err)
				}
			}
		})
	}
}
