package workspaceops

import (
	"context"
	"path"
	"strings"

	"studio/internal/resource/localfs"
	"studio/internal/workspaces"
)

// ObserveFiles visits only paths the package and conflict choices name. The
// caller must positively establish rootExists before calling; an unavailable
// root must never be represented as a new folder.
func ObserveFiles(ctx context.Context, root string, rootExists bool, pkg *workspaces.TemplatePackage) (map[string]FileObservation, error) {
	out := map[string]FileObservation{}
	if pkg == nil || pkg.Template.Folder == nil {
		return out, nil
	}
	paths := append([]string{}, pkg.Template.Folder.Directories...)
	for _, f := range pkg.Template.Folder.Files {
		paths = append(paths, f.Path)
		ext := path.Ext(f.Path)
		paths = append(paths, strings.TrimSuffix(f.Path, ext)+".r"+decimal(pkg.Template.Revision)+ext)
	}
	folder := localfs.Folder{Root: root}
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !rootExists {
			out[p] = FileObservation{}
			continue
		}
		v, err := folder.Inspect(ctx, p)
		if err != nil {
			out[p] = FileObservation{Code: "path_unavailable"}
			continue
		}
		out[p] = FileObservation{Exists: !v.Missing, Directory: v.Directory, Revision: v.Revision, Text: v.Text}
	}
	return out, nil
}
