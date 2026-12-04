package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"studio/internal/bus"
)

func TestSendReceiptNeverClaimsExplicitActionsAreHopSuppressed(t *testing.T) {
	for _, tc := range []struct {
		name        string
		hops        int
		self, group bool
	}{
		{name: "within-limit", hops: 3},
		{name: "past-limit", hops: 4},
		{name: "same-workspace", hops: 4, self: true},
		{name: "group-post", hops: 4, group: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			b, err := bus.OpenAt(filepath.Join(root, "bus.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()
			alpha, beta := filepath.Join(root, "alpha"), filepath.Join(root, "beta")
			for _, p := range []string{alpha, beta} {
				if err := os.MkdirAll(p, 0755); err != nil {
					t.Fatal(err)
				}
			}
			if tc.self {
				beta = alpha
			}
			a, err := b.RegisterSession(ctx, "window-alpha", alpha, "Alpha")
			if err != nil {
				t.Fatal(err)
			}
			z, err := b.RegisterSession(ctx, "window-beta", beta, "Beta")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := b.Send(ctx, bus.Sender{}, a.Address(), "Start", nil, 0); err != nil {
				t.Fatal(err)
			}
			pair := []bus.Session{a, z}
			var sent bus.Message
			for hop := 1; hop <= tc.hops; hop++ {
				from, to := pair[(hop-1)%2], pair[hop%2]
				if _, _, err := b.Deliver(ctx, from.ID, "PostToolUse"); err != nil {
					t.Fatal(err)
				}
				target := to.Address()
				if tc.group && hop == tc.hops {
					g, err := b.CreateGroup(ctx, bus.Sender{}, "Review", []string{a.Address(), z.Address()})
					if err != nil {
						t.Fatal(err)
					}
					target = "#" + g.Name
				}
				sent, err = b.Send(ctx, bus.Sender{Session: &from}, target, "Result", nil, 0)
				if err != nil {
					t.Fatal(err)
				}
			}
			before, err := b.ChangeCounter(ctx)
			if err != nil {
				t.Fatal(err)
			}
			got := New(b).sentReceipt(ctx, sent).Content[0].(*mcp.TextContent).Text
			if strings.Contains(got, "automatic handoffs") {
				t.Fatal("receipt claimed inherited suppression", got)
			}
			if tc.group && !strings.Contains(got, "Saved as a passive notice and woke nobody") {
				t.Fatal("unaddressed receipt promised action", got)
			}
			if after, err := b.ChangeCounter(ctx); err != nil || after != before {
				t.Fatalf("receipt mutated bus: %d %v", after, err)
			}
		})
	}
}
