package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"studio/internal/acp"
	"studio/internal/agents"
	"studio/internal/applet"
	"studio/internal/applet/broker"
	applethost "studio/internal/applet/host"
	"studio/internal/foundation"
)

//go:embed foundation_handoff_applet.go
var handoffAppletSource []byte

//go:embed applet_mcp.go
var handoffMCPSource []byte

//go:embed foundation_applet_binding.go
var handoffBindingSource []byte

//go:embed applet_consent.go
var handoffConsentSource []byte

//go:embed applet_host.go
var handoffHostSource []byte

//go:embed foundation_switch_app.go
var handoffSwitchSource []byte

//go:embed provider_modules.go
var handoffProviderModuleSource []byte

//go:embed provider_codex.go
var handoffCodexPolicySource []byte

//go:embed provider_ollama.go
var handoffOllamaPolicySource []byte

//go:embed provider_antigravity.go
var handoffAntigravityPolicySource []byte

func handoffAppletSources() map[string][]byte {
	return map[string][]byte{"foundation_handoff_applet.go": handoffAppletSource, "applet_mcp.go": handoffMCPSource, "foundation_applet_binding.go": handoffBindingSource, "applet_consent.go": handoffConsentSource, "applet_host.go": handoffHostSource, "agents/read.go": agents.HandoffReadSource, "foundation/handoff_read.go": foundation.HandoffReadSource, "applet/broker/broker.go": broker.InvocationContextSource, "applet/broker/cancel_action.go": broker.ActionCancellationSource, "applet/host/cancel_owner.go": applethost.ActionOwnerSource, "foundation_switch_app.go": handoffSwitchSource, "provider_modules.go": handoffProviderModuleSource, "provider_codex.go": handoffCodexPolicySource, "provider_ollama.go": handoffOllamaPolicySource, "provider_antigravity.go": handoffAntigravityPolicySource}
}

// This opaque binding tag scopes cached invocation results as well as execution.
// It confers no authority without the authenticated live channel.
func handoffInvocationPrefix(channel appletChannel) string {
	if channel.handoff == nil {
		return ""
	}
	data, _ := json.Marshal([]any{channel.token, channel.session, channel.handoff.session, channel.handoff.generation})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]) + "_"
}
func (a *App) checkHandoffInvocationView(channel appletChannel, v AppletInvocation) error {
	if v.Action != handoffReadAction {
		return nil
	}
	if channel.handoff == nil || channel.lifetime == nil || channel.lifetime.Err() != nil || !strings.HasPrefix(v.ID, handoffInvocationPrefix(channel)) {
		return errors.New("this handoff invocation belongs to a retired channel")
	}
	_, err := a.foundation.ActiveHandoffPath(channel.lifetime, channel.session, channel.handoff.session, channel.handoff.generation)
	return err
}

func (a *App) checkHandoffRequestView(channel appletChannel, id string) error {
	// Inspect without Get's recovery behavior, preserving cancel/artifact
	// semantics for unrelated actions and leaving canonical errors to their path.
	v, err := readAppletInvocation(channel.workspace, id)
	if err != nil {
		return nil
	}
	return a.checkHandoffInvocationView(channel, v)
}

const handoffReadAction = "dinah.chat/read-handoff@1"

type handoffAppletOwner struct {
	chat, session, provider, path string
	generation                    int64
	conn                          agentConnection
}
type handoffAppletOwnerKey struct{}

// Binding precedes the first runtime Conversation on an initial opening. The
// durable attachment is available then; execution checks runtime ownership too.
func (a *App) handoffAppletBinding(c *appletChannel, chat string) *handoffAppletOwner {
	if a.foundation == nil || c == nil || c.conn == nil {
		return nil
	}
	current, err := a.foundation.Chat(context.Background(), chat)
	if err != nil {
		return nil
	}
	session, err := a.foundation.Session(context.Background(), current.ActiveSessionID)
	if err != nil {
		return nil
	}
	return &handoffAppletOwner{chat: chat, session: session.ID, provider: session.Provider, generation: current.Generation, conn: c.conn}
}

func (a *App) handoffInvocationContext(channel appletChannel) (context.Context, error) {
	if channel.handoff == nil || channel.lifetime == nil {
		return nil, errors.New("this channel has no current handoff attachment")
	}
	if err := channel.lifetime.Err(); err != nil {
		return nil, err
	}
	owner := *channel.handoff
	if owner.chat != channel.session || owner.conn != channel.conn {
		return nil, errors.New("handoff channel ownership changed")
	}
	path, err := a.foundation.ActiveHandoffPath(channel.lifetime, owner.chat, owner.session, owner.generation)
	if err != nil {
		return nil, errors.New("this chat has no current committed handoff export")
	}
	owner.path = path
	return context.WithValue(channel.lifetime, handoffAppletOwnerKey{}, owner), nil
}

