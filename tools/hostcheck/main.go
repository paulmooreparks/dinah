// Command hostcheck measures what the real, ordinary installation writes
// outside the program folder, and rehearses rolling it back, on a disposable
// machine. It does not trust a description of the installer. It observes the
// watched scopes before and after the installer runs, so the installer's
// actual writes are the difference, and then it inverts that difference.
//
// It runs the real window program with --install from the program folder, in
// ordinary mode (no home or program folder variable), which changes the
// machine's user environment, registrations and shortcuts. It therefore
// refuses to run unless CI=true or DINAH_REHEARSAL_DISPOSABLE=yes, and it must
// only be run where the person's own machine is not the machine.
//
//	hostcheck -package DIR -work NEW-DIR -receipt NEW-FILE
//
// The package folder holds the packaged programs. The check covers host
// integration only. It is not the conversion gate, and the receipt says so.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"studio/internal/hostintegration"
	"studio/internal/installlayout"
	"studio/internal/profile"
	"studio/internal/programs"
)

type stage struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// observed is one write of the installer, without the raw data of a value, so
// the receipt is safe to publish: it keeps the entry's identity, its type and
// the size and digest of its data.
type observed struct {
	Scope  string `json:"scope"`
	Op     string `json:"op"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Name   string `json:"name,omitempty"`
	Type   uint32 `json:"valueType,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

type receipt struct {
	Version      int        `json:"version"`
	Platform     string     `json:"platform"`
	Evidence     string     `json:"evidence"`
	NotCovered   []string   `json:"notCovered"`
	Scopes       []string   `json:"scopes"`
	InstallExit  int        `json:"installExit"`
	InstallLog   string     `json:"installLog"`
	Observed     []observed `json:"observedWrites"`
	Stages       []stage    `json:"stages"`
	RollbackKept []string   `json:"rollbackKept"`
	Passed       bool       `json:"passed"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "hostcheck:", err)
		os.Exit(1)
	}
}

func describe(c hostintegration.Change) observed {
	e := c.After
	if e == nil {
		e = c.Before
	}
	o := observed{Scope: c.ID.Scope, Op: string(c.Op), Kind: string(c.ID.Kind), Path: c.ID.Path, Name: c.ID.Name}
	if e != nil && len(e.Data) > 0 {
		sum := sha256.Sum256(e.Data)
		o.Type, o.Bytes, o.SHA256 = e.Type, len(e.Data), hex.EncodeToString(sum[:])
	} else if e != nil {
		o.Type = e.Type
	}
	return o
}

func run() error {
	pkg := flag.String("package", "", "absolute folder holding the packaged programs")
	work := flag.String("work", "", "absolute new folder for this check's own files")
	out := flag.String("receipt", "", "absolute new JSON receipt")
	flag.Parse()
	for _, p := range []*string{pkg, work, out} {
		if !filepath.IsAbs(*p) {
			return errors.New("usage: hostcheck -package ABS -work ABS-NEW -receipt ABS-NEW")
		}
	}
	if os.Getenv("CI") != "true" && os.Getenv("DINAH_REHEARSAL_DISPOSABLE") != "yes" {
		return errors.New("refusing to run: this check runs the real installer in ordinary mode and changes the machine's user environment, registrations and shortcuts; run it only on a disposable machine, with CI=true on a hosted runner")
	}
	for _, v := range []string{"DINAH_HOME", "DINAH_PROGRAMS"} {
		if os.Getenv(v) != "" {
			return fmt.Errorf("%s is set, which makes the installer leave the machine alone and defeats this check; unset it", v)
		}
	}
	if _, err := os.Stat(*out); err == nil {
		return errors.New("the receipt already exists and is never replaced")
	}
	r := receipt{
		Version:  1,
		Platform: runtime.GOOS,
		Evidence: "the real ordinary installer on a disposable machine; host integration only, not the packaged conversion gate",
		NotCovered: []string{
			"writes outside the watched scopes are not observed",
			"the program folder and its set-aside copies, which the layout adapter covers",
			"the agent programs' settings, which the installer reports and does not write",
		},
	}
	failed := false
	add := func(name string, ok bool, detail string) {
		r.Stages = append(r.Stages, stage{name, ok, detail})
		if !ok {
			failed = true
		}
	}
	finish := func() error {
		r.Passed = !failed && len(r.Stages) > 0
		data, _ := json.MarshalIndent(r, "", "  ")
		if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*out, append(data, '\n'), 0o600); err != nil {
			return err
		}
		fmt.Println(string(data))
		if !r.Passed {
			return errors.New("a stage failed")
		}
		return nil
	}

	if err := os.MkdirAll(*work, 0o755); err != nil {
		return err
	}
	host := hostintegration.NewHost()
	if err := scopes(host); err != nil {
		return err
	}
	r.Scopes = host.Scopes()

	// The packaged programs go to the product's own program folder, where the
	// installer insists on running from.
	prof := profile.Current()
	dir, err := programs.Folder(prof)
	if err != nil {
		return err
	}
	a, err := installlayout.Current(installlayout.WithExclusion(disposable{}))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, it := range a.ProgramSet() {
		if it.Kind != installlayout.KindProgram {
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(it.InstallPath))
		if err := programs.Place(filepath.Join(*pkg, filepath.FromSlash(it.PackagePath)), dst); err != nil {
			add("place the packaged programs", false, err.Error())
			return finish()
		}
	}
	window := filepath.Join(dir, programs.FileName(prof.WindowProgram))
	if _, err := os.Stat(window); err != nil {
		add("the package has a window program to run", false, err.Error())
		return finish()
	}

	// Entries the installer must not touch, and a shortcut it should retarget.
	seeded, err := seed(host, *work)
	if err != nil {
		add("seed unrelated entries", false, err.Error())
		return finish()
	}
	s0, err := host.Capture()
	if err != nil {
		add("observe the machine before the installation", false, err.Error())
		return finish()
	}
	add("observe the machine before the installation", true, fmt.Sprintf("%d entries in %d scopes", len(s0), len(host.Scopes())))

	// The real installer, in ordinary mode.
	cmd := exec.Command(window, "--install")
	env := os.Environ()
	cmd.Env = env
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		add("run the real installer", false, err.Error())
		return finish()
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(5 * time.Minute):
		_ = cmd.Process.Kill()
		err = errors.New("the installer did not finish in five minutes")
	}
	r.InstallExit = 0
	if cmd.ProcessState != nil {
		r.InstallExit = cmd.ProcessState.ExitCode()
	}
	r.InstallLog = strings.TrimSpace(log.String())
	if len(r.InstallLog) > 4000 {
		r.InstallLog = r.InstallLog[:4000] + " [truncated]"
	}
	want := expectedInstall()
	var exit *exec.ExitError
	ended := err == nil || errors.As(err, &exit)
	add(want.describe(), ended && r.InstallExit == want.code && (want.logContains == "" || strings.Contains(r.InstallLog, want.logContains)), fmt.Sprintf("exit code %d", r.InstallExit))

	s1, err := host.Capture()
	if err != nil {
		add("observe the machine after the installation", false, err.Error())
		return finish()
	}
	changes := hostintegration.Diff(s0, s1)
	for _, c := range changes {
		r.Observed = append(r.Observed, describe(c))
	}
	add("observe the machine after the installation", true, fmt.Sprintf("%d writes observed", len(changes)))
	for _, e := range expectations(changes, seeded) {
		add(e.name, e.ok, e.detail)
	}

	// The person's own changes after the installation, which a rollback keeps.
	later, err := laterChanges(host)
	if err != nil {
		add("make later changes of the person", false, err.Error())
		return finish()
	}

	// A rollback interrupted halfway, then run again.
	stop := errors.New("interrupted")
	half := len(changes) / 2
	_, err = hostintegration.Rollback(changes, host, func(step int) error {
		if step == half {
			return stop
		}
		return nil
	})
	add("a rollback interrupted halfway stops", errors.Is(err, stop) || len(changes) < 2, fmt.Sprint(err))
	actions, err := hostintegration.Rollback(changes, host, nil)
	add("the rollback run again finishes", err == nil, fmt.Sprint(err))
	for _, a := range actions {
		if strings.HasPrefix(string(a.Outcome), "preserved") {
			r.RollbackKept = append(r.RollbackKept, fmt.Sprintf("%s: %s", a.ID, a.Outcome))
		}
	}

	s2, err := host.Capture()
	if err != nil {
		add("observe the machine after the rollback", false, err.Error())
		return finish()
	}
	for _, id := range later {
		delete(s2, id)
	}
	diff := hostintegration.Diff(s0, s2)
	add("after the rollback the machine is as it was before the installation, apart from the person's later changes", len(diff) == 0, describeDiff(diff))
	for _, id := range later {
		_, ok, _ := host.Get(id)
		add("a later change of the person survived the rollback: "+id.String(), ok, "")
	}
	for _, e := range seeded {
		got, ok, _ := host.Get(e.ID)
		add("an unrelated entry is untouched: "+e.ID.String(), ok && string(got.Data) == string(e.Data), "")
	}
	return finish()
}

func describeDiff(d []hostintegration.Change) string {
	var parts []string
	for _, c := range d {
		parts = append(parts, fmt.Sprintf("%s %s", c.Op, c.ID))
	}
	sort.Strings(parts)
	return strings.Join(parts, "; ")
}

// disposable is the proof of exclusive access this check supplies. It is true
// only because the machine is disposable and nothing else runs on it, and it
// proves nothing about a real installation.
type disposable struct{}

func (disposable) Held() error { return nil }

type expectation struct {
	name   string
	ok     bool
	detail string
}

// installExpectation is what the real installer is expected to do on this
// system. It is stated and asserted so that a change in either direction is
// noticed and a known defect is not mistaken for success.
type installExpectation struct {
	code        int
	logContains string
	why         string
}

func (e installExpectation) describe() string {
	if e.code == 0 {
		return "the real installer finished with exit code 0"
	}
	return fmt.Sprintf("the real installer finished with exit code %d, as expected here: %s", e.code, e.why)
}
