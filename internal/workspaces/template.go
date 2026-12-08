package workspaces

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"studio/internal/resource"
	"studio/internal/resource/localfs"
)

// Template is a portable description of a workspace. Extra retains additive
// fields for a later reader; it never grants permission to execute them.
type Template struct {
	Format        string                     `json:"format"`
	Version       int                        `json:"version"`
	ID            string                     `json:"id"`
	Revision      int                        `json:"revision"`
	Title         string                     `json:"title"`
	Description   string                     `json:"description,omitempty"`
	Maintainer    string                     `json:"maintainer,omitempty"`
	WorkspaceName string                     `json:"workspaceName,omitempty"`
	Sources       []TemplateSource           `json:"sources,omitempty"`
	Folder        *TemplateFolder            `json:"folder,omitempty"`
	Team          *TemplateTeam              `json:"team,omitempty"`
	Extensions    map[string]json.RawMessage `json:"extensions,omitempty"`
	Extra         map[string]json.RawMessage `json:"-"`
}

type TemplateSource struct {
	ID         string                     `json:"id"`
	Kind       string                     `json:"kind"`
	Name       string                     `json:"name"`
	Locator    map[string]json.RawMessage `json:"locator"`
	Connection string                     `json:"connection,omitempty"`
	Purpose    string                     `json:"purpose,omitempty"`
	Required   bool                       `json:"required,omitempty"`
	Extra      map[string]json.RawMessage `json:"-"`
}

// ExportSource gives the source-kind callbacks their existing representation.
func (s TemplateSource) ExportSource() ExportSource {
	extra := copyExtra(s.Locator)
	if extra == nil {
		extra = map[string]json.RawMessage{}
	}
	if s.Connection != "" {
		extra["connection"], _ = json.Marshal(s.Connection)
	}
	return ExportSource{Key: s.ID, Kind: s.Kind, Name: s.Name, Extra: extra}
}

type TemplateFolder struct {
	Directories []string                   `json:"directories,omitempty"`
	Files       []TemplateFile             `json:"files,omitempty"`
	Extra       map[string]json.RawMessage `json:"-"`
}

type TemplateFile struct {
	ID       string                     `json:"id"`
	Path     string                     `json:"path"`
	SHA256   string                     `json:"sha256"`
	Size     int64                      `json:"size"`
	Text     *string                    `json:"text,omitempty"`
	Optional bool                       `json:"optional,omitempty"`
	Extra    map[string]json.RawMessage `json:"-"`
}

type TemplateTeam struct {
	Lead    TemplateRole               `json:"lead"`
	Members []TemplateRole             `json:"members,omitempty"`
	Groups  []TemplateGroup            `json:"groups,omitempty"`
	Budgets []json.RawMessage          `json:"budgets,omitempty"`
	Extra   map[string]json.RawMessage `json:"-"`
}

type TemplateRole struct {
	ID       string                     `json:"id"`
	Title    string                     `json:"title"`
	Lead     string                     `json:"lead,omitempty"`
	Remit    string                     `json:"remit"`
	Brief    string                     `json:"brief,omitempty"`
	Provider string                     `json:"provider"`
	Model    string                     `json:"model,omitempty"`
	Options  map[string]string          `json:"options,omitempty"`
	Optional bool                       `json:"optional,omitempty"`
	Extra    map[string]json.RawMessage `json:"-"`
}

type TemplateGroup struct {
	ID         string                     `json:"id"`
	Title      string                     `json:"title"`
	Members    []string                   `json:"members"`
	TurnBudget *int                       `json:"turnBudget,omitempty"`
	Extra      map[string]json.RawMessage `json:"-"`
}

// TemplatePackage holds validated stock bytes separately from portable metadata.
type TemplatePackage struct {
	Template Template
	Digest   string
	Document []byte
	files    map[string][]byte
	input    []byte
}

// Bytes returns the original validated package for durable operation recovery.
func (p *TemplatePackage) Bytes() []byte { return bytes.Clone(p.input) }

func (p *TemplatePackage) File(id string) ([]byte, error) {
	b, ok := p.files[id]
	if !ok {
		return nil, errors.New("the template has no such stock file")
	}
	return bytes.Clone(b), nil
}

