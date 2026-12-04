package main

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"studio/internal/applet"
	"studio/internal/resource"
	"studio/internal/workspaces"
)

func fullAppletDesktopFixtures() (ResourceItem, MountItem) {
	count, changed := 7, 3
	r := ResourceItem{Ref: ResourceRef{WorkspaceID: "fixture-workspace", SourceID: "fixture-source", Path: "folder/item.md"}, Title: "Invented resource", Kind: "document", Directory: true, Revision: "fixture-revision", URL: "https://example.invalid/item", Actions: []string{"read", "edit", "create"}, Size: 321, Modified: "2026-12-02T00:00:00Z", Writable: true, Local: true, Missing: true, Unavailable: true, Creates: true, Glyph: "document", Status: &ResourceStatus{Label: "Invented status", State: "accent"}, Changed: true, Count: &count, ChangedCount: &changed}
	m := MountItem{Path: "/workspaces/fixture/source/folder/item.md", Title: r.Title, Kind: r.Kind, Directory: r.Directory, Revision: r.Revision, URL: r.URL, Actions: append([]string{}, r.Actions...), Ref: &r.Ref, Size: r.Size, Modified: r.Modified, Writable: r.Writable, Local: r.Local, Missing: r.Missing, Unavailable: r.Unavailable, Creates: r.Creates, Glyph: r.Glyph, Status: r.Status, Changed: r.Changed, Count: r.Count, ChangedCount: r.ChangedCount}
	return r, m
}

func assertPopulatedDesktopFields(t *testing.T, value any) {
	t.Helper()
	v := reflect.ValueOf(value)
	for i := 0; i < v.NumField(); i++ {
		if v.Field(i).IsZero() {
			t.Fatalf("desktop fixture field %s is not populated", v.Type().Field(i).Name)
		}
	}
}

func projectionFixturePayload(ref string, r ResourceItem, m MountItem) (any, bool) {
	switch ref {
	case workspaceSourcesAction, workspaceResourcesAction:
		return appletResourcePage(ResourcePage{Entries: []ResourceItem{r}, NextStart: 42}), true
	case workspaceResourceReadAction:
		return appletResourceRead(ResourceRead{Resource: r, Text: "Invented body", Format: "markdown", Revision: "read-revision"}), true
	}
	if !strings.HasPrefix(ref, "dinah.workspace/mount-") && !strings.HasPrefix(ref, "dinah.files/") && !strings.HasPrefix(ref, "dinah.terminal/") {
		return nil, false
	}
	switch {
	case strings.HasSuffix(ref, "list@1"):
		return appletMountPage(MountPage{Entries: []MountItem{m}, NextStart: 42}), true
	case strings.HasSuffix(ref, "stat@1"):
		return appletMountItem(m), true
	case strings.HasSuffix(ref, "read@1"):
		return appletMountRead(MountRead{Resource: m, Text: "Invented body", Format: "markdown", Revision: "read-revision"}), true
	}
	return nil, false
}

