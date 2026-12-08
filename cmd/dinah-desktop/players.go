package main

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"studio/internal/judge"
	"studio/internal/players"
	"studio/internal/providers"
)

// playersPerProvider bounds the player calls a provider answers at once, apart
// from judgement calls, so that play never holds up a judgement and a table
// cannot crowd out the rest of the window.
const playersPerProvider = 2

// windowPlayers is the window's Players: each call is a judge built for the
// provider and model asked for (judgeModule.Build), so it runs as a judgement
// call does, in a session with every tool refused, but is kept in no judgement
// record and counted against no judge's budget.
type windowPlayers struct {
	a     *App
	mu    sync.Mutex
	slots map[string]chan struct{}
}

// players is the window's Players, made once.
func (a *App) players() players.Players {
	a.playersOnce.Do(func() { a.playersValue = &windowPlayers{a: a, slots: map[string]chan struct{}{}} })
	return a.playersValue
}

func (p *windowPlayers) Models(ctx context.Context) ([]players.Model, error) {
	var out []players.Model
	for _, id := range p.a.judgeProviders() {
		module := p.a.providerModuleTable()[id].Judge
		if module.Installed == nil || module.Build == nil {
			continue
		}
		if module.Available != nil && module.Available(p.a, id) != "" {
			continue
		}
		installed, err := module.Installed(p.a, ctx, id)
		if err != nil {
			logf("judge", "warning", "the models of %s could not be listed for players: %v", id, err)
			continue
		}
		info := providers.For(id)
		for _, m := range installed {
			out = append(out, players.Model{Provider: id, Model: m.Name, Name: m.Name, Unit: info.BudgetUnit, Local: info.JudgeLocal})
		}
	}
	return out, nil
}

func (p *windowPlayers) Ask(ctx context.Context, provider, model string, r judge.Request) (judge.Response, error) {
	if !slices.Contains(p.a.judgeProviders(), provider) {
		return judge.Response{Provider: provider, Model: model}, fmt.Errorf("%s cannot answer as a player", provider)
	}
	module := p.a.providerModuleTable()[provider].Judge
	if module.Build == nil {
		return judge.Response{Provider: provider, Model: model}, fmt.Errorf("%s cannot answer as a player", provider)
	}
	slot := p.slot(provider)
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return judge.Response{Provider: provider, Model: model}, ctx.Err()
	}
	defer func() { <-slot }()
	resp, err := module.Build(p.a, provider, model).Ask(ctx, r)
	if resp.Provider == "" {
		resp.Provider = provider
	}
	if resp.Model == "" {
		resp.Model = model
	}
	return resp, err
}

func (p *windowPlayers) slot(provider string) chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.slots[provider] == nil {
		p.slots[provider] = make(chan struct{}, playersPerProvider)
	}
	return p.slots[provider]
}
