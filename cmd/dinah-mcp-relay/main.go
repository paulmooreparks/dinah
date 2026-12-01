// The relay has a small import graph. Keep MCP, database and rendering packages
// in the owning window so importing a server cannot initialize them here.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"studio/internal/localstream"
	"studio/internal/relaywire"
)

type descriptor struct {
	Version  int    `json:"version"`
	Endpoint string `json:"endpoint"`
	Applets  string `json:"applets"`
	Idle     string `json:"idle"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "MCP relay:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("mcp-relay", flag.ContinueOnError)
	file := flags.String("host-file", "", "the owning window's relay descriptor")
	service := flags.String("service", "", "the descriptor's applets or idle service")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected relay arguments")
	}
	endpoint, token := os.Getenv("DINAH_MCP_RELAY_ENDPOINT"), os.Getenv("DINAH_MCP_RELAY_TOKEN")
	if *file != "" {
		if !filepath.IsAbs(*file) || endpoint != "" || token != "" {
			return errors.New("use an absolute host file or connection environment, without combining them")
		}
		f, err := os.Open(*file)
		if err != nil {
			return errors.New("the owning window's relay is unavailable; restart the chat")
		}
		defer f.Close()
		var d descriptor
		decoder := json.NewDecoder(io.LimitReader(f, 4097))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&d); err != nil || d.Version != 1 {
			return errors.New("incompatible relay descriptor; restart the window")
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			return errors.New("invalid relay descriptor")
		}
		endpoint = d.Endpoint
		switch *service {
		case "applets":
			token = d.Applets
		case "idle":
			token = d.Idle
		default:
			return errors.New("choose the applets or idle relay service")
		}
	} else if *service != "" {
		return errors.New("a descriptor service requires a host file")
	}
	if endpoint == "" || token == "" {
		return errors.New("the owning window's relay is unavailable; restart the chat")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := localstream.Dial(ctx, endpoint)
	if err != nil {
		return errors.New("cannot connect to the owning window's relay")
	}
	defer c.Close()
	if err := relaywire.Admit(c, token); err != nil {
		return err
	}
	// Either EOF ends this process and closes the other direction. There is no
	// automatic reconnect, which could repeat an already completed mutation.
	// A provider's still-open stdin may keep this goroutine blocked until the
	// process exits after the host closes its connection.
	inputDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(c, os.Stdin)
		inputDone <- err
		c.Close()
	}()
	_, err = io.Copy(os.Stdout, c)
	select {
	case inputErr := <-inputDone:
		if inputErr != nil {
			return inputErr
		}
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
	default:
	}
	return err
}
