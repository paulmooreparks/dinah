package main

import (
	"errors"
	"html"
	"path"
	"sort"
	"strings"

	"studio/internal/preview"
	"studio/internal/resource"
	"studio/internal/workspaces"
)

/* A source of a registered kind other than a local folder (a wiki's page
   tree, an issue tracker's project) is listed, read and previewed through
   its resource provider (internal/resource), which the kind registered
   with package workspaces (docs/design/source-kinds.md). Nothing here knows
   a kind: an entry lists when the provider lists it as a folder, reads when
   the provider reads text, opens in the Editor when the provider takes a
   snapshot, and opens in the browser when the entry has an address. A local
   folder keeps its own path (workspace_resources.go), which confines opens
   to the folder and governs agents' reads. */

// providerOf is the resource provider of a source that is not a local folder.
func (s workspaceResourceService) providerOf(source WorkspaceSource) (any, error) {
	p, err := s.resolver().ProviderOf(s.ctx, source)
	if errors.Is(err, resource.ErrUnsupported) {
		return nil, errors.New("unsupported workspace source")
	}
	return p, err
}

// providerSourceItem is the row of a source that is not a local folder: a
// folder that lists, when the build has a provider for its kind, and
// otherwise a source kept for a build that does.
func providerSourceItem(record WorkspaceRecord, source WorkspaceSource) ResourceItem {
	item := ResourceItem{Ref: ResourceRef{WorkspaceID: record.ID, SourceID: source.ID}, Title: source.Name, Kind: source.Kind, Directory: true, Actions: []string{"list"}}
	if !workspaces.HasProvider(source.Kind) {
		item.Directory, item.Unavailable, item.Actions = false, true, []string{}
	}
	if k, ok := workspaces.LookupSourceKind(source.Kind); ok {
		item.Glyph = k.Glyph
		if k.URL != nil {
			item.URL = k.URL(source)
		}
		if item.URL != "" && !item.Unavailable {
			item.Actions = append(item.Actions, "open-external")
		}
	}
	return item
}

// creates says whether a provider makes new documents, so that its folders
// are offered as places to save one.
func creates(p any) bool {
	_, ok := p.(resource.DocumentCreator)
	return ok
}

// sourceRootItem gives listings and lookups the same creation capability.
// A listing can keep the source's metadata when its provider is unavailable,
// but must not offer creation without a resolved DocumentCreator.
func (s workspaceResourceService) sourceRootItem(record WorkspaceRecord, source WorkspaceSource) (ResourceItem, error) {
	item := workspaceSourceResource(record, source)
	if source.Kind == "local-folder" {
		return item, nil
	}
	p, err := s.providerOf(source)
	if err != nil {
		return item, err
	}
	item.Creates = creates(p)
	return item, nil
}

// statusOf is an entry's status as the page draws it, or nil when the entry
// has none. A status without words is no status, and a state the badge does
// not have is drawn as the plain badge.
func statusOf(s resource.Status) *ResourceStatus {
	label := strings.Join(strings.Fields(s.Label), " ")
	if label == "" {
		return nil
	}
	return &ResourceStatus{Label: label, State: s.ShownState()}
}

// countOf is a folder's count as the page reads it, or nil when the count is
// not known. A count below zero is no count. The item gets a number of its
// own, so that a provider that changes its entry later changes no item.
func countOf(folder bool, n *int) *int {
	if !folder || n == nil || *n < 0 {
		return nil
	}
	count := *n
	return &count
}

// providerItem is a provider's entry as the Files applet shows it.
func providerItem(parent ResourceRef, source WorkspaceSource, e resource.Entry, makes bool) ResourceItem {
	ref := parent
	ref.Path = path.Join(parent.Path, e.Name)
	item := ResourceItem{Ref: ref, Title: e.Title, Kind: e.Kind, Directory: e.Folder, Revision: e.Revision, URL: e.URL, Glyph: e.Glyph, Status: statusOf(e.Status), Changed: e.Changed, Count: countOf(e.Folder, e.Count), ChangedCount: countOf(e.Folder, e.ChangedCount), Actions: []string{}}
	if item.Title == "" {
		item.Title = e.Name
	}
	if item.Kind == "" {
		if e.Folder {
			item.Kind = "directory"
		} else {
			item.Kind = "file"
		}
	}
	if !e.Folder {
		item.Size = e.Size
	}
	item.Creates = makes && e.Folder && e.Document
	switch {
	case e.Folder && e.Document:
		item.Actions = append(item.Actions, "list", "read", "preview")
		// A source declines Edit on an entry its product opens elsewhere
		// (resource.Entry.NoEdit).
		if !e.NoEdit {
			item.Actions = append(item.Actions, "edit")
		}
	case e.Folder:
		item.Actions = append(item.Actions, "list")
	default:
		if editorOpens(e.Name, e.Size) {
			item.Actions = append(item.Actions, "read", "preview")
			if e.Editable && !e.NoEdit {
				item.Actions = append(item.Actions, "edit")
			}
		}
		if imagePreviewable(e.Name, e.Size) {
			item.Actions = append(item.Actions, "preview")
		}
	}
	if e.URL != "" {
		item.Actions = append(item.Actions, "open-external")
	}
	return item
}

