package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"studio/internal/applet"
	"studio/internal/diagnosticprofile"
	"studio/internal/profile"
)

type DiagnosticResidencyCoverage struct {
	RowCountsKnown      bool     `json:"rowCountsKnown"`
	SampledRows         int      `json:"sampledRows"`
	TotalRows           int      `json:"totalRows"`
	SampledParts        int      `json:"sampledParts"`
	Partial             bool     `json:"partial"`
	LocalHoldChecksOnly bool     `json:"localHoldChecksOnly"`
	OmittedComponents   []string `json:"omittedComponents"`
}
type DiagnosticResidencyRow struct {
	ID                      string                      `json:"id"`
	Provider                string                      `json:"provider"`
	State                   string                      `json:"state"`
	SavedRows               int                         `json:"savedRows"`
	ReplayRows              int                         `json:"replayRows"`
	EstimatedPayloadBytes   int64                       `json:"estimatedPayloadBytes"`
	EstimatedContainerBytes int64                       `json:"estimatedContainerBytes"`
	EstimationMethod        string                      `json:"estimationMethod"`
	Coverage                DiagnosticResidencyCoverage `json:"coverage"`
	ActiveLeases            int                         `json:"activeLeases"`
	HoldReasons             []string                    `json:"holdReasons"`
}
type DiagnosticResidencySnapshot struct {
	State     string                   `json:"state"`
	UTC       string                   `json:"utc"`
	Truncated bool                     `json:"truncated"`
	Records   []DiagnosticResidencyRow `json:"records"`
}
type diagnosticResidencySource interface {
	diagnosticResidencyReport(time.Time, int) DiagnosticResidencySnapshot
}
type diagnosticChatPage struct {
	SessionID         string `json:"sessionId"`
	Built             bool   `json:"built"`
	CurrentlyVisible  *bool  `json:"currentlyVisible"`
	BuildReason       string `json:"buildReason"`
	BuiltAtUTC        string `json:"builtAtUTC"`
	ConnectedRows     *int   `json:"connectedRows"`
	ConnectedToolRows *int   `json:"connectedToolRows"`
	Elements          *int   `json:"elements"`
}
type diagnosticPageChats struct {
	State         string               `json:"state"`
	UTC           string               `json:"utc"`
	SchemaVersion int                  `json:"schemaVersion"`
	Truncated     bool                 `json:"truncated"`
	Chats         []diagnosticChatPage `json:"chats"`
}

var diagnosticIDSalt [32]byte
var diagnosticSaltOK bool

