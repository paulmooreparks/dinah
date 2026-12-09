package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"studio/internal/agents"
)

// providerDiscoveryApp is a test app whose provider modules count the searches
// made for them and report the scope each was given.
func providerDiscoveryApp(t *testing.T, setting *ProviderDiscovery) (*App, map[string]int, map[string]*agents.Scope) {
	t.Helper()
	a, _ := providerTestApp(t)
	a.mu.Lock()
	a.settings.ProviderDiscovery = setting
	a.mu.Unlock()
	previous := a.providerModuleTable()
	modules := cloneProviderModules(previous)
	searches, scopes := map[string]int{}, map[string]*agents.Scope{}
	for id, module := range previous {
		module.Info = func(_ *App, p *AgentProviderInfo, _ []string, scope *agents.Scope) {
			searches[p.ID]++
			scopes[p.ID] = scope
			p.Installed, p.Available, p.Status = true, true, "detected"
		}
		modules[id] = module
	}
	a.providerModuleSnapshot.Store(&modules)
	return a, searches, scopes
}

// An absent key is no limit and a present key, even an empty one, is a limit.
func TestProviderDiscoverySettingAbsentAndPresentEmpty(t *testing.T) {
	var absent, empty, full Settings
	if err := json.Unmarshal([]byte(`{}`), &absent); err != nil || absent.ProviderDiscovery != nil {
		t.Fatalf("absent key = %+v, %v", absent.ProviderDiscovery, err)
	}
	if err := json.Unmarshal([]byte(`{"providerDiscovery":{}}`), &empty); err != nil || empty.ProviderDiscovery == nil {
		t.Fatalf("present empty key = %+v, %v", empty.ProviderDiscovery, err)
	}
	if err := json.Unmarshal([]byte(`{"providerDiscovery":{"folders":["C:/Tools"],"providers":["codex"]}}`), &full); err != nil || full.ProviderDiscovery == nil || !full.ProviderDiscovery.Offers("codex") || full.ProviderDiscovery.Offers("devin") {
		t.Fatalf("listed key = %+v, %v", full.ProviderDiscovery, err)
	}
	var none *ProviderDiscovery
	if !none.Offers("devin") || none.Scope() != nil {
		t.Fatal("an absent setting must offer every provider with no scope")
	}
	if got := empty.ProviderDiscovery; got.Offers("codex") || got.Scope() == nil || len(got.Scope().Folders) != 0 {
		t.Fatalf("a present empty setting must offer nothing and give an empty scope, not none: %+v", got)
	}
}

// With the key absent every provider is searched for, unscoped.
func TestProviderDiscoveryAbsentSearchesEveryProviderUnscoped(t *testing.T) {
	t.Setenv(product.ShellEntryVar(), "")
	a, searches, scopes := providerDiscoveryApp(t, nil)
	rows := a.AgentProviders()
	if len(rows) != len(product.Providers) {
		t.Fatalf("rows = %d, want %d", len(rows), len(product.Providers))
	}
	for _, id := range product.Providers {
		if searches[id] != 1 || scopes[id] != nil {
			t.Fatalf("%s searched %d times with scope %v", id, searches[id], scopes[id])
		}
	}
}

// A provider the key does not list is refused before any search, and a listed
// one is searched with the listed folders only.
func TestProviderDiscoveryRefusesUnlistedBeforeSearch(t *testing.T) {
	folder := t.TempDir()
	a, searches, scopes := providerDiscoveryApp(t, &ProviderDiscovery{Folders: []string{folder}, Providers: []string{"codex"}})
	for _, row := range a.AgentProviders() {
		if row.ID == "codex" {
			if !row.Available {
				t.Fatal("the listed provider was not searched")
			}
			continue
		}
		if row.Status != "disabled" || row.Installed || row.Available || row.Path != "" || row.StatusWords == "" {
			t.Fatalf("%s = %+v, want it refused as disabled", row.ID, row)
		}
	}
	if len(searches) != 1 || searches["codex"] != 1 {
		t.Fatalf("searches = %v, want codex only", searches)
	}
	if s := scopes["codex"]; s == nil || len(s.Folders) != 1 || s.Folders[0] != folder {
		t.Fatalf("codex was searched with scope %+v, want the listed folder", s)
	}
}

// A present key with empty lists offers nothing, searches nothing and does not
// fall back to the usual search.
func TestProviderDiscoveryPresentEmptySearchesNothing(t *testing.T) {
	a, searches, _ := providerDiscoveryApp(t, &ProviderDiscovery{})
	for _, row := range a.AgentProviders() {
		if row.Status != "disabled" || row.Available {
			t.Fatalf("%s = %+v, want it refused", row.ID, row)
		}
	}
	if len(searches) != 0 {
		t.Fatalf("searches = %v, want none", searches)
	}
	if got := a.providerInfoOf("codex"); got.Status != "disabled" || len(searches) != 0 {
		t.Fatalf("the single-provider lookup used for starting searched: %+v %v", got, searches)
	}
}