type handoffAppletInput struct {
	Export       string  `json:"export"`
	Offset       int64   `json:"offset"`
	Length       *int    `json:"length"`
	Query        *string `json:"query"`
	MaxMatches   *int    `json:"maxMatches"`
	ContextBytes *int    `json:"contextBytes"`
}

func parseHandoffAppletInput(input string) (handoffAppletInput, error) {
	var p handoffAppletInput
	d := json.NewDecoder(strings.NewReader(input))
	d.DisallowUnknownFields()
	if err := d.Decode(&p); err != nil {
		return p, err
	}
	if p.Export != "" && p.Export != "full" || p.Offset < 0 {
		return p, errors.New("select only the current full export and a nonnegative byte offset")
	}
	if p.Query == nil {
		if p.MaxMatches != nil || p.ContextBytes != nil || p.Length != nil && (*p.Length < 1 || *p.Length > agents.HandoffPageBytes) {
			return p, errors.New("invalid byte-range read")
		}
	} else if p.Length != nil || len(*p.Query) < 1 || len(*p.Query) > 512 || p.MaxMatches != nil && (*p.MaxMatches < 1 || *p.MaxMatches > 20) || p.ContextBytes != nil && (*p.ContextBytes < 0 || *p.ContextBytes > 256) {
		return p, errors.New("invalid bounded literal search")
	}
	return p, nil
}

func handoffCaller(ctx context.Context) (handoffAppletOwner, error) {
	owner, ok := ctx.Value(handoffAppletOwnerKey{}).(handoffAppletOwner)
	inv, valid := applet.InvocationFromContext(ctx)
	if !ok || !valid || inv.OwnerKind != "chat" || inv.OwnerID != owner.chat || owner.conn == nil || owner.path == "" {
		return owner, errors.New("only the authenticated current chat may read its handoff")
	}
	if err := ctx.Err(); err != nil {
		return owner, err
	}
	return owner, nil
}