func init() {
	_, err := rand.Read(diagnosticIDSalt[:])
	diagnosticSaltOK = err == nil
	diagnosticprofile.ConfigureSampling(os.Getenv(profile.Current().EnvPrefix+"DIAGNOSTIC_SAMPLING") == "1")
}
func privateDiagnosticID(id string) string {
	h := sha256.New()
	h.Write(diagnosticIDSalt[:])
	io.WriteString(h, id)
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func diagnosticsProfileAction() (applet.Action, error) {
	schema, err := diagnosticsSources.ReadFile("diagnostics-profile.schema.json")
	if err != nil {
		return applet.Action{}, err
	}
	return applet.Action{Ref: "dinah.diagnostics/profile@1", Title: "Read Go Profile Summaries", Replay: "once", Capabilities: []string{"diagnostics.read"}, Description: "Read bounded heap allocation-site, mutex and block summaries, history residency estimates and page chat counters. No chat content, history load, forced GC or memory release. Profiles are sampled and add observation overhead; unsampled past contention and live Go type attribution are unavailable. An optional 10 to 120 second contention capture temporarily enables sampling and returns window deltas. If the requesting chat disconnects, sampling continues until the capture deadline. Heap sampleIndex selects live bytes (inuse, default) or cumulative allocated bytes (alloc), including during a contention capture. No timed CPU capture in this phase.", InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"sampleIndex":{"type":"string","enum":["inuse","alloc"]},"top":{"type":"integer","minimum":1,"maximum":20},"maxChats":{"type":"integer","minimum":1,"maximum":256},"captureSeconds":{"type":"integer","minimum":10,"maximum":120}}}`), OutputSchema: schema}, nil
}
func (a *App) executeDiagnosticProfile(ctx context.Context, input string) (applet.Result, error) {
	inv, ok := applet.InvocationFromContext(ctx)
	if !ok {
		return applet.Result{}, errors.New("a host invocation is required")
	}
	if ctx.Err() != nil {
		return applet.Result{}, ctx.Err()
	}
	if !diagnosticSaltOK {
		return applet.Result{}, errors.New("profile identifier privacy is unavailable")
	}
	var args struct {
		Top            int    `json:"top"`
		SampleIndex    string `json:"sampleIndex"`
		MaxChats       int    `json:"maxChats"`
		CaptureSeconds int    `json:"captureSeconds"`
	}
	d := json.NewDecoder(strings.NewReader(input))
	d.DisallowUnknownFields()
	if err := d.Decode(&args); err != nil {
		return applet.Result{}, errors.New("invalid profile request")
	}
	if d.Decode(new(any)) != io.EOF {
		return applet.Result{}, errors.New("invalid profile request")
	}
	if args.SampleIndex != "" && args.SampleIndex != "inuse" && args.SampleIndex != "alloc" {
		return applet.Result{}, errors.New("invalid sample index")
	}
	if args.Top == 0 {
		args.Top = 10
	}
	if args.MaxChats == 0 {
		args.MaxChats = 64
	}
	if args.Top < 1 || args.Top > 20 || args.MaxChats < 1 || args.MaxChats > 256 {
		return applet.Result{}, errors.New("profile request exceeds its limits")
	}
	if args.CaptureSeconds != 0 && (args.CaptureSeconds < 10 || args.CaptureSeconds > 120) {
		return applet.Result{}, errors.New("capture duration exceeds its limits")
	}
	data := diagnosticprofile.Snapshot{}
	if args.CaptureSeconds != 0 {
		data = diagnosticprofile.CaptureWithSampleIndex(ctx, args.Top, args.CaptureSeconds, args.SampleIndex)
	} else {
		data = diagnosticprofile.ReadWithSampleIndex(ctx, args.Top, args.SampleIndex)
	}
	if ctx.Err() != nil {
		return applet.Result{}, ctx.Err()
	}
	residency := DiagnosticResidencySnapshot{State: "unavailable", UTC: time.Now().UTC().Format(time.RFC3339Nano), Records: []DiagnosticResidencyRow{}}
	if host, ok := any(a).(diagnosticResidencySource); ok {
		residency = host.diagnosticResidencyReport(time.Now(), args.MaxChats)
	}
	if len(residency.Records) > args.MaxChats {
		residency.Records = residency.Records[:args.MaxChats]
		residency.Truncated = true
	}
	for i := range residency.Records {
		residency.Records[i].ID = privateDiagnosticID(residency.Records[i].ID)
	}
	page := diagnosticPageChats{State: "busy", UTC: time.Now().UTC().Format(time.RFC3339Nano), SchemaVersion: 1, Chats: []diagnosticChatPage{}}
	if a.diagnosticsMu.TryLock() {
		page.State = "unavailable"
		pctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		raw, err := a.askPage(pctx, "diagnostics", map[string]any{"operation": "chat-residency", "maxChats": args.MaxChats, "expiresAt": time.Now().Add(200 * time.Millisecond).UnixMilli()})
		cancel()
		a.diagnosticsMu.Unlock()
		if err == nil && len(raw) <= diagnosticsPageLimit {
			dec := json.NewDecoder(strings.NewReader(raw))
			dec.DisallowUnknownFields()
			var received diagnosticPageChats
			if dec.Decode(&received) == nil && dec.Decode(new(any)) == io.EOF && received.SchemaVersion == 1 {
				page = received
				if len(page.Chats) > args.MaxChats {
					page.Chats = page.Chats[:args.MaxChats]
					page.Truncated = true
				}
				for i := range page.Chats {
					page.Chats[i].SessionID = privateDiagnosticID(page.Chats[i].SessionID)
				}
			}
		}
	}
	if ctx.Err() != nil {
		return applet.Result{}, ctx.Err()
	}
	out := map[string]any{"schemaVersion": 1, "captureId": inv.ID, "utc": data.UTC, "scope": "process_wide", "build": appVersion, "sampling": data.Sampling, "heap": data.Heap, "mutex": data.Mutex, "block": data.Block, "residency": residency, "page": page}
	if data.Window != nil {
		out["window"] = data.Window
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return applet.Result{}, err
	}
	if len(encoded) > diagnosticprofile.MaxResponseBytes {
		return applet.Result{}, errors.New("profile response size limit")
	}
	schema, err := diagnosticsSources.ReadFile("diagnostics-profile.schema.json")
	if err != nil {
		return applet.Result{}, err
	}
	if applet.Validate(schema, string(encoded)) != nil {
		return applet.Result{}, errors.New("profile response failed its bounded privacy contract")
	}
	return applet.Result{OutputJSON: string(encoded)}, nil
}