// A scope never reads the registry for the message about a missing Devin.
func TestProviderDiscoveryScopeSkipsTheRegistry(t *testing.T) {
	reads := 0
	saved := devinDesktopOf
	devinDesktopOf = func() string { reads++; return "Devin 1" }
	defer func() { devinDesktopOf = saved }()
	if desktopHint(&agents.Scope{}) != "" || reads != 0 {
		t.Fatalf("a scope read the registry (%d reads)", reads)
	}
	if desktopHint(nil) != "Devin 1" || reads != 1 {
		t.Fatal("the usual search no longer reads the registry, so this test shows nothing")
	}
	// Through the real Devin module: nothing is in the scope's folder.
	a, _ := providerTestApp(t)
	a.mu.Lock()
	a.settings.ProviderDiscovery = &ProviderDiscovery{Folders: []string{t.TempDir()}, Providers: []string{"devin"}}
	a.mu.Unlock()
	reads = 0
	row := a.providerInfoOf("devin")
	if row.Installed || reads != 0 {
		t.Fatalf("devin = %+v after %d registry reads", row, reads)
	}
}

// An explicit program choice cannot reach outside the folders, whether it is
// being saved or was saved before the key was added.
func TestProviderDiscoveryOverrideStaysInsideTheFolders(t *testing.T) {
	inside, outside := t.TempDir(), t.TempDir()
	write := func(dir string) string {
		p := filepath.Join(dir, "invented-agent.exe")
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	in, out := write(inside), write(outside)
	a, _ := providerTestApp(t)
	a.mu.Lock()
	a.settings.ProviderDiscovery = &ProviderDiscovery{Folders: []string{inside}, Providers: []string{"codex"}}
	a.mu.Unlock()
	if err := a.SetAgentExecutable("codex", out); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("saving a program outside the folders = %v", err)
	}
	if err := a.SetAgentExecutable("codex", in); err != nil {
		t.Fatalf("saving a program inside the folders = %v", err)
	}
	a.mu.Lock()
	a.settings.ProviderExecutables["codex"] = out
	a.mu.Unlock()
	if row := a.providerInfoOf("codex"); row.Status != "invalid-path" || row.Path != "" || row.Available {
		t.Fatalf("a saved program outside the folders was used: %+v", row)
	}
}

// Ollama is a network provider: unless the key offers it, no request reaches
// its endpoint from the search or the memory reading, and when the key offers
// it the request goes to the endpoint the host variable gives, here a local
// stand-in.
func TestProviderDiscoveryNetworkProbeOnlyWhenOffered(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"0.0.0-invented","models":[]}`))
	}))
	defer server.Close()
	t.Setenv("OLLAMA_HOST", strings.TrimPrefix(server.URL, "http://"))

	a, _ := providerTestApp(t)
	a.mu.Lock()
	a.settings.ProviderDiscovery = &ProviderDiscovery{Folders: []string{t.TempDir()}, Providers: []string{"codex"}}
	a.mu.Unlock()
	if row := a.providerInfoOf("ollama"); row.Status != "disabled" {
		t.Fatalf("ollama = %+v, want it refused", row)
	}
	if _, err := a.OllamaMemory(); err == nil {
		t.Fatal("the memory reading ran for a provider that is not offered")
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("%d requests reached the endpoint of a provider that is not offered", n)
	}

	a.mu.Lock()
	a.settings.ProviderDiscovery = &ProviderDiscovery{Providers: []string{"ollama"}}
	a.mu.Unlock()
	if row := a.providerInfoOf("ollama"); row.Status != "detected" {
		t.Fatalf("ollama = %+v, want it probed at the stand-in endpoint", row)
	}
	if hits.Load() == 0 {
		t.Fatal("an offered Ollama never reached its endpoint, so the zero above shows nothing")
	}
}

// A window under test, which says so with the shell-entry variable, treats an
// absent key as a key with empty lists: no provider is offered, none is searched
// for, and no path outside the given folders is read. The person's install folders
// and the account's search path are never reached unless a key lists them.
func TestAWindowUnderTestWithNoDiscoverySettingSearchesNothing(t *testing.T) {
	t.Setenv(product.ShellEntryVar(), filepath.Join(t.TempDir(), "entry"))
	a, searches, _ := providerDiscoveryApp(t, nil)
	if d := a.providerDiscovery(); d == nil || d.Offers("devin") || d.Scope() == nil || len(d.Scope().Folders) != 0 {
		t.Fatalf("an absent key under test must be an empty limit: %+v", d)
	}
	for _, p := range a.AgentProviders() {
		if p.Installed || p.Path != "" || p.Status != "disabled" {
			t.Fatalf("%s was found under test with no setting: %+v", p.ID, p)
		}
	}
	for id, n := range searches {
		if n != 0 {
			t.Fatalf("%s was searched for %d times under test with no setting", id, n)
		}
	}
	// A deliberate setting that lists a folder is the only way to reach a provider.
	folder := t.TempDir()
	a.mu.Lock()
	a.settings.ProviderDiscovery = &ProviderDiscovery{Folders: []string{folder}, Providers: []string{"devin"}}
	a.mu.Unlock()
	if d := a.providerDiscovery(); !d.Offers("devin") || len(d.Scope().Folders) != 1 || d.Scope().Folders[0] != folder {
		t.Fatalf("a listed setting must limit the search to its folders: %+v", d)
	}
}
