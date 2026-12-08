package extensions

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	extension "github.com/paulmooreparks/dinah-extension-go"
)

// privateDocument is a private document's name: letters, digits, dots,
// hyphens and underscores, starting with a letter or digit.
var privateDocument = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

const (
	privateDocumentLimit = 1 << 20
	privateDocumentCount = 1000
)

// privateData reads, writes, lists or deletes a named JSON document in the
// extension's private data folder, which is removed with the extension
// (host.data).
func (m *Manager) privateData(id string, in extension.DataInput) (extension.DataResult, error) {
	dir := filepath.Join(m.Store.Root, id, "data", "private")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return extension.DataResult{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return extension.DataResult{}, err
	}
	defer root.Close()
	if in.Op == "list" {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return extension.DataResult{}, err
		}
		names := []string{}
		for _, e := range entries {
			if name, ok := strings.CutSuffix(e.Name(), ".json"); ok && e.Type().IsRegular() && privateDocument.MatchString(name) {
				names = append(names, name)
			}
		}
		return extension.DataResult{Names: names, Found: true}, nil
	}
	if !privateDocument.MatchString(in.Name) || strings.Contains(in.Name, "..") {
		return extension.DataResult{}, errors.New("a private document's name is letters, digits, dots, hyphens and underscores")
	}
	file := in.Name + ".json"
	switch in.Op {
	case "read":
		f, err := root.Open(file)
		if errors.Is(err, os.ErrNotExist) {
			return extension.DataResult{Found: false}, nil
		}
		if err != nil {
			return extension.DataResult{}, err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, privateDocumentLimit+1))
		if err != nil {
			return extension.DataResult{}, err
		}
		if len(data) > privateDocumentLimit || !json.Valid(data) {
			return extension.DataResult{}, errors.New("the private document is unreadable")
		}
		return extension.DataResult{Document: data, Found: true}, nil
	case "write":
		if len(in.Document) == 0 || len(in.Document) > privateDocumentLimit || !json.Valid(in.Document) {
			return extension.DataResult{}, errors.New("a private document is JSON of at most 1 MiB")
		}
		if _, err := root.Stat(file); errors.Is(err, os.ErrNotExist) {
			if entries, err := os.ReadDir(dir); err == nil && len(entries) >= privateDocumentCount {
				return extension.DataResult{}, errors.New("the extension keeps too many private documents")
			}
		}
		temp := file + ".tmp"
		f, err := root.OpenFile(temp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if err != nil {
			return extension.DataResult{}, err
		}
		_, err = f.Write(in.Document)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err == nil {
			err = root.Rename(temp, file)
		}
		if err != nil {
			_ = root.Remove(temp)
			return extension.DataResult{}, err
		}
		return extension.DataResult{Found: true}, nil
	case "delete":
		if err := root.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			return extension.DataResult{}, err
		}
		return extension.DataResult{Found: false}, nil
	}
	return extension.DataResult{}, errors.New("a private data operation is read, write, list or delete")
}
