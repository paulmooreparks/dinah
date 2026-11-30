package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"studio/internal/applet"
	"studio/internal/bus"
)

//go:embed team_remit.go
var teamRemitSource []byte

const teamSetRemitAction = "dinah.team/set-remit@1"

func (a *App) teamSetRemitHandler(ctx context.Context, input string) (applet.Result, error) {
	if !utf8.ValidString(input) {
		return applet.Result{}, errors.New("request must be valid UTF-8")
	}
	var in struct {
		Member string `json:"member"`
		Remit  string `json:"remit"`
	}
	d := json.NewDecoder(bytes.NewBufferString(input))
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		return applet.Result{}, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return applet.Result{}, errors.New("request must contain one object")
	}
	caller, callerBus, err := a.teamCaller(ctx)
	if err != nil {
		return applet.Result{}, err
	}
	targetChat, targetBus := caller.ID(), callerBus
	if member := strings.TrimSpace(in.Member); member != "" {
		targetChat = a.currentStageOf(member)
		targetBus = a.knownBusID(targetChat)
		if targetBus == "" {
			return applet.Result{}, errors.New("there is no such role in your team's tree")
		}
	}
	err = a.busHost().With(func(b *bus.Bus) error { return b.SetRoleRemit(ctx, callerBus, targetBus, in.Remit) })
	if err != nil {
		return applet.Result{}, err
	}
	return builtinJSON(map[string]any{"sessionId": targetChat, "busId": targetBus, "remit": in.Remit})
}
