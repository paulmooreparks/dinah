package services

import (
	"context"
	"errors"
	"sort"
	"time"

	"studio/internal/judge"
	"studio/internal/servicechats"
	"studio/internal/taskhost"
	"studio/internal/templateprep"
	"studio/internal/workspaceops"
)

// PreparationPorts contains only preparation reads and unconfirmed planning.
// The trusted host captures consumer identity when it creates these ports.
type PreparationPorts struct {
	Files    templateprep.TemplatePreparationFiles
	Planning workspaceops.PlanningPort
	Roles    PreparationRoles
	Judge    PreparationJudge
}

// PreparationRoles reads the roles of a workspace's teams and saves a role's
// description (its remit). Role IDs are the inventory's role item IDs.
//
// Evidence is what a role was told and has said, for drafting its
// description: the brief its lead posted when it started it, empty when there
// is none, and the messages it then sent to its team, oldest first, the newest
// that fit maxBytes (at most 65536).
type PreparationRoles interface {
	List(ctx context.Context, workspaceID string) ([]templateprep.PreparationRole, error)
	SaveRemit(ctx context.Context, workspaceID, roleID, remit string) error
	Evidence(ctx context.Context, workspaceID, roleID string, maxBytes int) (brief string, said []string, err error)
}

// PreparationJudge gives the judge set the person chose for a declared kind,
// and whether that judge runs on this computer, so a product can call its own
// kinds with judge.Call and tell the person before anything leaves it.
type PreparationJudge interface {
	For(ctx context.Context, kind string) (set *judge.Judges, local bool, err error)
}

// PreparationOwner belongs to trusted composition and never reaches the adapter.
// CloseAdmission revokes authority and cancels calls before Shutdown joins them.
type PreparationOwner interface {
	CloseAdmission()
	Shutdown(context.Context) error
}
type PreparationWindowFactory func(PreparationPorts) (Service, Participant, error)
type PreparationBinder func(string) (PreparationPorts, PreparationOwner, error)

var preparationWindowFactories = map[string]PreparationWindowFactory{}

func RegisterPreparationWindow(name, displayName string, pages []string, make PreparationWindowFactory) {
	if !namePattern.MatchString(name) || make == nil || displayName == "" || len(displayName) > 256 {
		panic("services: invalid preparation service registration")
	}
	for _, page := range pages {
		if !namePattern.MatchString(page) {
			panic("services: invalid owned page identity")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if registry[name] != nil || windowFactories[name] != nil || chatWindowFactories[name] != nil || preparationWindowFactories[name] != nil {
		panic("services: service registered twice: " + name)
	}
	preparationWindowFactories[name] = make
	windowPresentations[name] = WindowPresentation{Name: displayName, Pages: append([]string(nil), pages...)}
}

// NewWindowWithPreparation constructs App-lifetime services. Closing an applet
// pane does not close this Window or authenticate a different consumer. When
// constructor cleanup fails, the returned Window retains ownership and must be
// shut down again with a fresh context. It exposes no callable services.
func NewWindowWithPreparation(host *taskhost.Window, chats *servicechats.Window, bind PreparationBinder) (*Window, error) {
	w, err := NewWindowWithChats(host, chats)
	cleanup := func(cause error) (*Window, error) {
		if host != nil {
			host.CloseAdmission()
		}
		if chats != nil {
			chats.CloseAdmission()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if cleanupErr := w.Shutdown(ctx); cleanupErr != nil {
			return w, errors.Join(cause, cleanupErr)
		}
		return nil, cause
	}
	if err != nil {
		return cleanup(err)
	}
	mu.RLock()
	makers := map[string]PreparationWindowFactory{}
	for name, make := range preparationWindowFactories {
		makers[name] = make
		w.display[name] = windowPresentations[name]
	}
	mu.RUnlock()
	if len(makers) > 0 && bind == nil {
		return cleanup(errors.New("preparation binding is unavailable"))
	}
	names := make([]string, 0, len(makers))
	for name := range makers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		ports, owner, err := bind(name)
		if owner != nil {
			w.preparationOwners = append(w.preparationOwners, owner)
		}
		if err != nil {
			return cleanup(err)
		}
		if owner == nil {
			return cleanup(errors.New("preparation binding requires a lifecycle owner"))
		}
		service, participant, err := makers[name](ports)
		if participant != nil {
			w.participants = append(w.participants, participant)
		}
		if err != nil {
			return cleanup(err)
		}
		if service == nil || participant == nil {
			return cleanup(errors.New("preparation service requires a shutdown participant"))
		}
		w.services[name] = service
	}
	return w, nil
}
