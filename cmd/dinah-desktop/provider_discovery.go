package main

import (
	"errors"
	"os"
	"sync"

	"studio/internal/agents"
)

// ProviderDiscovery is the settings-file key providerDiscovery. It is read
// from the file and has no control in Settings. See
// docs/design/provider-discovery-scope.md.
//
//	absent                  no limit: every provider is offered and found by
//	                        the usual search
//	present                 only the listed providers are offered, and only
//	                        the listed folders are searched for their programs
//	present, empty lists    no provider is offered, nothing is searched and
//	                        nothing is started; there is no fallback to the
//	                        usual search
//
// A present key with a missing "folders" or "providers" list is the same as
// that list being empty.
type ProviderDiscovery struct {
	// Folders are the absolute folders searched for a provider's program.
	// Neither the process's search path, the account's current one, the
	// install folders nor the registry is read while the key is present.
	Folders []string `json:"folders"`
	// Providers are the providers offered. A provider that is not listed is
	// refused before any search, probe or network request is made for it.
	Providers []string `json:"providers"`
}

// providerDiscovery is a copy of the setting, so that a search can run without
// the settings lock. It is nil when the key is absent.
//
// A window under test, which says so with the shell-entry variable, has no usual
// search: with the key absent it is the same as a present key with empty lists, so
// no provider is offered, nothing is searched for, the person's install folders, the
// account's search path and the registry are not read, and no program is started to
// judge it. A test reaches a provider only through a key that lists its folders.
func (a *App) providerDiscovery() *ProviderDiscovery {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.settings.ProviderDiscovery == nil {
		if os.Getenv(product.ShellEntryVar()) != "" {
			underTestNoDiscovery.Do(func() {
				logf("provider", "info", "this window is under test and the providerDiscovery setting is not set, so no provider is offered or searched for")
			})
			return &ProviderDiscovery{}
		}
		return nil
	}
	return &ProviderDiscovery{
		Folders:   append([]string{}, a.settings.ProviderDiscovery.Folders...),
		Providers: append([]string{}, a.settings.ProviderDiscovery.Providers...),
	}
}

// Scope is what each search takes as its parameter: nil when the key is
// absent, and a scope of the listed folders when it is present.
func (d *ProviderDiscovery) Scope() *agents.Scope {
	if d == nil {
		return nil
	}
	return &agents.Scope{Folders: d.Folders}
}

// Offers says whether a provider may be searched for, probed or started.
func (d *ProviderDiscovery) Offers(id string) bool {
	if d == nil {
		return true
	}
	for _, p := range d.Providers {
		if p == id {
			return true
		}
	}
	return false
}

// providerOffered says whether the provider may be probed at all. A path that
// reaches the network, such as Ollama's, asks this first.
func (a *App) providerOffered(id string) bool { return a.providerDiscovery().Offers(id) }

// checkOverride checks a program the person chose. Under a scope it must also
// lie inside one of the scope's folders, so that an explicit choice cannot
// reach outside the limit. It never starts the program.
func checkOverride(path string, scope *agents.Scope) (string, error) {
	found, err := agents.CheckExecutable(path)
	if err != nil {
		return found, err
	}
	if !scope.Contains(found) {
		return "", errors.New("the program is outside the provider search folders")
	}
	return found, nil
}

// desktopHint reads the registry's list of installed programs for the message
// about a missing Devin. A scope forbids the registry, so it gives no hint.
func desktopHint(scope *agents.Scope) string {
	if scope != nil {
		return ""
	}
	return devinDesktopOf()
}

// devinDesktopOf is the registry read; a test replaces it to see whether a
// search made it.
var devinDesktopOf = agents.DevinDesktop

// underTestNoDiscovery makes the log say once that a window under test has no
// provider because its discovery setting is absent.
var underTestNoDiscovery sync.Once