// orderEntries puts a folder's entries in the order they are shown in. A
// folder that has an order of its source's own keeps it
// (resource.OrderedLister). Every other folder has its folders first and
// each by name.
func orderEntries(provider any, folder string, entries []resource.Entry) {
	if ordered, ok := provider.(resource.OrderedLister); ok && ordered.ListsInOrder(folder) {
		return
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return folderOrder(entries[i].Folder, providerSortName(entries[i]), entries[j].Folder, providerSortName(entries[j]))
	})
}

// listProvider lists a folder of a source through its provider's Lister.
func (s workspaceResourceService) listProvider(ref ResourceRef, source WorkspaceSource, start, limit int) (ResourcePage, error) {
	out := ResourcePage{Entries: []ResourceItem{}, NextStart: -1}
	p, err := s.providerOf(source)
	if err != nil {
		return out, err
	}
	lister, ok := p.(resource.Lister)
	if !ok {
		return out, errors.New("this source does not list its contents")
	}
	folder := ref.Path
	if folder == "" {
		folder = "."
	}
	entries, err := lister.List(s.ctx, folder)
	if err != nil {
		return out, err
	}
	orderEntries(p, folder, entries)
	if start >= len(entries) {
		return out, nil
	}
	entries = entries[start:]
	if len(entries) > limit {
		out.NextStart = start + limit
		entries = entries[:limit]
	}
	makes := creates(p)
	for _, e := range entries {
		out.Entries = append(out.Entries, providerItem(ref, source, e, makes))
	}
	return out, nil
}

func providerSortName(e resource.Entry) string {
	if e.Title != "" {
		return e.Title
	}
	return e.Name
}

// statProvider describes one entry of a source through its provider: the
// source's own row at the root, else the entry as its folder lists it.
func (s workspaceResourceService) statProvider(record WorkspaceRecord, ref ResourceRef, source WorkspaceSource) (ResourceItem, error) {
	if ref.Path == "" || ref.Path == "." {
		return s.sourceRootItem(record, source)
	}
	p, err := s.providerOf(source)
	if err != nil {
		return ResourceItem{}, err
	}
	lister, ok := p.(resource.Lister)
	if !ok {
		return ResourceItem{}, errors.New("this source does not list its contents")
	}
	parent := ref
	parent.Path = path.Dir(ref.Path)
	if parent.Path == "." {
		parent.Path = ""
	}
	folder := parent.Path
	if folder == "" {
		folder = "."
	}
	entries, err := lister.List(s.ctx, folder)
	if err != nil {
		return ResourceItem{}, err
	}
	name := path.Base(ref.Path)
	for _, e := range entries {
		if e.Name == name {
			return providerItem(parent, source, e, creates(p)), nil
		}
	}
	return ResourceItem{}, resourceMissing(resource.ErrNotFound, ref.Path)
}

// readProvider reads an entry as text: through the provider's TextReader,
// or its Snapshotter when it has no reader.
func (s workspaceResourceService) readProvider(record WorkspaceRecord, ref ResourceRef, source WorkspaceSource) (ResourceRead, error) {
	item, err := s.statProvider(record, ref, source)
	if err != nil {
		return ResourceRead{}, err
	}
	p, err := s.providerOf(source)
	if err != nil {
		return ResourceRead{}, err
	}
	var text resource.Text
	switch r := p.(type) {
	case resource.TextReader:
		text, err = r.ReadText(s.ctx, ref.Path)
	case resource.Snapshotter:
		var shot resource.Snapshot
		shot, err = r.Snapshot(s.ctx, ref.Path)
		text = resource.Text{Text: shot.Text, Revision: shot.Revision, Format: shot.Format}
	default:
		return ResourceRead{}, errors.New("this source does not read its contents as text")
	}
	if err != nil {
		return ResourceRead{}, resourceMissing(err, ref.Path)
	}
	if len(text.Text) > 1<<20 {
		return ResourceRead{}, errors.New("the resource exceeds the 1 MiB text limit")
	}
	if text.Format == "" {
		text.Format = "text"
	}
	if text.Revision != "" {
		item.Revision = text.Revision
	}
	return ResourceRead{Resource: item, Text: text.Text, Format: text.Format, Revision: item.Revision}, nil
}

