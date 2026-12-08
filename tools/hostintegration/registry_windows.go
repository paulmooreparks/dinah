//go:build windows

package hostintegration

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// AddRegistry watches a registry key tree under HKEY_CURRENT_USER: every
// subkey and every value below base, such as Software\Classes or Environment.
// The tree is the person's own, so nothing outside HKEY_CURRENT_USER can be
// watched or changed through this host. A key that does not exist has no
// entries.
func (h *Host) AddRegistry(name, base string) error {
	if name == "" || strings.ContainsAny(name, "|") {
		return errors.New("a scope needs a plain name")
	}
	if base == "" || strings.HasPrefix(base, `\`) || strings.HasSuffix(base, `\`) || strings.Contains(base, "..") {
		return fmt.Errorf("%q is not a registry path under the current user", base)
	}
	if _, dup := h.scopes[name]; dup {
		return fmt.Errorf("scope %s is already watched", name)
	}
	h.scopes[name] = &registryScope{base: base}
	return nil
}

type registryScope struct{ base string }

func (r *registryScope) full(path string) string {
	if path == "" {
		return r.base
	}
	return r.base + `\` + path
}

func (r *registryScope) capture(name string, into Snapshot) error {
	return r.walk(name, "", into)
}

func (r *registryScope) walk(name, rel string, into Snapshot) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, r.full(rel), registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if rel != "" {
		into[ID{Scope: name, Kind: KindKey, Path: rel}] = Entry{ID: ID{Scope: name, Kind: KindKey, Path: rel}}
	}
	values, err := k.ReadValueNames(-1)
	if err != nil {
		k.Close()
		return err
	}
	for _, v := range values {
		e, ok, err := r.readValue(k, ID{Scope: name, Kind: KindValue, Path: rel, Name: v})
		if err != nil {
			k.Close()
			return err
		}
		if ok {
			into[e.ID] = e
		}
	}
	subs, err := k.ReadSubKeyNames(-1)
	k.Close()
	if err != nil {
		return err
	}
	for _, s := range subs {
		next := s
		if rel != "" {
			next = rel + `\` + s
		}
		if err := r.walk(name, next, into); err != nil {
			return err
		}
	}
	return nil
}

func (r *registryScope) readValue(k registry.Key, id ID) (Entry, bool, error) {
	size, typ, err := k.GetValue(id.Name, nil)
	if errors.Is(err, registry.ErrNotExist) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, err
	}
	buf := make([]byte, size)
	if size > 0 {
		n, _, err := k.GetValue(id.Name, buf)
		if err != nil {
			return Entry{}, false, err
		}
		buf = buf[:n]
	}
	return Entry{ID: id, Type: typ, Data: buf}, true, nil
}

func (r *registryScope) get(id ID) (Entry, bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, r.full(id.Path), registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
	if errors.Is(err, registry.ErrNotExist) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, err
	}
	defer k.Close()
	if id.Kind == KindKey {
		return Entry{ID: id}, true, nil
	}
	return r.readValue(k, id)
}

func (r *registryScope) put(e Entry) error {
	switch e.ID.Kind {
	case KindKey:
		k, _, err := registry.CreateKey(registry.CURRENT_USER, r.full(e.ID.Path), registry.SET_VALUE)
		if err != nil {
			return err
		}
		return k.Close()
	case KindValue:
		k, _, err := registry.CreateKey(registry.CURRENT_USER, r.full(e.ID.Path), registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		name, err := windows.UTF16PtrFromString(e.ID.Name)
		if err != nil {
			return err
		}
		return setRaw(k, name, e.Type, e.Data)
	}
	return fmt.Errorf("a registry scope holds keys and values, not %s", e.ID.Kind)
}

var procRegSetValueEx = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegSetValueExW")

// setRaw writes a value's raw bytes with the type it was read with, so a value
// of any type, such as an expandable string, comes back with the type it had.
// https://learn.microsoft.com/windows/win32/api/winreg/nf-winreg-regsetvalueexw
func setRaw(k registry.Key, name *uint16, typ uint32, data []byte) error {
	var p uintptr
	if len(data) > 0 {
		p = uintptr(unsafe.Pointer(&data[0]))
	}
	r1, _, _ := procRegSetValueEx.Call(uintptr(k), uintptr(unsafe.Pointer(name)), 0, uintptr(typ), p, uintptr(len(data)))
	if r1 != 0 {
		return syscall.Errno(r1)
	}
	return nil
}

func (r *registryScope) remove(id ID) error {
	switch id.Kind {
	case KindValue:
		k, err := registry.OpenKey(registry.CURRENT_USER, r.full(id.Path), registry.SET_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer k.Close()
		if err := k.DeleteValue(id.Name); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	case KindKey:
		k, err := registry.OpenKey(registry.CURRENT_USER, r.full(id.Path), registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS)
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		subs, serr := k.ReadSubKeyNames(-1)
		info, ierr := k.Stat()
		k.Close()
		if serr != nil || ierr != nil {
			return errors.Join(serr, ierr)
		}
		if len(subs) > 0 || info.ValueCount > 0 {
			return ErrNotEmpty
		}
		if err := registry.DeleteKey(registry.CURRENT_USER, r.full(id.Path)); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	return fmt.Errorf("a registry scope holds keys and values, not %s", id.Kind)
}
