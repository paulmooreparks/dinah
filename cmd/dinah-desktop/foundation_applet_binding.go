package main

import "errors"

// preparedAppletBinding pins an existing channel through the short activation
// commit. The switch owns this value locally and calls its methods sequentially.
type preparedAppletBinding struct {
	app     *App
	bridge  *appletBridgeServer
	channel *appletChannel
	session string
	held    bool
}

func (a *App) prepareAppletBinding(c *appletChannel, session string) (*preparedAppletBinding, error) {
	if c == nil || session == "" {
		return nil, errors.New("the prepared applet channel is invalid")
	}
	a.bridgeMu.Lock()
	b := a.appletBridge
	if b == nil {
		a.bridgeMu.Unlock()
		return nil, errors.New("the applet bridge stopped")
	}
	b.mu.Lock()
	a.bridgeMu.Unlock()
	if b.channels[c.token] != c || c.bound {
		b.mu.Unlock()
		return nil, errors.New("the prepared applet channel expired or is already bound")
	}
	return &preparedAppletBinding{app: a, bridge: b, channel: c, session: session, held: true}, nil
}

func (p *preparedAppletBinding) release() {
	if p != nil && p.held {
		p.held = false
		p.bridge.mu.Unlock()
	}
}

func (p *preparedAppletBinding) activate() {
	if p == nil || !p.held {
		return
	}
	p.channel.handoff = p.app.handoffAppletBinding(p.channel, p.session)
	drawings, routes := publishAppletBindingLocked(p.bridge, p.channel, p.session)
	p.release()
	p.app.finishAppletBinding(drawings, routes)
}

func publishAppletBindingLocked(b *appletBridgeServer, c *appletChannel, session string) ([]*diagramChannel, []string) {
	var drawings []*diagramChannel
	var routes []string
	for token, other := range b.channels {
		if other != c && other.session == session {
			delete(b.channels, token)
			if other.cancel != nil {
				other.cancel()
			}
			drawings = append(drawings, other.drawing)
			routes = append(routes, other.routes...)
			other.routes = nil
		}
	}
	c.session, c.bound = session, true
	c.drawing.bind(session)
	return drawings, routes
}

func (a *App) finishAppletBinding(drawings []*diagramChannel, routes []string) {
	for _, d := range drawings {
		d.revoke()
	}
	a.revokeRelayRoutes(routes)
}
