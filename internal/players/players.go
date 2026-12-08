// Package players lets a part of the application ask a configured provider
// and model for an answer as a player, such as a game's seat. A call runs as a
// judgement call does: in a session of its own, with every tool refused and
// nothing reaching a chat, a transcript or the person. Unlike a judgement it
// names its provider and model, bounds its own answer, and is kept in neither
// the judgement record nor a judge's budget; the caller keeps its own record.
package players

import (
	"context"

	"studio/internal/judge"
)

// Model is a provider's model a player can be made with.
type Model struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Name     string `json:"name"`
	// Unit is what the provider's costs are counted in, such as tokens.
	Unit string `json:"unit"`
	// Local says the model runs on this computer, so nothing leaves it.
	Local bool `json:"local"`
}

// Players asks configured providers' models for answers.
type Players interface {
	// Models lists the models of the providers that can answer now.
	Models(ctx context.Context) ([]Model, error)
	// Ask asks one model. It returns when ctx ends, which also ends the call.
	// The response carries the call's cost, as far as the provider reported
	// it, even when an error is returned too, so a failed or late call is
	// still counted.
	Ask(ctx context.Context, provider, model string, r judge.Request) (judge.Response, error)
}
