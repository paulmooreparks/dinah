//go:build foundationfixtures

// foundationfixture loads only explicitly copied Markdown and invented data.
// The build tag excludes this command from normal product builds.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"studio/internal/foundation"
)

func ownedTempPath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("fixture paths must be absolute owned TEMP paths")
	}
	path = filepath.Clean(path)
	rel, err := filepath.Rel(filepath.Clean(os.TempDir()), path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", errors.New("fixture paths must remain under TEMP")
	}
	for parent := path; parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
		info, err := os.Lstat(parent)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("fixture paths must not use symbolic links")
		}
	}
	return path, nil
}

func run() (err error) {
	profileArg := flag.String("profile", "", "new empty owned TEMP profile")
	corpusArg := flag.String("corpus", "", "verified copied corpus directory under TEMP")
	workspaceArg := flag.String("workspace", "", "invented workspace under TEMP")
	reportArg := flag.String("report", "", "new private JSON evidence file under TEMP")
	messages := flag.Int("synthetic-messages", foundation.FixtureMessageCount, "structured synthetic message count")
	giant := flag.Int64("giant-bytes", 0, "giant main text size; zero uses the largest copied export")
	typed := flag.Int64("typed-bytes", 8<<20, "size of each synthetic typed field")
	flag.Parse()
	profile, err := ownedTempPath(*profileArg)
	if err != nil {
		return err
	}
	corpus, err := ownedTempPath(*corpusArg)
	if err != nil {
		return err
	}
	workspace, err := ownedTempPath(*workspaceArg)
	if err != nil {
		return err
	}
	reportPath, err := ownedTempPath(*reportArg)
	if err != nil {
		return err
	}
	if *messages <= 0 || *giant < 0 || *typed < 16 {
		return errors.New("invalid fixture scale")
	}
	if err = os.MkdirAll(filepath.Dir(reportPath), 0700); err != nil {
		return err
	}
	reportFile, err := os.OpenFile(reportPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	start := time.Now()
	result := struct {
		Profile        string                            `json:"profile"`
		Copied         foundation.FixtureLoadReport      `json:"copied"`
		Synthetic      foundation.FixtureSyntheticReport `json:"synthetic"`
		Giant          foundation.FixtureGiantReport     `json:"giant"`
		ElapsedSeconds float64                           `json:"elapsedSeconds"`
		Error          string                            `json:"error,omitempty"`
	}{Profile: profile}
	defer func() {
		result.ElapsedSeconds = time.Since(start).Seconds()
		if err != nil {
			result.Error = err.Error()
		}
		encode := json.NewEncoder(reportFile)
		encode.SetIndent("", "  ")
		writeErr := encode.Encode(result)
		if writeErr == nil {
			writeErr = reportFile.Sync()
		}
		err = errors.Join(err, writeErr, reportFile.Close())
	}()
	ctx := context.Background()
	if err = foundation.InitFresh(ctx, profile); err != nil {
		return err
	}
	store, err := foundation.Open(ctx, profile)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	if err = os.MkdirAll(workspace, 0700); err != nil {
		return err
	}
	result.Copied, err = foundation.FixtureLoadCopiedMarkdown(ctx, store, corpus, workspace)
	if err != nil {
		return err
	}
	result.Synthetic, err = foundation.FixtureLoadSyntheticMessages(ctx, store, workspace, *messages)
	if err != nil {
		return err
	}
	if *giant == 0 {
		*giant = result.Copied.Corpus.LargestBytes
	}
	result.Giant, err = foundation.FixtureLoadGiantFields(ctx, store, workspace, *giant, *typed)
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
