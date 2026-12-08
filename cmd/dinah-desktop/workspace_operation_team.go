package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"studio/internal/acp"
	"studio/internal/bus"
	"studio/internal/layout"
	"studio/internal/providers"
	"studio/internal/sessionhost"
	"studio/internal/workspaceops"
	"studio/internal/workspaces"
)

// The team steps of a workspace operation (docs/design/wizard-host-contract.md,
// Mechanism 1). Each role's chat is made through the lifecycle's recorded
// allocation, with the operation record as the receipt owner: the dispatch
// obligation is written before the program is asked for a session, and the
// chat at the first documented success boundary. No brief is posted and no
// turn starts, except the once-only brief the person asked for.

// workspaceOperationCrash is a test seam called where an interrupted process
// would leave a step without its receipt.
var workspaceOperationCrash = func(point string) {}

func operationOrigin(r workspaceops.Record, item string) string { return r.ID + "\x00" + item }

func (a *App) operationWorkspacePath(r workspaceops.Record) (string, error) {
	a.mu.Lock()
	records := workspaces.Copy(a.settings.WorkspaceRecords)
	a.mu.Unlock()
	at := workspaces.Index(records, r.Workspace)
	if at < 0 {
		return "", errors.New("the operation's workspace is unavailable")
	}
	return workspaces.ExecutionPath(records[at]), nil
}

func templateRole(pkg *workspaces.TemplatePackage, id string) (workspaces.TemplateRole, bool) {
	if pkg == nil || pkg.Template.Team == nil {
		return workspaces.TemplateRole{}, false
	}
	for _, role := range append([]workspaces.TemplateRole{pkg.Template.Team.Lead}, pkg.Template.Team.Members...) {
		if role.ID == id {
			return role, true
		}
	}
	return workspaces.TemplateRole{}, false
}

func operationRoleReceipt(r workspaceops.Record, id string) *workspaceops.RoleReceipt {
	for _, item := range r.Items {
		if item.ID == id && item.Kind == "role" && item.Role != nil {
			c := *item.Role
			c.NotApplied = append([]workspaceops.NotApplied(nil), item.Role.NotApplied...)
			return &c
		}
	}
	return nil
}

// currentRoleReceipt reads the receipt the record now holds, including what
// the allocation callbacks wrote during this step.
func (a *App) currentRoleReceipt(id, item string) *workspaceops.RoleReceipt {
	v, err := a.operationService().Read(id)
	if err != nil {
		return nil
	}
	return operationRoleReceipt(v.Record, item)
}

// roleChatDiagnostic says where making a role's chat stopped, in Dinah's own
// words. A program's error text may contain a credential, so it never reaches
// the record or the log: only the host step that refused, or the protocol
// error code the program answered with, does.
func roleChatDiagnostic(err error) string {
	var stage *sessionhost.AllocationStageError
	if errors.As(err, &stage) {
		return "the host refused at its " + stage.Stage + " step, before the program was asked for a session"
	}
	var protocol *acp.Error
	if errors.As(err, &protocol) {
		return "the program answered with protocol error " + strconv.Itoa(protocol.Code)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "the request was cancelled or timed out"
	}
	return "the program was asked for a session and its answer could not be classified"
}

