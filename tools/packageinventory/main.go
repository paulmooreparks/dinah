package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"studio/internal/installlayout"
)

// Usage:
//
//	packageinventory -root DIR -out FILE.json          list DIR
//	packageinventory -compare BEFORE.json AFTER.json   exit 1 on any difference
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "packageinventory:", err)
		os.Exit(1)
	}
}

func run() error {
	root := flag.String("root", "", "absolute folder to list")
	out := flag.String("out", "", "absolute new JSON file for the list")
	compare := flag.Bool("compare", false, "compare two inventory files given as arguments")
	flag.Parse()
	if *compare {
		if flag.NArg() != 2 {
			return errors.New("usage: packageinventory -compare BEFORE.json AFTER.json")
		}
		before, err := installlayout.Load(flag.Arg(0))
		if err != nil {
			return err
		}
		after, err := installlayout.Load(flag.Arg(1))
		if err != nil {
			return err
		}
		diffs := installlayout.Compare(before, after)
		data, _ := json.MarshalIndent(struct {
			Identical   bool                       `json:"identical"`
			Differences []installlayout.Difference `json:"differences"`
		}{len(diffs) == 0, diffs}, "", "  ")
		fmt.Println(string(data))
		if len(diffs) > 0 {
			return fmt.Errorf("%d differences", len(diffs))
		}
		return nil
	}
	if *root == "" || *out == "" || flag.NArg() != 0 || !filepath.IsAbs(*root) || !filepath.IsAbs(*out) {
		return errors.New("usage: packageinventory -root ABS-DIR -out ABS-NEW-FILE | -compare BEFORE AFTER")
	}
	if _, err := os.Stat(*out); err == nil {
		return errors.New("the output file already exists and is never replaced")
	}
	inv, err := installlayout.Take(*root)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(inv, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(*out, append(data, '\n'), 0o600)
}
