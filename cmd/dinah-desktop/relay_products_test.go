package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"studio/internal/localstream"
	"studio/internal/relaywire"
)

// Two products run side by side on one machine, each with its own state
// directory and endpoint prefix. Neither can read the other's descriptor, name
// the other's endpoint or be admitted to it with the other's capability.
func TestTwoProductsNeverShareADescriptorOrAnEndpoint(t *testing.T) {
	type product struct {
		prefix string
		state  string
		owner  *relayOwner
		file   string
		d      relayDescriptor
	}
	var products []*product
	for _, prefix := range []string{"first-product", "second-product"} {
		p := &product{prefix: prefix, state: t.TempDir()}
		p.owner = newRelayOwner(p.state, prefix, idleServe)
		defer p.owner.Close()
		var err error
		if p.file, err = p.owner.Descriptor(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(p.file)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &p.d); err != nil {
			t.Fatal(err)
		}
		products = append(products, p)
	}
	a, b := products[0], products[1]
	if filepath.Dir(a.file) == filepath.Dir(b.file) || a.d.Endpoint == b.d.Endpoint || a.d.Applets == b.d.Applets {
		t.Fatalf("the products share a descriptor, endpoint or capability: %+v %+v", a.d, b.d)
	}
	for _, p := range products {
		name := p.d.Endpoint
		if runtime.GOOS == "windows" {
			name = strings.TrimPrefix(name, `\\.\pipe\`)
		} else {
			name = filepath.Base(filepath.Dir(name))
		}
		if !strings.HasPrefix(name, p.prefix+"-mcp-") {
			t.Fatalf("the endpoint %q is not named from the product prefix %q", p.d.Endpoint, p.prefix)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// A capability is only good at the endpoint of the product that issued it.
	for _, tc := range []struct {
		name     string
		endpoint string
		token    string
		wantOK   bool
	}{
		{"own capability at own endpoint", a.d.Endpoint, a.d.Applets, true},
		{"other product's capability at this endpoint", a.d.Endpoint, b.d.Applets, false},
		{"this capability at the other product's endpoint", b.d.Endpoint, a.d.Applets, false},
	} {
		c, err := localstream.Dial(ctx, tc.endpoint)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		err = relaywire.Admit(c, tc.token)
		c.Close()
		if (err == nil) != tc.wantOK {
			t.Fatalf("%s: admission error %v, want success %v", tc.name, err, tc.wantOK)
		}
	}
}

func TestRelayEndpointPrefixIsChecked(t *testing.T) {
	for _, prefix := range []string{"", "Dinah", `..\x`, "a b", strings.Repeat("a", 41)} {
		owner := newRelayOwner(t.TempDir(), prefix, idleServe)
		if _, err := owner.Descriptor(); err == nil {
			t.Fatalf("prefix %q was accepted", prefix)
		}
		owner.Close()
	}
}
