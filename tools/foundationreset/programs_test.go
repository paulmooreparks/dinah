package foundationreset_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	extension "github.com/paulmooreparks/dinah-extension-go"
	"studio/internal/claudeagent"
)

func seedProgramExtension(t *testing.T, profile string) {
	t.Helper()
	root := filepath.Join(profile, "extensions", "example.ext", "1.2.3")
	m := extension.Manifest{ID: "example.ext", Version: "1.2.3", Contract: 1, Title: "Invented extension", Publisher: extension.Publisher{Name: "Fixture"}, Backends: map[string]string{"windows": "backend.exe"}, Actions: []extension.Action{{Name: "status", Title: "Status", Replay: "pure", InputSchema: json.RawMessage(`{"type":"object"}`), OutputSchema: json.RawMessage(`{"type":"object"}`)}}}
	data, _ := json.Marshal(m)
	writeFile(t, filepath.Join(root, extension.ManifestFile), string(data))
	writeFile(t, filepath.Join(root, "backend.exe"), "invented program bytes")
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	signed, err := extension.Sign(root, key)
	if err != nil {
		t.Fatal(err)
	}
	registry, _ := json.Marshal(map[string]any{m.ID: map[string]any{"manifest": signed, "origin": "fixture", "enabled": true}})
	writeFile(t, filepath.Join(profile, "extensions", "registry.json"), string(registry))
}