func TestWorkspaceAppletV1PopulatedProjections(t *testing.T) {
	a := newFileAccessFixtureApp(t)
	r, m := fullAppletDesktopFixtures()
	assertPopulatedDesktopFields(t, r)
	assertPopulatedDesktopFields(t, m)
	checked := 0
	for _, makeBundle := range []func() (applet.Bundle, error){a.workspaceAppletBundle, a.filesAppletBundle, a.terminalAppletBundle} {
		bundle, err := makeBundle()
		if err != nil {
			t.Fatal(err)
		}
		for _, action := range bundle.Manifest.Actions {
			payload, ok := projectionFixturePayload(action.Ref, r, m)
			if !ok {
				continue
			}
			checked++
			t.Run(action.Ref, func(t *testing.T) {
				data, err := json.Marshal(payload)
				if err != nil {
					t.Fatal(err)
				}
				if err = applet.Validate(action.OutputSchema, string(data)); err != nil {
					t.Fatal(err)
				}
				var document map[string]json.RawMessage
				if err = json.Unmarshal(data, &document); err != nil {
					t.Fatal(err)
				}
				item := document
				if raw, ok := document["resource"]; ok {
					item = map[string]json.RawMessage{}
					if err = json.Unmarshal(raw, &item); err != nil {
						t.Fatal(err)
					}
					if string(document["text"]) != `"Invented body"` || string(document["format"]) != `"markdown"` || string(document["revision"]) != `"read-revision"` {
						t.Fatal("read metadata changed")
					}
				}
				if raw, ok := document["entries"]; ok {
					var entries []map[string]json.RawMessage
					if err = json.Unmarshal(raw, &entries); err != nil || len(entries) != 1 {
						t.Fatal("entries", err)
					}
					item = entries[0]
					if string(document["nextStart"]) != "42" {
						t.Fatal("pagination lost")
					}
				}
				var title, revision, url string
				var actions []string
				_ = json.Unmarshal(item["title"], &title)
				_ = json.Unmarshal(item["revision"], &revision)
				_ = json.Unmarshal(item["url"], &url)
				_ = json.Unmarshal(item["actions"], &actions)
				if title != r.Title || revision != r.Revision || url != r.URL || !reflect.DeepEqual(actions, r.Actions) {
					t.Fatal("v1 content changed")
				}
				var ref ResourceRef
				if err = json.Unmarshal(item["ref"], &ref); err != nil || ref != r.Ref {
					t.Fatal("identity changed", err)
				}
			})
		}
	}
	if checked != 12 {
		t.Fatalf("checked %d actions, expected all twelve resource/mount aliases", checked)
	}
}

func TestWorkspaceAppletV1EmptyValuesMatchRealSchemas(t *testing.T) {
	a := newFileAccessFixtureApp(t)
	for _, makeBundle := range []func() (applet.Bundle, error){a.workspaceAppletBundle, a.filesAppletBundle, a.terminalAppletBundle} {
		bundle, err := makeBundle()
		if err != nil {
			t.Fatal(err)
		}
		for _, action := range bundle.Manifest.Actions {
			for _, variant := range []string{"nil-actions-absent-ref", "empty-actions-empty-ref"} {
				r, m := ResourceItem{}, MountItem{}
				if variant == "empty-actions-empty-ref" {
					r.Actions = []string{}
					m.Actions = []string{}
					m.Ref = &ResourceRef{}
				}
				payload, ok := projectionFixturePayload(action.Ref, r, m)
				if !ok {
					continue
				}
				t.Run(action.Ref+"/"+variant, func(t *testing.T) {
					data, err := json.Marshal(payload)
					if err != nil {
						t.Fatal(err)
					}
					if err = applet.Validate(action.OutputSchema, string(data)); err != nil {
						t.Fatal(err)
					}
					if !strings.Contains(string(data), `"actions":[]`) || !strings.Contains(string(data), `"directory":false`) || !strings.Contains(string(data), `"title":""`) {
						t.Fatal("required empty values omitted", string(data))
					}
				})
			}
		}
	}
}

