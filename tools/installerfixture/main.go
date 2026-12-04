//go:build foundationfixtures

// Command installerfixture builds a fresh profile of invented data for the
// installer rehearsal. It reads no private corpus and no other profile. The
// profile holds one chat of ordered invented messages and one chat of
// invented pictures, both generated from their ordinals, so a verifier can
// recompute every expected value without opening the store.
//
//	go build -tags foundationfixtures -o installerfixture ./tools/installerfixture
//	installerfixture -profile /abs/new/empty/dir -report /abs/new/report.json
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"studio/internal/foundation"
)

type report struct {
	Version  int                               `json:"version"`
	Profile  string                            `json:"profile"`
	Messages foundation.FixtureSyntheticReport `json:"messages"`
	Pictures foundation.FixturePictureReport   `json:"pictures"`
	Oracle   map[string]string                 `json:"oracle"`
}

func run() (err error) {
	profile := flag.String("profile", "", "absolute path of a new empty profile folder")
	workspace := flag.String("workspace", "", "absolute path of an invented workspace folder; defaults to a folder beside the profile")
	reportPath := flag.String("report", "", "absolute path of a new JSON report")
	messages := flag.Int("messages", 2000, "invented ordered messages")
	pictureMessages := flag.Int("picture-messages", 100, "invented messages that carry pictures")
	perMessage := flag.Int("pictures-per-message", 3, "invented pictures on each picture message")
	verifyPath := flag.String("verify", "", "absolute path of the generator's report; verifies -profile against the oracle instead of building it")
	flag.Parse()
	if *verifyPath != "" {
		if flag.NArg() != 0 || *profile == "" || !filepath.IsAbs(*profile) || !filepath.IsAbs(*verifyPath) {
			return errors.New("usage: installerfixture -verify ABS-REPORT -profile ABS-PROFILE-DIR")
		}
		result, e := verify(context.Background(), *profile, *verifyPath)
		if e != nil {
			return e
		}
		data, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(data))
		if !result.Passed {
			return errors.New("verification failed: " + result.Disagreement)
		}
		return nil
	}
	if flag.NArg() != 0 || *profile == "" || *reportPath == "" {
		return errors.New("usage: installerfixture -profile ABS-NEW-EMPTY-DIR -report ABS-NEW-FILE [-messages N] [-picture-messages N] [-pictures-per-message N]")
	}
	if !filepath.IsAbs(*profile) || !filepath.IsAbs(*reportPath) {
		return errors.New("the profile and report paths must be absolute")
	}
	if entries, e := os.ReadDir(*profile); e == nil && len(entries) != 0 {
		return errors.New("the profile folder must be empty")
	}
	if _, e := os.Stat(*reportPath); e == nil {
		return errors.New("the report already exists and is never replaced")
	}
	ws := *workspace
	if ws == "" {
		ws = *profile + "-workspace"
	}
	if err = os.MkdirAll(ws, 0o700); err != nil {
		return err
	}
	ctx := context.Background()
	if err = foundation.InitFresh(ctx, *profile); err != nil {
		return err
	}
	store, err := foundation.Open(ctx, *profile)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	out := report{Version: 1, Profile: *profile, Oracle: map[string]string{
		"message":     "Invented message NNNNNNNN, from foundation.FixtureMessageText(ordinal)",
		"picture":     "SHA-256 of foundation.FixturePicturePNG(ordinal), ordinals counted from one in the order added",
		"pictureText": "foundation.FixturePictureMessageText(message)",
		"pictureSide": fmt.Sprint(foundation.FixturePictureSide),
	}}
	if out.Messages, err = foundation.FixtureLoadSyntheticMessages(ctx, store, ws, *messages); err != nil {
		return err
	}
	if out.Pictures, err = foundation.FixtureLoadSyntheticPictures(ctx, store, ws, *pictureMessages, *perMessage); err != nil {
		return err
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(*reportPath, append(data, '\n'), 0o600)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "installerfixture:", err)
		os.Exit(1)
	}
}
