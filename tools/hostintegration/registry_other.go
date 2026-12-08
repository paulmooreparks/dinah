//go:build !windows

package hostintegration

import "errors"

// AddRegistry is not available on this system, which has no registry.
func (h *Host) AddRegistry(name, base string) error {
	return errors.New("the registry exists only on Windows")
}