func (a *App) applyOperationRole(ctx context.Context, r workspaceops.Record, item workspaceops.PlannedItem, pkg *workspaces.TemplatePackage) (workspaceops.StepResult, error) {
	role, ok := templateRole(pkg, item.ID)
	if !ok {
		return workspaceops.StepResult{}, errors.New("the role intent is missing")
	}
	receipt := operationRoleReceipt(r, item.ID)
	if receipt == nil {
		receipt = &workspaceops.RoleReceipt{}
	}
	if item.Action == "same" {
		receipt.Chat = item.Expected
	}
	if receipt.Chat == "" {
		path, err := a.operationWorkspacePath(r)
		if err != nil {
			return workspaceops.StepResult{}, err
		}
		source, _ := json.Marshal([]string{"dinah.workspace-setup", r.Workspace, r.ID, "role:" + item.ID})
		sum := sha256.Sum256(source)
		service := a.operationService()
		_, err = a.sessionsLifecycle().NewRecorded(sessionhost.AllocationIntent{
			Source: hex.EncodeToString(sum[:]), Workspace: path, Provider: item.Desired,
			Kind: "workspace_role", Revision: r.PlanDigest,
		}, sessionhost.AllocationCallbacks{
			Dispatched: func() error {
				return service.NoteRole(r.ID, item.ID, func(x *workspaceops.RoleReceipt) {
					x.Dispatched, x.NotCreated, x.Settled, x.Program = true, false, "", item.Desired
				})
			},
			Received: func(native string) error {
				return service.NoteRole(r.ID, item.ID, func(x *workspaceops.RoleReceipt) { x.Native = native })
			},
			Finished: func(string, error) error { return nil },
		})
		latest := a.currentRoleReceipt(r.ID, item.ID)
		if err != nil {
			var notCreated *sessionhost.AllocationNotCreatedError
			if errors.As(err, &notCreated) && (latest == nil || latest.Chat == "") {
				if latest == nil {
					latest = &workspaceops.RoleReceipt{}
				}
				latest.NotCreated = true
				logf("workspace", "error", "operation %s could not make a chat for role %s with %s: %s", r.ID, item.ID, item.Desired, roleChatDiagnostic(err))
				return workspaceops.StepResult{State: "failed", Code: "chat_not_created", Reason: "The program did not make a chat for the role. The cause is in " + product.Name + "'s log.", Role: latest}, nil
			}
			logf("workspace", "error", "operation %s does not know whether a chat was made for role %s with %s: %s", r.ID, item.ID, item.Desired, roleChatDiagnostic(err))
			// The outcome is unknown, unless the chat was received; then a
			// resumed operation places it without asking for another one.
			return workspaceops.StepResult{}, err
		}
		if latest == nil || latest.Native == "" {
			return workspaceops.StepResult{}, errors.New("the made chat has no receipt")
		}
		workspaceOperationCrash("role-answered")
		chat, ok := a.operationChatFor(item.Desired, latest.Native)
		if !ok {
			return workspaceops.StepResult{}, errors.New("the made chat is not registered")
		}
		if err := service.NoteRole(r.ID, item.ID, func(x *workspaceops.RoleReceipt) { x.Chat = chat }); err != nil {
			return workspaceops.StepResult{}, err
		}
		latest.Chat = chat
		receipt = latest
		workspaceOperationCrash("role-received")
		a.sendChatStates()
	}
	chat := receipt.Chat
	busID := a.knownBusID(chat)
	if busID == "" {
		return workspaceops.StepResult{State: "failed", Code: "chat_unavailable", Reason: "The role's chat is not available on the bus.", Role: receipt}, nil
	}
	receipt.BusID = busID
	if item.Action == "same" {
		if receipt.Program == "" {
			receipt.Program = item.Desired
		}
		return workspaceops.StepResult{State: "succeeded", Resource: chat, Role: receipt}, nil
	}
	if _, err := a.RenameSession(chat, role.Title); err != nil {
		return workspaceops.StepResult{}, err
	}
	if role.Lead == "" {
		receipt.Lead, receipt.LeadChat, receipt.TeamRoom = "person", "", ""
		if err := a.busHost().With(func(b *bus.Bus) error { return b.SetRoleRemit(ctx, busID, busID, role.Remit) }); err != nil {
			return workspaceops.StepResult{}, err
		}
	} else {
		lead := operationRoleReceipt(r, role.Lead)
		if lead == nil || lead.BusID == "" {
			return workspaceops.StepResult{State: "failed", Code: "lead_missing", Reason: "The role's lead has no chat.", Role: receipt}, nil
		}
		var room string
		if err := a.busHost().With(func(b *bus.Bus) error {
			var err error
			room, err = b.SetLeadWithRemit(ctx, busID, lead.BusID, role.Remit)
			return err
		}); err != nil {
			return workspaceops.StepResult{}, err
		}
		receipt.Lead, receipt.LeadChat, receipt.TeamRoom = role.Lead, lead.Chat, room
	}
	a.teamsChanged()
	receipt.Program = item.Desired
	// The role's model is given when the program offers it; one it does not
	// is reported by name, and the chat keeps the model it has. The chat's
	// own list of models decides, over the saved list the plan read.
	var notApplied []workspaceops.NotApplied
	for _, n := range item.NotApplied {
		if n.ID != "model" || item.Model == "" {
			notApplied = append(notApplied, n)
		}
	}
	if item.Model != "" {
		if err := a.followModel(chat, item.Model); err != nil {
			why := err.Error()
			notApplied = append(notApplied, workspaceops.NotApplied{ID: "model", Reason: fmt.Sprintf("%s%s, so the chat uses model %q.", strings.ToUpper(why[:1]), why[1:], a.teamEffectiveModel(chat))})
		}
	}
	receipt.Model = a.teamEffectiveModel(chat)
	receipt.NotApplied = notApplied
	return workspaceops.StepResult{State: "succeeded", Resource: chat, Role: receipt, NotApplied: notApplied}, nil
}