func TestWorkspaceAppletV1ProjectionKeepsDesktopAndEmptyArrays(t *testing.T) {
	r, m := fullAppletDesktopFixtures()
	page := ResourcePage{Entries: []ResourceItem{r}, NextStart: 17}
	mounts := MountPage{Entries: []MountItem{m}, NextStart: 19}
	callerValues := map[string]any{"resource": r, "mount": m, "page": page, "mountPage": mounts}
	before, _ := json.Marshal(callerValues)
	rp, mp := appletResourcePage(page), appletMountPage(mounts)
	_ = appletResourceRead(ResourceRead{Resource: r, Text: "body", Format: "text", Revision: "read"})
	_ = appletMountRead(MountRead{Resource: m, Text: "body", Format: "text", Revision: "read"})
	rp.Entries[0].Actions[0] = "invented-change"
	mp.Entries[0].Actions[0] = "invented-change"
	mp.Entries[0].Ref.Path = "invented-other"
	after, _ := json.Marshal(callerValues)
	if string(before) != string(after) {
		t.Fatal("applet projection changed desktop listings or references")
	}
	if rp.NextStart != 17 || mp.NextStart != 19 {
		t.Fatal("pagination changed")
	}
	rp, mp = appletResourcePage(page), appletMountPage(mounts)
	projectedBefore, _ := json.Marshal([]any{rp, mp})
	page.Entries[0].Actions[0] = "caller-change"
	mounts.Entries[0].Actions[0] = "caller-change"
	mounts.Entries[0].Ref.Path = "caller-other"
	projectedAfter, _ := json.Marshal([]any{rp, mp})
	if string(projectedBefore) != string(projectedAfter) {
		t.Fatal("caller-owned slice/map data changed a completed projection")
	}
	r.Actions = nil
	m.Actions = nil
	m.Ref = nil
	if appletResourceItem(r).Actions == nil || appletMountItem(m).Actions == nil || appletResourcePage(ResourcePage{}).Entries == nil || appletMountPage(MountPage{}).Entries == nil {
		t.Fatal("v1 arrays must not encode null")
	}
	data, _ := json.Marshal(appletMountItem(m))
	var document map[string]json.RawMessage
	_ = json.Unmarshal(data, &document)
	if _, present := document["ref"]; present {
		t.Fatal("absent mount reference was invented")
	}
}

func TestWorkspaceAppletV1MapBackedDetachedShapes(t *testing.T) {
	for _, shape := range []string{"resource-item", "resource-page", "resource-read", "mount-item", "mount-page", "mount-read"} {
		t.Run(shape, func(t *testing.T) {
			caller := map[string]any{"actions": []string{"read", "list"}, "ref": &ResourceRef{WorkspaceID: "invented-workspace", SourceID: "invented-source", Path: "invented/item.md"}}
			ref := caller["ref"].(*ResourceRef)
			actions := caller["actions"].([]string)
			r := ResourceItem{Ref: *ref, Actions: actions}
			m := MountItem{Ref: ref, Actions: actions}
			var projected any
			switch shape {
			case "resource-item":
				projected = appletResourceItem(r)
			case "resource-page":
				projected = appletResourcePage(ResourcePage{Entries: []ResourceItem{r}, NextStart: -1})
			case "resource-read":
				projected = appletResourceRead(ResourceRead{Resource: r, Text: "Invented body", Format: "text", Revision: "invented-revision"})
			case "mount-item":
				projected = appletMountItem(m)
			case "mount-page":
				projected = appletMountPage(MountPage{Entries: []MountItem{m}, NextStart: -1})
			case "mount-read":
				projected = appletMountRead(MountRead{Resource: m, Text: "Invented body", Format: "text", Revision: "invented-revision"})
			}
			before, err := json.Marshal(projected)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]json.RawMessage
			if err = json.Unmarshal(before, &doc); err != nil {
				t.Fatal(err)
			}
			if body, ok := doc["resource"]; ok {
				doc = nil
				_ = json.Unmarshal(body, &doc)
			}
			if body, ok := doc["entries"]; ok {
				var entries []map[string]json.RawMessage
				_ = json.Unmarshal(body, &entries)
				doc = entries[0]
			}
			var identity map[string]any
			if err = json.Unmarshal(doc["ref"], &identity); err != nil || len(identity) != 3 {
				t.Fatal("reference is not the scalar v1 allowlist", err)
			}
			for _, key := range []string{"workspaceId", "sourceId", "path"} {
				if _, ok := identity[key].(string); !ok {
					t.Fatalf("reference field %s is not a scalar string", key)
				}
			}
			actions[0] = "caller-change"
			ref.WorkspaceID, ref.SourceID, ref.Path = "caller-workspace", "caller-source", "caller/item.md"
			after, err := json.Marshal(projected)
			if err != nil || string(after) != string(before) {
				t.Fatal("caller mutation changed retained projection", err)
			}
			callerBefore, _ := json.Marshal(caller)
			setResource := func(item *appletResourceItemV1) {
				item.Actions[0] = "projection-change"
				item.Ref = appletResourceRefV1{WorkspaceID: "projection-workspace", SourceID: "projection-source", Path: "projection/item.md"}
			}
			setMount := func(item *appletMountItemV1) {
				item.Actions[0] = "projection-change"
				*item.Ref = appletResourceRefV1{WorkspaceID: "projection-workspace", SourceID: "projection-source", Path: "projection/item.md"}
			}
			switch value := projected.(type) {
			case appletResourceItemV1:
				setResource(&value)
				projected = value
			case appletResourcePageV1:
				setResource(&value.Entries[0])
				projected = value
			case appletResourceReadV1:
				setResource(&value.Resource)
				projected = value
			case appletMountItemV1:
				setMount(&value)
				projected = value
			case appletMountPageV1:
				setMount(&value.Entries[0])
				projected = value
			case appletMountReadV1:
				setMount(&value.Resource)
				projected = value
			default:
				t.Fatal("projection shape not exercised")
			}
			callerAfter, _ := json.Marshal(caller)
			if string(callerBefore) != string(callerAfter) {
				t.Fatal("projection mutation changed map-backed caller")
			}
			mutated, _ := json.Marshal(projected)
			if string(mutated) == string(before) {
				t.Fatal("projection mutation control did not run")
			}
		})
	}
}