// ReadTemplate has no filesystem or provider side effects. Source-kind checks
// requiring access belong to planning, after the shared structural validation.
func ReadTemplate(data []byte) (*TemplatePackage, error) {
	if err := CheckTemplatePackageSize(len(data)); err != nil {
		return nil, err
	}
	doc := data
	entries := map[string][]byte{}
	if zipSignature(data) {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(z.File) > MaxArchiveEntries {
			return nil, errors.New("invalid template archive")
		}
		seen := map[string]bool{}
		var total uint64
		for _, f := range z.File {
			name := f.Name
			folded := strings.ToLower(name)
			if name == "files/" && f.Mode().IsDir() && f.UncompressedSize64 == 0 && !seen[folded] {
				seen[folded] = true
				continue
			}
			if !safeEntryName(name) || seen[folded] || !f.Mode().IsRegular() {
				return nil, errors.New("unsafe or duplicate template archive entry")
			}
			seen[folded] = true
			limit := uint64(resource.MaxFile)
			if name == "template.json" {
				limit = MaxExportDocument
			} else if sum, ok := strings.CutPrefix(name, "files/"); !ok || !fileSum.MatchString(sum) {
				return nil, errors.New("forbidden template archive entry")
			}
			if f.UncompressedSize64 > limit {
				return nil, errors.New("template archive exceeds its limits")
			}
			if f.UncompressedSize64 > MaxTemplateContentsBytes-total {
				return nil, templateContentsLimit()
			}
			total += f.UncompressedSize64
		}
		for _, f := range z.File {
			name := f.Name
			if name == "files/" && f.Mode().IsDir() {
				continue
			}
			limit := uint64(resource.MaxFile)
			if name == "template.json" {
				limit = MaxExportDocument
			}
			r, err := f.Open()
			if err != nil {
				return nil, errors.New("unreadable template archive entry")
			}
			b, readErr := io.ReadAll(io.LimitReader(r, int64(limit)+1))
			closeErr := r.Close()
			if readErr != nil || closeErr != nil || uint64(len(b)) > limit {
				return nil, errors.New("unreadable or oversized template archive entry")
			}
			if name != "template.json" {
				sum := sha256.Sum256(b)
				if name != "files/"+hex.EncodeToString(sum[:]) {
					return nil, errors.New("damaged template stock file")
				}
			}
			entries[name] = b
		}
		var ok bool
		doc, ok = entries["template.json"]
		if !ok {
			return nil, errors.New("template.json is missing")
		}
	}
	if len(doc) == 0 || len(doc) > MaxExportDocument || !utf8.Valid(doc) {
		return nil, errors.New("invalid template document")
	}
	if err := checkTemplateJSON(doc); err != nil {
		return nil, err
	}
	var t Template
	if err := json.Unmarshal(doc, &t); err != nil {
		return nil, errors.New("invalid template document")
	}
	if t.Format != "dinah-workspace-template" || t.Version != 1 {
		return nil, errors.New("unknown template format or version")
	}
	if !ValidTemplateID(t.ID) || t.Revision < 1 || strings.TrimSpace(t.Title) == "" {
		return nil, errors.New("invalid template identity")
	}
	if err := checkTemplateMaterializedSize(len(doc), t.Folder); err != nil {
		return nil, err
	}
	p := &TemplatePackage{Template: t, Document: bytes.Clone(doc), files: map[string][]byte{}, input: bytes.Clone(data)}
	sum := sha256.Sum256(doc)
	p.Digest = hex.EncodeToString(sum[:])
	ids := map[string]bool{}
	claim := func(id string) error {
		if !ValidTemplateID(id) || ids[id] {
			return errors.New("invalid or duplicate template item ID")
		}
		ids[id] = true
		return nil
	}
	for _, s := range t.Sources {
		if err := claim(s.ID); err != nil {
			return nil, err
		}
		if !ValidKind(s.Kind) || s.Kind == LocalFolder || s.Locator == nil || strings.TrimSpace(s.Name) == "" {
			return nil, errors.New("invalid template source")
		}
	}
	paths := map[string]bool{}
	filePaths := map[string]bool{}
	claimPath := func(raw string) error {
		clean, err := TemplatePath(raw)
		if err != nil {
			return err
		}
		key := strings.ToLower(clean)
		if paths[key] {
			return errors.New("duplicate template path")
		}
		paths[key] = true
		return nil
	}
	if t.Folder != nil {
		for _, path := range t.Folder.Directories {
			if err := claimPath(path); err != nil {
				return nil, err
			}
		}
		for _, f := range t.Folder.Files {
			if err := claim(f.ID); err != nil {
				return nil, err
			}
			if err := claimPath(f.Path); err != nil {
				return nil, err
			}
			filePaths[strings.ToLower(f.Path)] = true
			if !fileSum.MatchString(f.SHA256) || f.Size < 0 || f.Size > resource.MaxFile {
				return nil, errors.New("invalid template stock file")
			}
			b, ok := entries["files/"+f.SHA256]
			if f.Text != nil {
				if len(*f.Text) > 64<<10 {
					return nil, errors.New("inline template file exceeds its limit")
				}
				b = []byte(*f.Text)
				ok = true
			}
			if !ok || int64(len(b)) != f.Size {
				return nil, errors.New("missing or incorrectly sized template stock file")
			}
			sum := sha256.Sum256(b)
			if hex.EncodeToString(sum[:]) != f.SHA256 {
				return nil, errors.New("damaged template stock file")
			}
			p.files[f.ID] = bytes.Clone(b)
		}
		for name := range paths {
			for slash := strings.LastIndex(name, "/"); slash >= 0; slash = strings.LastIndex(name, "/") {
				name = name[:slash]
				if filePaths[name] {
					return nil, errors.New("a template file occupies another item's parent path")
				}
			}
		}
	}
	if t.Team != nil {
		roles := append([]TemplateRole{t.Team.Lead}, t.Team.Members...)
		byID := map[string]TemplateRole{}
		for _, r := range roles {
			if err := claim(r.ID); err != nil {
				return nil, err
			}
			if r.Title == "" || r.Remit == "" || r.Provider == "" {
				return nil, errors.New("incomplete template role")
			}
			byID[r.ID] = r
		}
		if t.Team.Lead.Lead != "" {
			return nil, errors.New("template lead reports to another role")
		}
		settled := map[string]bool{t.Team.Lead.ID: true}
		for _, r := range t.Team.Members {
			visited := map[string]bool{}
			for at := r.ID; !settled[at]; {
				if visited[at] {
					return nil, errors.New("template role cycle")
				}
				visited[at] = true
				role, ok := byID[at]
				if !ok || role.Lead == "" {
					return nil, errors.New("unknown template lead")
				}
				at = role.Lead
			}
			for id := range visited {
				settled[id] = true
			}
		}
		for _, g := range t.Team.Groups {
			if err := claim(g.ID); err != nil {
				return nil, err
			}
			if strings.TrimSpace(g.Title) == "" || (g.TurnBudget != nil && *g.TurnBudget < 0) {
				return nil, errors.New("invalid template group")
			}
			for _, member := range g.Members {
				if _, ok := byID[member]; !ok {
					return nil, errors.New("unknown template group member")
				}
			}
		}
		for _, raw := range t.Team.Budgets {
			set, err := ReadTemplateAllowanceSet(raw)
			if err != nil {
				return nil, err
			}
			if _, ok := byID[set.Lead]; !ok {
				return nil, errors.New("unknown template allowance lead")
			}
		}
	}
	return p, nil
}

