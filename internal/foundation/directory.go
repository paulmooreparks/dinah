package foundation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"strings"
)

func foldCatalog(text string) string { return cases.Lower(language.Und).String(text) }
func workspaceKey(path string) string {
	return foldCatalog(strings.TrimRight(strings.ReplaceAll(path, "\\", "/"), "/"))
}

type DirectoryQuery struct {
	After     string `json:"after"`
	Workspace string `json:"workspace"`
	Filter    string `json:"filter"`
}
type DirectoryPage struct {
	Chats   []Chat `json:"chats"`
	After   string `json:"after"`
	HasMore bool   `json:"hasMore"`
}
type directoryCursor struct {
	At        int64  `json:"at,string"`
	ID        string `json:"id"`
	Workspace string `json:"workspace"`
	Filter    string `json:"filter"`
}

// ReadDirectory queries indexed chat metadata, with predicates before the page limit.
func (s *Store) ReadDirectory(ctx context.Context, q DirectoryQuery) (DirectoryPage, error) {
	out := DirectoryPage{Chats: []Chat{}}
	ws, filter := workspaceKey(q.Workspace), foldCatalog(q.Filter)
	if !small(q.Workspace) || !small(q.Filter) || len(q.After) > 16384 {
		return out, ErrInvalid
	}
	where := "c.deleting=0 AND c.visible=1"
	args := []any{}
	if ws != "" {
		where += " AND c.workspace_key=?"
		args = append(args, ws)
	}
	if filter != "" {
		where += " AND instr(c.search_title,?)>0"
		args = append(args, filter)
	}
	if q.After != "" {
		data, err := base64.RawURLEncoding.DecodeString(q.After)
		if err != nil {
			return out, ErrInvalid
		}
		var cursor directoryCursor
		if json.Unmarshal(data, &cursor) != nil || cursor.ID == "" || cursor.Workspace != ws || cursor.Filter != filter {
			return out, ErrInvalid
		}
		where += " AND (c.updated_at<? OR (c.updated_at=? AND c.id>?))"
		args = append(args, cursor.At, cursor.At, cursor.ID)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT c.id,c.workspace,c.title,c.active_session,c.generation,c.updated_at,COALESCE(p.provider,''),COALESCE(p.model,''),c.head,EXISTS(SELECT 1 FROM imported_unavailable_history u WHERE u.chat_id=c.id) FROM chats c LEFT JOIN provider_sessions p ON p.id=c.active_session WHERE "+where+" ORDER BY c.updated_at DESC,c.id LIMIT 101", args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var chat Chat
		var at int64
		if err = rows.Scan(&chat.ID, &chat.Workspace, &chat.Title, &chat.ActiveSessionID, &chat.Generation, &at, &chat.Provider, &chat.Model, &chat.Head, &chat.HistoryUnavailable); err != nil {
			return out, err
		}
		if len(out.Chats) == 100 {
			out.HasMore = true
			break
		}
		chat.UpdatedAt = formatChatActivity(at)
		out.Chats = append(out.Chats, chat)
		cursor, _ := json.Marshal(directoryCursor{At: at, ID: chat.ID, Workspace: ws, Filter: filter})
		out.After = base64.RawURLEncoding.EncodeToString(cursor)
	}
	return out, rows.Err()
}
