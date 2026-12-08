package templateprep

import "sync"

// PreparationRole is a role of one of a workspace's teams, as preparation sees
// it. ID is the role's item ID, the one the inventory's team candidates and
// findings use; Lead is its lead's item ID, empty for a team's lead.
type PreparationRole struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Lead    string   `json:"lead,omitempty"`
	Directs []string `json:"directs,omitempty"`
	Remit   string   `json:"remit,omitempty"`
	// SettingsFrom says where the role's settings came from: SettingsFromChat,
	// SettingsFromSource, or empty when they were not resolved.
	SettingsFrom string `json:"settingsFrom,omitempty"`
}

const (
	// SettingsFromChat marks settings read from the role's own chat.
	SettingsFromChat = "chat"
	// SettingsFromSource marks settings a registered RoleSettingsSource gave.
	SettingsFromSource = "source"
)

// RoleSettings are a role's program, model and other settings.
type RoleSettings struct {
	Provider string
	Model    string
	Options  map[string]string
}

// RoleSettingsQuery asks for the settings of a role the window could not
// resolve: it has no chat, or its live chat has no program. Lead holds the
// lead's settings when the role has a lead whose settings were resolved.
type RoleSettingsQuery struct {
	RoleID string
	Title  string
	Lead   *RoleSettings
}

// RoleSettingsSource supplies settings for a role the window could not
// resolve, or reports false to leave it unresolved. It is called while the
// window reads its own state, so it must answer from the query alone and must
// not call back into the window.
type RoleSettingsSource func(RoleSettingsQuery) (RoleSettings, bool)

var roleSettings struct {
	mu     sync.Mutex
	source RoleSettingsSource
}

// RegisterRoleSettingsSource lets a product supply the settings of a team role
// the window could not resolve. There is at most one source; without one, such
// a role stays unresolved and its team cannot be selected.
func RegisterRoleSettingsSource(source RoleSettingsSource) {
	roleSettings.mu.Lock()
	defer roleSettings.mu.Unlock()
	if roleSettings.source != nil || source == nil {
		panic("templateprep: role settings source registered twice or nil")
	}
	roleSettings.source = source
}

// UnresolvedRoleSettings asks the registered source, if any.
func UnresolvedRoleSettings(q RoleSettingsQuery) (RoleSettings, bool) {
	roleSettings.mu.Lock()
	source := roleSettings.source
	roleSettings.mu.Unlock()
	if source == nil {
		return RoleSettings{}, false
	}
	return source(q)
}

// SetRoleSettingsSourceForTest replaces the source and returns a function that
// restores the one before it.
func SetRoleSettingsSourceForTest(source RoleSettingsSource) func() {
	roleSettings.mu.Lock()
	previous := roleSettings.source
	roleSettings.source = source
	roleSettings.mu.Unlock()
	return func() {
		roleSettings.mu.Lock()
		roleSettings.source = previous
		roleSettings.mu.Unlock()
	}
}