func (a *App) applyOperationGroup(ctx context.Context, r workspaceops.Record, item workspaceops.PlannedItem, pkg *workspaces.TemplatePackage) (workspaceops.StepResult, error) {
	if item.Action == "same" {
		return workspaceops.StepResult{State: "succeeded", Resource: item.Expected}, nil
	}
	if pkg == nil || pkg.Template.Team == nil {
		return workspaceops.StepResult{}, errors.New("the group intent is missing")
	}
	var group *workspaces.TemplateGroup
	for i := range pkg.Template.Team.Groups {
		if pkg.Template.Team.Groups[i].ID == item.ID {
			group = &pkg.Template.Team.Groups[i]
		}
	}
	if group == nil {
		return workspaceops.StepResult{}, errors.New("the group intent is missing")
	}
	var members []string
	for _, id := range group.Members {
		receipt := operationRoleReceipt(r, id)
		if receipt == nil || receipt.BusID == "" {
			return workspaceops.StepResult{State: "failed", Code: "member_missing", Reason: "A member of the group has no chat."}, nil
		}
		members = append(members, receipt.BusID)
	}
	budget := bus.NoTurnBudget
	if group.TurnBudget != nil {
		budget = *group.TurnBudget
	}
	var key string
	// The starter's group may have the title of a group chat that is already on this computer, as when it was
	// prepared from a team here. The new workspace's group then takes the title with the workspace's name after it,
	// and a number if that is taken too, so that the step lands and the title tells the two apart.
	var err error
	for try := 0; try < 20; try++ {
		title := group.Title
		if try == 1 {
			title += " (" + groupSuffix(r) + ")"
		} else if try > 1 {
			title += " (" + groupSuffix(r) + " " + strconv.Itoa(try) + ")"
		}
		err = a.busHost().With(func(b *bus.Bus) error {
			var e error
			key, _, e = b.CreateKeyedGroup(ctx, operationOrigin(r, item.ID), title, members, budget)
			return e
		})
		if !errors.Is(err, bus.ErrGroupTitleTaken) {
			break
		}
	}
	if errors.Is(err, bus.ErrGroupTitleTaken) {
		return workspaceops.StepResult{State: "failed", Code: "group_title_taken", Reason: "Other group chats already have this title and the ones made from it, so the team's group chat was not made."}, nil
	}
	if err != nil {
		// The person is told in a sentence; the cause stays in the log.
		logf("workspace", "error", "operation %s could not make the group chat for %s: %v", r.ID, item.ID, err)
		return workspaceops.StepResult{State: "failed", Code: "group_failed", Reason: "The team's group chat could not be made. Create the workspace again, or leave the team out."}, nil
	}
	workspaceOperationCrash("group-made")
	a.teamsChanged()
	return workspaceops.StepResult{State: "succeeded", Resource: key}, nil
}

func (a *App) applyOperationBrief(ctx context.Context, r workspaceops.Record, item workspaceops.PlannedItem, pkg *workspaces.TemplatePackage) (workspaceops.StepResult, error) {
	role, ok := templateRole(pkg, item.Key)
	if !ok {
		return workspaceops.StepResult{}, errors.New("the brief intent is missing")
	}
	receipt := operationRoleReceipt(r, item.Key)
	if receipt == nil || receipt.BusID == "" {
		return workspaceops.StepResult{State: "failed", Code: "role_missing", Reason: "The brief's role has no chat."}, nil
	}
	var id int64
	err := a.busHost().With(func(b *bus.Bus) error {
		var err error
		id, _, err = b.SendKeyedFromPerson(ctx, operationOrigin(r, item.ID), receipt.BusID, role.Brief)
		return err
	})
	if err != nil {
		return workspaceops.StepResult{}, err
	}
	workspaceOperationCrash("brief-sent")
	return workspaceops.StepResult{State: "succeeded", Resource: strconv.FormatInt(id, 10)}, nil
}