func (a *App) startHandoffInvocation(ctx context.Context, workspace, chat, id, input, digest string, deadline time.Time) (AppletInvocation, error) {
	b, err := a.appletHostService().Broker()
	if err != nil {
		return AppletInvocation{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.runtime.ConversationLocked(chat)
	if s == nil || !s.Open() || s.Switching() {
		return AppletInvocation{}, errors.New("the handoff chat is closing or changing provider")
	}
	// StartIDContext registers the worker without calling host callbacks inline.
	// The same mutex covers EndTurn's Switching transition before cancellation.
	return b.StartIDContext(ctx, workspace, "chat", chat, id, handoffReadAction, input, digest, deadline)
}

func (a *App) cancelChatHandoffReads(workspace, chat string) {
	a.appletMu.Lock()
	host := a.appletHost
	a.appletMu.Unlock()
	if host == nil {
		return
	}
	host.CancelActionOwner(workspace, "chat", chat, handoffReadAction)
}

func (a *App) joinHandoffReads() {
	a.appletMu.Lock()
	host := a.appletHost
	a.appletMu.Unlock()
	if host != nil {
		host.CancelAndJoinAction(handoffReadAction)
	}
}

// This action ignores persistent workspace grants and workspace-only unattended
// modes. Only the provider's explicit blanket full approval bypasses this ask.
func (a *App) handoffAppletConsent(ctx context.Context, v broker.Invocation) error {
	owner, err := handoffCaller(ctx)
	if err != nil {
		return err
	}
	p, err := parseHandoffAppletInput(v.InputJSON)
	if err != nil {
		return err
	}
	a.mu.Lock()
	s := a.runtime.ConversationLocked(owner.chat)
	settings := a.settings
	valid := s != nil && s.Open() && !s.Switching() && a.foundationConnectionLocked(s) == owner.conn
	if valid {
		session, generation := s.ProviderRunAttachment()
		valid = session == owner.session && generation == owner.generation
	}
	all := handoffReaderUnattended(owner.provider, settings)
	a.mu.Unlock()
	if !valid {
		return errors.New("the handoff attachment is no longer current")
	}
	if all {
		return ctx.Err()
	}
	kind := "read"
	if p.Query != nil {
		kind = "search"
	}
	call, _ := json.Marshal(map[string]any{"toolCallId": v.ID, "name": handoffReadAction, "kind": kind, "title": "Read the current full handoff export", "locations": []map[string]string{{"path": owner.path}}, "rawInput": json.RawMessage(v.InputJSON)})
	choice, ok := a.permissions().Ask(ctx, owner.chat, nil, call, []acp.PermissionOption{{OptionID: consentOnce, Name: "Allow", Kind: "allow_once"}, {OptionID: consentRefuse, Name: "Don't Allow", Kind: "reject_once"}})
	if err := ctx.Err(); err != nil {
		return err
	}
	if !ok || choice != consentOnce {
		return errRefused
	}
	return nil
}

func (a *App) readHandoffApplet(ctx context.Context, input string) (applet.Result, error) {
	p, err := parseHandoffAppletInput(input)
	if err != nil {
		return applet.Result{}, err
	}
	return a.withHandoffAppletFile(ctx, func(f *os.File, total int64) (agents.HandoffPage, error) {
		if p.Query == nil {
			length := 8192
			if p.Length != nil {
				length = *p.Length
			}
			return agents.ReadHandoffPage(ctx, f, total, p.Offset, length)
		}
		matches, around := 10, 128
		if p.MaxMatches != nil {
			matches = *p.MaxMatches
		}
		if p.ContextBytes != nil {
			around = *p.ContextBytes
		}
		return agents.SearchHandoffPage(ctx, f, total, p.Offset, *p.Query, matches, around)
	})
}

// The bounded processor runs while the current attachment and validated file
// are owned. The file closes before the lease releases on every return path.
func (a *App) withHandoffAppletFile(ctx context.Context, read func(*os.File, int64) (agents.HandoffPage, error)) (applet.Result, error) {
	owner, err := handoffCaller(ctx)
	if err != nil {
		return applet.Result{}, err
	}
	a.mu.Lock()
	s := a.runtime.ConversationLocked(owner.chat)
	a.mu.Unlock()
	if s == nil {
		return applet.Result{}, errors.New("the handoff chat is closed")
	}
	release, available := s.TryReadNativeAttachment()
	if !available {
		if err := ctx.Err(); err != nil {
			return applet.Result{}, err
		}
		return applet.Result{}, errors.New("the handoff attachment is unavailable or busy")
	}
	defer release()
	if err := ctx.Err(); err != nil {
		return applet.Result{}, err
	}
	a.mu.Lock()
	valid := a.runtime.ConversationLocked(owner.chat) == s && s.Open() && !s.Switching() && a.foundationConnectionLocked(s) == owner.conn
	session, generation := s.ProviderRunAttachment()
	a.mu.Unlock()
	if !valid || session != owner.session || generation != owner.generation {
		return applet.Result{}, errors.New("the handoff attachment changed during consent")
	}
	f, meta, err := a.foundation.OpenActiveHandoff(ctx, owner.chat, owner.session, owner.generation, owner.path)
	if err != nil {
		return applet.Result{}, err
	}
	defer f.Close()
	page, err := read(f, meta.Bytes)
	if err != nil {
		return applet.Result{}, err
	}
	if err = ctx.Err(); err != nil {
		return applet.Result{}, err
	}
	return builtinJSON(page)
}

func handoffReaderUnattended(provider string, s Settings) bool {
	m := providerModules[provider]
	return m.HandoffReadUnattended != nil && m.HandoffReadUnattended(s)
}

func handoffAppletAction() applet.Action {
	return applet.Action{Ref: handoffReadAction, Title: "Read the Current Handoff", Description: "Read or literally search only this authenticated chat's current full immutable handoff export. Select export full; never supply a path. Byte reads and search pages stay within 16384 encoded bytes. Search returns matching lines or bounded UTF-8 line slices with offset and matchOffset. Resume using nextOffset. Each invocation follows the current exact-file consent policy; no workspace grant applies.", Effect: "read", Replay: "once", Capabilities: []string{"chat.read"}, InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"export":{"enum":["full"]},"offset":{"type":"integer","minimum":0},"length":{"type":"integer","minimum":1,"maximum":16384},"query":{"type":"string","minLength":1,"maxLength":512},"maxMatches":{"type":"integer","minimum":1,"maximum":20},"contextBytes":{"type":"integer","minimum":0,"maximum":256}},"oneOf":[{"not":{"anyOf":[{"required":["query"]},{"required":["maxMatches"]},{"required":["contextBytes"]}]}},{"required":["query"],"not":{"required":["length"]}}]}`), OutputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["export","offset","nextOffset","totalBytes","eof","truncated"],"properties":{"export":{"const":"full"},"offset":{"type":"integer"},"nextOffset":{"type":"integer"},"totalBytes":{"type":"integer"},"eof":{"type":"boolean"},"truncated":{"type":"boolean"},"text":{"type":"string"},"matches":{"type":"array","maxItems":20,"items":{"type":"object","additionalProperties":false,"required":["offset","matchOffset","text","truncated"],"properties":{"offset":{"type":"integer"},"matchOffset":{"type":"integer"},"text":{"type":"string"},"truncated":{"type":"boolean"}}}}}}`)}
}