type appletProjectionProvider struct{}

func (appletProjectionProvider) List(_ context.Context, path string) ([]resource.Entry, error) {
	if path != "" && path != "." {
		return []resource.Entry{}, nil
	}
	var entries []resource.Entry
	for _, name := range []string{"item-01", "item-02"} {
		entries = append(entries, resource.Entry{Name: name, Title: "Invented " + name, Kind: "document", Folder: true, Document: true, Revision: "fixture-revision", URL: "https://example.invalid/" + name, Glyph: "document", Status: resource.Status{Label: "Invented state", State: resource.StatusAccent}, Changed: true, Count: resource.Counted(7), ChangedCount: resource.Counted(3)})
	}
	return entries, nil
}

func (appletProjectionProvider) ReadText(context.Context, string) (resource.Text, error) {
	return resource.Text{Text: "# Invented body", Format: "markdown", Revision: "read-revision"}, nil
}

func (appletProjectionProvider) CreateDocument(context.Context, string, resource.Edit) (resource.Written, error) {
	return resource.Written{}, errors.New("fixture must never create a document")
}

func TestWorkspaceAppletV1RealHandlersAndAliases(t *testing.T) {
	const kind = "fixture-applet-v1-projection"
	workspaces.RegisterSourceKind(kind, workspaces.SourceKind{Label: "Invented source", Glyph: "document", Provider: func(workspaces.Resolver, context.Context, workspaces.Source) (any, error) {
		return appletProjectionProvider{}, nil
	}})
	root := t.TempDir()
	a := newFileAccessFixtureApp(t)
	source := WorkspaceSource{ID: "fixture-source", Name: "Invented source", Kind: kind, MountAlias: "source", Path: root}
	record := WorkspaceRecord{ID: "fixture-workspace", Name: "Invented workspace", MountAlias: "fixture", ExecutionPath: root, PrimarySourceID: source.ID, Sources: []WorkspaceSource{source}}
	a.settings.WorkspaceRecords = []WorkspaceRecord{record}
	v := workspaceVFS{service: a.resourceService()}
	desktop, err := v.list("/workspaces/fixture/source", 0, 1)
	if err != nil || len(desktop.Entries) != 1 || desktop.NextStart != 1 {
		t.Fatal("desktop fixture", err)
	}
	item := desktop.Entries[0]
	if !item.Creates || item.Glyph == "" || item.Status == nil || !item.Changed || item.Count == nil || item.ChangedCount == nil {
		t.Fatal("desktop fields missing from handler control")
	}
	before, _ := json.Marshal(desktop)
	ctx := fileAccessCallerContext(t, a, root)
	checked := 0
	for _, makeBundle := range []func() (applet.Bundle, error){a.workspaceAppletBundle, a.filesAppletBundle, a.terminalAppletBundle} {
		bundle, err := makeBundle()
		if err != nil {
			t.Fatal(err)
		}
		registry, err := applet.New(bundle)
		if err != nil {
			t.Fatal(err)
		}
		for _, action := range bundle.Manifest.Actions {
			input := ""
			switch action.Ref {
			case workspaceSourcesAction:
				input = `{}`
			case workspaceResourcesAction:
				input = `{"sourceId":"fixture-source","limit":1}`
			case workspaceResourceReadAction:
				input = `{"sourceId":"fixture-source","path":"item-01"}`
			default:
				if !strings.HasPrefix(action.Ref, "dinah.workspace/mount-") && !strings.HasPrefix(action.Ref, "dinah.files/") && !strings.HasPrefix(action.Ref, "dinah.terminal/") {
					continue
				}
				if strings.HasSuffix(action.Ref, "list@1") {
					input = `{"path":"/workspaces/fixture/source","limit":1}`
				} else {
					input = `{"path":"/workspaces/fixture/source/item-01"}`
				}
			}
			checked++
			t.Run(action.Ref, func(t *testing.T) {
				result, err := registry.Execute(ctx, action.Ref, input)
				if err != nil {
					t.Fatal(err)
				}
				if err = applet.Validate(action.OutputSchema, result.OutputJSON); err != nil {
					t.Fatal(err)
				}
				var doc map[string]json.RawMessage
				if err = json.Unmarshal([]byte(result.OutputJSON), &doc); err != nil {
					t.Fatal(err)
				}
				var projected map[string]json.RawMessage
				if raw, ok := doc["entries"]; ok {
					var entries []map[string]json.RawMessage
					if err = json.Unmarshal(raw, &entries); err != nil || len(entries) != 1 {
						t.Fatal("entries", err)
					}
					projected = entries[0]
					wantNext := "1"
					if action.Ref == workspaceSourcesAction {
						wantNext = "-1"
					}
					if string(doc["nextStart"]) != wantNext {
						t.Fatal("pagination lost", result.OutputJSON)
					}
				} else if raw, ok := doc["resource"]; ok {
					_ = json.Unmarshal(raw, &projected)
					if string(doc["text"]) != `"# Invented body"` || string(doc["format"]) != `"markdown"` || string(doc["revision"]) != `"read-revision"` {
						t.Fatal("read metadata lost")
					}
				} else {
					projected = doc
				}
				var ref ResourceRef
				if err = json.Unmarshal(projected["ref"], &ref); err != nil || ref.WorkspaceID != record.ID || ref.SourceID != source.ID {
					t.Fatal("resource identity lost", err)
				}
				if action.Ref != workspaceSourcesAction {
					var actions []string
					_ = json.Unmarshal(projected["actions"], &actions)
					if ref.Path != "item-01" || string(projected["url"]) != `"https://example.invalid/item-01"` || !reflect.DeepEqual(actions, item.Actions) {
						t.Fatal("item operations or provenance changed", result.OutputJSON)
					}
				}
			})
		}
	}
	if checked != 12 {
		t.Fatalf("only %d handlers checked", checked)
	}
	afterPage, err := v.list("/workspaces/fixture/source", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(afterPage)
	if string(before) != string(after) {
		t.Fatal("agent calls changed desktop fields")
	}
	rootItem, err := v.stat("/workspaces/fixture/source")
	if err != nil || !rootItem.Creates || rootItem.Glyph != "document" {
		t.Fatal("desktop Save As capability changed", err)
	}
}