// previewProvider previews an entry: a picture through the provider's
// BlobReader, and anything else from its text.
func (s workspaceResourceService) previewProvider(record WorkspaceRecord, ref ResourceRef, source WorkspaceSource) (ResourcePreview, error) {
	if resourceImageExtension(ref.Path) {
		item, err := s.statProvider(record, ref, source)
		if err != nil {
			return ResourcePreview{}, err
		}
		name := path.Base(ref.Path)
		return ResourcePreview{Resource: item, Format: "image", Blocks: []preview.Block{{Line: 1, HTML: `<img class="dinah-attachment-image" data-attachment="` + html.EscapeString(name) + `" alt="` + html.EscapeString(name) + `"/>`}}, Problems: []Problem{}}, nil
	}
	read, err := s.readProvider(record, ref, source)
	if err != nil {
		return ResourcePreview{}, err
	}
	if read.Format != "markdown" {
		return ResourcePreview{Resource: read.Resource, Blocks: []preview.Block{{Line: 1, HTML: "<pre><code>" + html.EscapeString(read.Text) + "</code></pre>"}}, Problems: []Problem{}}, nil
	}
	// A kind that draws its documents as its site would draws the preview.
	if k, ok := workspaces.LookupSourceKind(source.Kind); ok && k.Preview != nil {
		drawn, found := k.Preview(read.Text)
		blocks := make([]preview.Block, 0, len(drawn))
		for _, b := range drawn {
			blocks = append(blocks, preview.Block{Line: b.Line, HTML: b.HTML})
		}
		problems := []Problem{}
		for _, p := range found {
			problems = append(problems, Problem{Line: 1, Severity: "warning", Message: p})
		}
		return ResourcePreview{Resource: read.Resource, Blocks: blocks, Problems: problems}, nil
	}
	blocks, problems := markdownPreview(read.Text)
	return ResourcePreview{Resource: read.Resource, Blocks: blocks, Problems: problems}, nil
}

// blobProvider reads a file of a source by its path, for a picture the
// Files applet shows, through the provider's BlobReader.
func (s workspaceResourceService) blobProvider(ref ResourceRef, source WorkspaceSource) ([]byte, error) {
	p, err := s.providerOf(source)
	if err != nil {
		return nil, err
	}
	reader, ok := p.(resource.BlobReader)
	if !ok {
		return nil, errors.New("this source does not provide its files")
	}
	data, err := reader.ReadBlob(s.ctx, ref.Path)
	if err != nil {
		return nil, resourceMissing(err, ref.Path)
	}
	if len(data) > workspaceAttachmentLimit {
		return nil, errors.New("the file exceeds the 20 MiB preview limit")
	}
	return data, nil
}

// attachmentProvider reads a picture a document of a source shows, by the
// name the document uses, through the provider's FileSource.
func (s workspaceResourceService) attachmentProvider(ref ResourceRef, source WorkspaceSource, name string) ([]byte, error) {
	p, err := s.providerOf(source)
	if err != nil {
		return nil, err
	}
	// A picture that is itself an entry of the source, as the Files applet
	// shows one, is read by its own path: it is no document with files
	// beside it, and a source need not read files beside a file.
	if _, reads := p.(resource.BlobReader); reads && resourceImageExtension(ref.Path) && path.Base(ref.Path) == name {
		return s.blobProvider(ref, source)
	}
	files, ok := p.(resource.FileSource)
	if !ok {
		return nil, errors.New("this source does not provide image attachments")
	}
	data, err := files.ReadFile(s.ctx, ref.Path, strings.TrimPrefix(name, "./"))
	if err != nil {
		if errors.Is(err, resource.ErrNotFound) {
			return nil, errAttachmentNotFound
		}
		return nil, err
	}
	if len(data) > workspaceAttachmentLimit {
		return nil, errors.New("the image exceeds the 20 MiB preview limit")
	}
	return data, nil
}

// DocumentFilesMount is the virtual path of the folder that holds the files
// of a document of a source that is not a folder of files, such as the
// attachments of a wiki page, or "" when the source keeps none in a folder
// of its own (resource.FileFolder). A document that shows a file by a path
// of its own, as a saved diagram, has the path read from there
// (content-host.js, findFolder). A file in a folder of files needs no such
// answer: its folder is the one it is in.
func (a *App) DocumentFilesMount(ref ResourceRef) (string, error) {
	s := a.resourceService()
	source, err := s.source(ref)
	if err != nil {
		return "", err
	}
	if source.Kind == "local-folder" {
		return "", nil
	}
	p, err := s.providerOf(source)
	if err != nil {
		return "", err
	}
	folder, ok := p.(resource.FileFolder)
	if !ok {
		return "", nil
	}
	at := folder.FilesFolder(ref.Path)
	if at == "" {
		return "", nil
	}
	item, err := (workspaceVFS{service: s}).statRef(ResourceRef{WorkspaceID: ref.WorkspaceID, SourceID: ref.SourceID, Path: at})
	if err != nil {
		return "", nil
	}
	return item.Path, nil
}