func ValidTemplateID(id string) bool {
	if len(id) == 0 || len(id) > 200 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._-", c)) {
			return false
		}
	}
	return id != "." && id != ".."
}

// TemplatePath is the portable stock-file write policy, shared with planning.
func TemplatePath(raw string) (string, error) {
	if strings.Contains(raw, "\\") {
		return "", errors.New("template paths use forward slashes")
	}
	clean, err := localfs.CleanPath(raw)
	if err != nil {
		return "", err
	}
	if clean == "." {
		return "", errors.New("template path must be inside the main folder")
	}
	clean = filepath.ToSlash(clean)
	for _, part := range strings.Split(clean, "/") {
		base, _, _ := strings.Cut(strings.ToUpper(part), ".")
		deviceSuffix := strings.TrimPrefix(strings.TrimPrefix(base, "COM"), "LPT")
		deviceAlias := deviceSuffix != base && (deviceSuffix == "¹" || deviceSuffix == "²" || deviceSuffix == "³")
		if !showable(part) {
			return "", errors.New("The name has characters that cannot be shown.")
		}
		if deviceAlias || localfs.NameProblem(part) != "" || strings.Contains(part, "~") || strings.EqualFold(part, "AGENTS.md") {
			return "", errors.New("template path is not writable")
		}
	}
	return clean, nil
}

// showable says whether a name has only characters a person can read: no
// control, private-use or unassigned code points, and no invalid UTF-8. A
// private-use character in a name is how a Unix-style layer on Windows
// stores a colon, so such a name is the remains of a mangled path.
func showable(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) && !unicode.Is(unicode.Zs, r) {
			return false
		}
	}
	return true
}

