package main

import (
	"context"
	"errors"
	"testing"

	"studio/internal/resource"
	"studio/internal/workspaces"
)

type rootReadProvider struct{}

func (rootReadProvider) List(context.Context, string) ([]resource.Entry, error) { return nil, nil }

type rootCreateProvider struct{ rootReadProvider }

func (rootCreateProvider) CreateDocument(context.Context, string, resource.Edit) (resource.Written, error) {
	return resource.Written{}, errors.New("this test must not write")
}

func TestSourceRootCreationCapabilityAgreesAcrossListingsAndLookups(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		provider any
		failure  bool
		creates  bool
	}{
		{"test-root-create", rootCreateProvider{}, false, true},
		{"test-root-read", rootReadProvider{}, false, false},
		{"test-root-failed", nil, true, false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			workspaces.RegisterSourceKind(tc.kind, workspaces.SourceKind{Label: "Test Source", Provider: func(workspaces.Resolver, context.Context, workspaces.Source) (any, error) {
				if tc.failure {
					return nil, errors.New("provider unavailable")
				}
				return tc.provider, nil
			}})
			source := WorkspaceSource{ID: "source", Kind: tc.kind, Name: "Notes", MountAlias: "notes"}
			service, ref := resourceTestService(t, source)
			service.app.settings.WorkspaceRecords[0].MountAlias = "resources"
			record := service.app.settings.WorkspaceRecords[0]
			v := workspaceVFS{service: service}
			roots, err := v.sourceRoots(record.ID)
			if err != nil || len(roots.Entries) != 1 {
				t.Fatalf("source roots: %+v %v", roots, err)
			}
			if roots.Entries[0].Creates != tc.creates {
				t.Errorf("source listing creates=%t, want %t", roots.Entries[0].Creates, tc.creates)
			}
			mounts, err := v.list("/workspaces/resources", 0, 50)
			if err != nil || len(mounts.Entries) != 1 {
				t.Fatalf("mount listing: %+v %v", mounts, err)
			}
			if mounts.Entries[0].Creates != tc.creates {
				t.Errorf("mount listing creates=%t, want %t", mounts.Entries[0].Creates, tc.creates)
			}
			item, err := v.stat("/workspaces/resources/notes")
			if err != nil || item.Creates != tc.creates {
				t.Errorf("mount lookup creates=%t err=%v", item.Creates, err)
			}
			for _, path := range []string{"", "."} {
				ref.Path = path
				item, err := service.statProvider(record, ref, source)
				if (err != nil) != tc.failure || item.Creates != tc.creates {
					t.Errorf("provider lookup %q creates=%t err=%v", path, item.Creates, err)
				}
			}
		})
	}
}
