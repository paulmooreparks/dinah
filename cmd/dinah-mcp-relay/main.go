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
	"os"
	"path/filepath"
	"time"

	"studio/internal/localdial"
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
	ctx, cancel := context.WithTimeout(context.Background(), relaywire.AdmissionTimeout)
	defer cancel()
	c, err := localdial.Dial(ctx, endpoint)
	if err != nil {
		return fmt.Errorf("cannot connect to the owning window's relay: %w", err)
	}
	defer c.Close()
	// The stream has no deadlines, so the program bounds the admission itself: a
	// window that accepts the connection and then says nothing ends the program.
	admitted := make(chan error, 1)
	go func() { admitted <- relaywire.Admit(c, token) }()
	select {
	case err := <-admitted:
		if err != nil {
			return err
		}
	case <-time.After(relaywire.AdmissionTimeout):
		return errors.New("the owning window's relay did not answer; restart the chat")
	}
	// A provider that closes this program's input is ending the helper, as MCP's
	// standard input and output transport says, and the program ends with it.
	// The window closing the connection ends the other copy. There is no
	// automatic reconnect, which could repeat an already completed mutation.
	go func() {
		_, _ = io.Copy(c, os.Stdin)
		os.Exit(0)
	}()
	_, err = io.Copy(os.Stdout, c)
	return err
}