// checkTemplateJSON rejects duplicate keys before encoding/json can silently
// choose one. Reserved runtime/authority fields cannot become future extras.
func checkTemplateJSON(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var value func(int) error
	value = func(depth int) error {
		if depth > 64 {
			return errors.New("template nesting exceeds its limit")
		}
		t, err := d.Token()
		if err != nil {
			return errors.New("invalid template JSON")
		}
		switch t {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return errors.New("invalid template JSON")
				}
				key, ok := k.(string)
				if !ok {
					return errors.New("invalid template JSON")
				}
				fold := strings.ToLower(key)
				if seen[fold] {
					return errors.New("duplicate template JSON field")
				}
				seen[fold] = true
				switch fold {
				case "messages", "histories", "transcripts", "trustedlinks", "sessionid", "busid", "chatid", "password", "token", "accesstoken", "refreshtoken", "cookie", "credentials", "mode":
					return errors.New("forbidden template content")
				}
				if err := value(depth + 1); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		case json.Delim('['):
			for d.More() {
				if err := value(depth + 1); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		}
		return nil
	}
	if err := value(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("template must contain one JSON document")
	}
	return nil
}

func (v Template) MarshalJSON() ([]byte, error) {
	type plain Template
	return marshalWithExtra(plain(v), v.Extra)
}
func (v *Template) UnmarshalJSON(data []byte) error {
	type plain Template
	var p plain
	extra, err := unmarshalWithExtra(data, &p)
	if err != nil {
		return err
	}
	*v = Template(p)
	v.Extra = extra
	return nil
}

func (v TemplateSource) MarshalJSON() ([]byte, error) {
	type plain TemplateSource
	return marshalWithExtra(plain(v), v.Extra)
}
func (v *TemplateSource) UnmarshalJSON(data []byte) error {
	type plain TemplateSource
	var p plain
	extra, err := unmarshalWithExtra(data, &p)
	if err != nil {
		return err
	}
	*v = TemplateSource(p)
	v.Extra = extra
	return nil
}

func (v TemplateFolder) MarshalJSON() ([]byte, error) {
	type plain TemplateFolder
	return marshalWithExtra(plain(v), v.Extra)
}
func (v *TemplateFolder) UnmarshalJSON(data []byte) error {
	type plain TemplateFolder
	var p plain
	extra, err := unmarshalWithExtra(data, &p)
	if err != nil {
		return err
	}
	*v = TemplateFolder(p)
	v.Extra = extra
	return nil
}

func (v TemplateFile) MarshalJSON() ([]byte, error) {
	type plain TemplateFile
	return marshalWithExtra(plain(v), v.Extra)
}
func (v *TemplateFile) UnmarshalJSON(data []byte) error {
	type plain TemplateFile
	var p plain
	extra, err := unmarshalWithExtra(data, &p)
	if err != nil {
		return err
	}
	*v = TemplateFile(p)
	v.Extra = extra
	return nil
}

func (v TemplateTeam) MarshalJSON() ([]byte, error) {
	type plain TemplateTeam
	return marshalWithExtra(plain(v), v.Extra)
}
func (v *TemplateTeam) UnmarshalJSON(data []byte) error {
	type plain TemplateTeam
	var p plain
	extra, err := unmarshalWithExtra(data, &p)
	if err != nil {
		return err
	}
	*v = TemplateTeam(p)
	v.Extra = extra
	return nil
}

func (v TemplateRole) MarshalJSON() ([]byte, error) {
	type plain TemplateRole
	return marshalWithExtra(plain(v), v.Extra)
}
func (v *TemplateRole) UnmarshalJSON(data []byte) error {
	type plain TemplateRole
	var p plain
	extra, err := unmarshalWithExtra(data, &p)
	if err != nil {
		return err
	}
	*v = TemplateRole(p)
	v.Extra = extra
	return nil
}

func (v TemplateGroup) MarshalJSON() ([]byte, error) {
	type plain TemplateGroup
	return marshalWithExtra(plain(v), v.Extra)
}
func (v *TemplateGroup) UnmarshalJSON(data []byte) error {
	type plain TemplateGroup
	var p plain
	extra, err := unmarshalWithExtra(data, &p)
	if err != nil {
		return err
	}
	*v = TemplateGroup(p)
	v.Extra = extra
	return nil
}