// reconcileOperationTeamItem settles an interrupted team step by its receipt.
// A role that was never dispatched, or proven not made, may be tried again; a
// role whose chat was received goes on to placement with that chat; any other
// dispatched role is unknown until the person settles it. Groups and briefs
// are settled exactly by the origin row written with their effect.
func (a *App) reconcileOperationTeamItem(ctx context.Context, r workspaceops.Record, item workspaceops.PlannedItem) (workspaceops.StepResult, error) {
	if item.Kind == "role" {
		receipt := operationRoleReceipt(r, item.ID)
		if receipt == nil || !receipt.Dispatched || receipt.NotCreated || receipt.Chat != "" {
			return workspaceops.StepResult{State: "pending"}, nil
		}
		// The program answered but the process ended before the receipt
		// had Dinah's chat ID: find the chat its session was attached to.
		if receipt.Native != "" {
			if chat, ok := a.operationChatFor(item.Desired, receipt.Native); ok {
				receipt.Chat = chat
				return workspaceops.StepResult{State: "pending", Role: receipt}, nil
			}
		}
		return workspaceops.StepResult{State: "unknown"}, nil
	}
	var kind, resource string
	err := a.busHost().With(func(b *bus.Bus) error {
		var err error
		kind, resource, err = b.OperationOrigin(ctx, operationOrigin(r, item.ID))
		return err
	})
	if errors.Is(err, bus.ErrNotFound) {
		return workspaceops.StepResult{State: "pending"}, nil
	}
	if err != nil {
		return workspaceops.StepResult{}, err
	}
	if (item.Kind == "group" && kind != "group") || (item.Kind == "brief" && kind != "message") {
		return workspaceops.StepResult{State: "unknown"}, nil
	}
	return workspaceops.StepResult{State: "succeeded", Resource: resource}, nil
}

// operationChatFor finds Dinah's chat for a program's own session ID. Without
// the chat store, as in a test host, the two are the same.
func (a *App) operationChatFor(program, native string) (string, bool) {
	if a.foundation == nil {
		return native, native != ""
	}
	chat, err := a.foundation.ChatForNativeSession(context.Background(), normalizedProvider(program), native)
	return chat, err == nil && chat != ""
}

// checkOperationChat accepts a chat the person picked to settle a role: a chat
// of the operation's workspace on the bus that reports to nobody.
func (a *App) checkOperationChat(ctx context.Context, r workspaceops.Record, chat string) error {
	path, err := a.operationWorkspacePath(r)
	if err != nil {
		return err
	}
	busID := a.knownBusID(chat)
	if busID == "" {
		return errors.New("the chat is not on the bus")
	}
	return a.busHost().With(func(b *bus.Bus) error {
		s, err := b.Session(ctx, busID)
		if err != nil {
			return err
		}
		if !layout.SamePath(s.WorkspacePath, path) {
			return errors.New("the chat belongs to another workspace")
		}
		lead, _, err := b.LeadOf(ctx, busID)
		if err != nil {
			return err
		}
		if lead != "" {
			return errors.New("the chat already reports to a lead")
		}
		return nil
	})
}

// operationTeamPrograms says whether this build offers each program the
// package's roles would use.
// operationTeamModels reads, for each program, the models in its last saved
// option list, so the plan can say before the person confirms which
// requested models a program does not offer.
func (a *App) operationTeamModels(programs map[string]bool) map[string][]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string][]string{}
	for program := range programs {
		catalog := a.settings.ProviderCatalogs[program]
		if !providers.For(program).OwnPreferences {
			catalog = a.settings.Catalog
		}
		for _, o := range catalog {
			if o.Category != "model" {
				continue
			}
			values := judgeOptionValues(o)
			if len(values) == 0 {
				continue
			}
			for _, v := range values {
				out[program] = append(out[program], v.Value)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func operationTeamPrograms(req workspaceops.PlanRequest, pkg *workspaces.TemplatePackage) map[string]bool {
	if pkg == nil || pkg.Template.Team == nil {
		return nil
	}
	programs := map[string]bool{}
	for _, role := range append([]workspaces.TemplateRole{pkg.Template.Team.Lead}, pkg.Template.Team.Members...) {
		program := role.Provider
		if chosen := req.Choices[role.ID].Provider; chosen != "" {
			program = chosen
		}
		programs[program] = program != "" && product.Offers(program)
	}
	return programs
}

// SettleOperationItem records the person's answer for a role whose chat step
// has an unknown outcome. It belongs to the trusted page bridge, like Stop.
func (a *App) SettleOperationItem(id, item, resolution, chat, token string) (workspaceops.View, error) {
	result, err := a.operationService().Settle(a.workspaceOperationContext(true), id, item, resolution, chat, token)
	return result, workspaceops.PublicError(err)
}

// groupSuffix is what tells a new workspace's group chat from one of the same title: the workspace's name, or its
// folder's name when it has none.
func groupSuffix(r workspaceops.Record) string {
	if name := strings.TrimSpace(r.Name); name != "" {
		return name
	}
	return filepath.Base(r.Target)
}