func programFixture(t *testing.T) (string, string, string) {
	t.Helper()
	base, err := os.MkdirTemp("", "dinah-reset-program-fixture-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("preserved invented fixture: %s", base)
	profile, backup := filepath.Join(base, "profile"), filepath.Join(base, "backup")
	if err := os.MkdirAll(profile, 0700); err != nil {
		t.Fatal(err)
	}
	return base, profile, backup
}

func seedClaudeProgram(t *testing.T, profile string) string {
	t.Helper()
	root := claudeagent.Dir(profile)
	dep := map[string]any{claudeagent.Package: claudeagent.Version}
	meta, _ := json.Marshal(map[string]any{"dependencies": dep})
	writeFile(t, filepath.Join(root, "package.json"), string(meta))
	lock, _ := json.Marshal(map[string]any{"lockfileVersion": 3, "requires": true, "packages": map[string]any{
		"":                                    map[string]any{"dependencies": dep},
		"node_modules/" + claudeagent.Package: map[string]any{"version": claudeagent.Version, "bin": map[string]any{"claude-agent-acp": "dist/index.js"}},
		"node_modules/fixture-sdk":            map[string]any{"version": "1.0.0"},
		"node_modules/fixture-sdk/node_modules/nested-fixture": map[string]any{"version": "2.0.0"},
		"node_modules/optional-platform-fixture":               map[string]any{"version": "3.0.0", "optional": true},
	}})
	writeFile(t, filepath.Join(root, "package-lock.json"), string(lock))
	adapter, _ := json.Marshal(map[string]any{"name": claudeagent.Package, "version": claudeagent.Version, "engines": map[string]string{"node": ">=22"}, "bin": map[string]string{"claude-agent-acp": "dist/index.js"}})
	writeFile(t, filepath.Join(root, "node_modules", "@agentclientprotocol", "claude-agent-acp", "package.json"), string(adapter))
	writeFile(t, claudeagent.Entry(profile), `const readline=require('node:readline');const value=require('fixture-sdk');readline.createInterface({input:process.stdin}).on('line',line=>{const m=JSON.parse(line);if(m.id!==undefined)process.stdout.write(JSON.stringify({jsonrpc:'2.0',id:m.id,result:{protocolVersion:1,fixture:value}})+'\n');});`)
	writeFile(t, filepath.Join(root, "node_modules", "fixture-sdk", "package.json"), `{"name":"fixture-sdk","version":"1.0.0","main":"index.js"}`)
	writeFile(t, filepath.Join(root, "node_modules", "fixture-sdk", "index.js"), `module.exports=require('nested-fixture');`)
	writeFile(t, filepath.Join(root, "node_modules", "fixture-sdk", "node_modules", "nested-fixture", "package.json"), `{"name":"nested-fixture","version":"2.0.0","main":"index.js"}`)
	writeFile(t, filepath.Join(root, "node_modules", "fixture-sdk", "node_modules", "nested-fixture", "index.js"), `module.exports='invented adapter response';`)
	writeFile(t, filepath.Join(root, "node_modules", ".bin", "claude-agent-acp.cmd"), "invented declared command shim")
	return root
}

func runProgramReset(t *testing.T, profile, backup string) (string, error) {
	t.Helper()
	return runScript(t, "-Action", "Reset", "-ProfilePath", profile, "-BackupPath", backup, "-WatchedProcessNames", "dinah-reset-test-sentinel")
}

func TestResetProgramPackagesAndNormalAdapterLaunch(t *testing.T) {
	base, profile, backup := programFixture(t)
	root := seedClaudeProgram(t, profile)
	seedProgramExtension(t, profile)
	for _, name := range []string{"settings.json", "credentials.json", "sessions/private.json", "logs/private.log"} {
		writeFile(t, filepath.Join(root, name), "excluded invented state")
	}
	writeFile(t, filepath.Join(profile, "claude-agent-acp", "0.100.0", "private.json"), "excluded old version")
	writeFile(t, filepath.Join(root, "node_modules", "unlisted-data", "credential.json"), "excluded unlisted module")
	writeFile(t, filepath.Join(root, "node_modules", ".bin", "unused.cmd"), "excluded npm shim")
	writeFile(t, filepath.Join(profile, "extensions", "example.ext", "1.2.3", "runtime-data.json"), "excluded unsigned data")
	for _, name := range []string{"native-runtime", "ollama", "applets", "extension-keys", "extension-downloads", "bin", "lib"} {
		writeFile(t, filepath.Join(profile, name, "private.json"), "excluded invented state")
	}
	before := snapshotDir(t, profile)
	if out, err := runProgramReset(t, profile, backup); err != nil {
		t.Fatalf("reset: %v\n%s", err, out)
	}
	if !reflect.DeepEqual(before, snapshotDir(t, backup)) {
		t.Fatal("backup changed during program seeding")
	}
	if !claudeagent.Installed(profile) || claudeagent.InUse(profile, "") != claudeagent.Version {
		t.Fatal("normal Claude adapter detection did not find the seeded pin")
	}
	if _, err := os.Stat(filepath.Join(claudeagent.Dir(profile), "node_modules", ".bin", "claude-agent-acp.cmd")); err != nil {
		t.Fatal("declared program shim was not preserved:", err)
	}
	if _, err := extension.Verify(filepath.Join(profile, "extensions", "example.ext", "1.2.3")); err != nil {
		t.Fatalf("seeded extension did not pass the normal signed-package verifier: %v", err)
	}
	for rel := range snapshotDir(t, profile) {
		if strings.Contains(rel, "private") || strings.Contains(rel, "credentials") || strings.Contains(rel, "unlisted") || strings.Contains(rel, "unused.cmd") || strings.Contains(rel, "runtime-data") || strings.Contains(rel, "0.100.0") {
			t.Fatalf("non-program state was copied: %s", rel)
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := claudeagent.Start(node, profile, base, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var response struct {
		Fixture string `json:"fixture"`
	}
	if err = conn.Call(ctx, "initialize", map[string]any{}, &response); err != nil || response.Fixture != "invented adapter response" {
		t.Fatalf("normal launch route: %v (%+v)", err, response)
	}
}

func TestResetProgramMetadataRefusalPreservesBackupAndNoMarker(t *testing.T) {
	for _, scenario := range []string{"wrong-pin", "missing-entry", "wrong-bin", "missing-dependency", "lock-path-escape", "credential-url", "optional-credential-url", "extension-hash", "extension-path-escape", "extension-registry-secret", "extension-metadata", "extension-missing-backend", "extension-id-case"} {
		t.Run(scenario, func(t *testing.T) {
			_, profile, backup := programFixture(t)
			root := seedClaudeProgram(t, profile)
			seedProgramExtension(t, profile)
			mutate := func(path string, edit func(map[string]any)) {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var value map[string]any
				if err = json.Unmarshal(data, &value); err != nil {
					t.Fatal(err)
				}
				edit(value)
				data, _ = json.Marshal(value)
				writeFile(t, path, string(data))
			}
			switch scenario {
			case "wrong-pin":
				mutate(filepath.Join(root, "package.json"), func(v map[string]any) { v["dependencies"].(map[string]any)[claudeagent.Package] = "0.0.0" })
			case "missing-entry":
				if err := os.Rename(claudeagent.Entry(profile), claudeagent.Entry(profile)+".preserved"); err != nil {
					t.Fatal(err)
				}
			case "wrong-bin":
				mutate(filepath.Join(root, "node_modules", "@agentclientprotocol", "claude-agent-acp", "package.json"), func(v map[string]any) { v["bin"].(map[string]any)["claude-agent-acp"] = "../private.json" })
			case "missing-dependency":
				if err := os.Rename(filepath.Join(root, "node_modules", "fixture-sdk"), filepath.Join(root, "dependency-preserved")); err != nil {
					t.Fatal(err)
				}
			case "lock-path-escape", "credential-url", "optional-credential-url":
				mutate(filepath.Join(root, "package-lock.json"), func(v map[string]any) {
					packages := v["packages"].(map[string]any)
					if scenario == "lock-path-escape" {
						packages["../private"] = map[string]any{"version": "1.0.0"}
					} else if scenario == "credential-url" {
						packages["node_modules/fixture-sdk"].(map[string]any)["resolved"] = "https://fixture:secret@example.invalid/package.tgz"
					} else {
						packages["node_modules/optional-platform-fixture"].(map[string]any)["resolved"] = "https://fixture:secret@example.invalid/package.tgz"
					}
				})
			case "extension-hash":
				writeFile(t, filepath.Join(profile, "extensions", "example.ext", "1.2.3", "backend.exe"), "modified program")
			case "extension-id-case":
				mutate(filepath.Join(profile, "extensions", "registry.json"), func(v map[string]any) { v["EXAMPLE.EXT"] = v["example.ext"]; delete(v, "example.ext") })
			case "extension-path-escape", "extension-registry-secret", "extension-metadata", "extension-missing-backend":
				mutate(filepath.Join(profile, "extensions", "registry.json"), func(v map[string]any) {
					entry := v["example.ext"].(map[string]any)
					if scenario == "extension-registry-secret" {
						entry["credentialToken"] = "invented secret"
					} else {
						manifest := entry["manifest"].(map[string]any)
						if scenario == "extension-path-escape" || scenario == "extension-missing-backend" {
							if scenario == "extension-missing-backend" {
								manifest["files"] = map[string]any{}
							} else {
								manifest["files"].(map[string]any)["../private"] = strings.Repeat("0", 64)
							}
							data, _ := json.Marshal(manifest)
							writeFile(t, filepath.Join(profile, "extensions", "example.ext", "1.2.3", extension.ManifestFile), string(data))
						} else {
							manifest["title"] = "changed metadata"
						}
					}
				})
			}
			before := snapshotDir(t, profile)
			out, err := runProgramReset(t, profile, backup)
			if err == nil {
				t.Fatalf("accepted invalid %s package: %s", scenario, out)
			}
			if !reflect.DeepEqual(before, snapshotDir(t, backup)) {
				t.Fatal("failed seed changed backup")
			}
			if _, err := os.Stat(filepath.Join(profile, "foundation-format.json")); !os.IsNotExist(err) {
				t.Fatal("failed seed published format marker")
			}
		})
	}
}

func TestResetProgramReparseRefusal(t *testing.T) {
	for _, scenario := range []string{"claude-dependency", "extension-payload"} {
		t.Run(scenario, func(t *testing.T) {
			base, profile, backup := programFixture(t)
			root := seedClaudeProgram(t, profile)
			seedProgramExtension(t, profile)
			outside := filepath.Join(base, "outside")
			writeFile(t, filepath.Join(outside, "private.json"), "unread invented external data")
			var link, target string
			if scenario == "claude-dependency" {
				link = filepath.Join(root, "node_modules", "fixture-sdk")
				target = outside
			} else {
				link = filepath.Join(profile, "extensions", "example.ext", "1.2.3", "backend.exe")
				target = filepath.Join(outside, "private.json")
			}
			if err := os.Rename(link, link+".preserved"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			before, external := snapshotDir(t, profile), snapshotDir(t, outside)
			out, err := runProgramReset(t, profile, backup)
			if err == nil || !strings.Contains(strings.ToLower(out), "reparse") {
				t.Fatalf("reparse not refused: %v\n%s", err, out)
			}
			if !reflect.DeepEqual(before, snapshotDir(t, backup)) || !reflect.DeepEqual(external, snapshotDir(t, outside)) {
				t.Fatal("reparse refusal changed preserved files")
			}
			if _, err := os.Stat(filepath.Join(profile, "foundation-format.json")); !os.IsNotExist(err) {
				t.Fatal("reparse seed published marker")
			}
		})
	}
}
