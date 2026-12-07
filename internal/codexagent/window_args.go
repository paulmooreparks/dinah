package codexagent

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"

	"studio/internal/places"
)

// WindowArgs suppresses the legacy server only when the user configured it.
// The documented CLI override changes this process, leaving the file and all
// other inherited servers alone. Do not create a partial undefined server.
// https://learn.chatgpt.com/docs/config-file/config-reference
func WindowArgs() ([]string, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		user, err := places.UserHome()
		if err != nil {
			return nil, err
		}
		home = filepath.Join(user, ".codex")
	}
	return windowArgsFromConfig(filepath.Join(home, "config.toml"))
}

func windowArgsFromConfig(path string) ([]string, error) {
	args := []string{"app-server"}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return args, nil
	}
	if err != nil {
		return nil, errors.New("cannot read Codex user configuration")
	}
	var config struct {
		Servers map[string]map[string]any `toml:"mcp_servers"`
	}
	if err = toml.Unmarshal(data, &config); err != nil {
		return nil, errors.New("cannot parse Codex user configuration")
	}
	if _, exists := config.Servers["dinah"]; exists {
		args = append(args, "-c", "mcp_servers.dinah.enabled=false")
	}
	return args, nil
}
