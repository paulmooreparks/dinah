package main

import (
	"studio/internal/applet"
	"testing"
)

func TestDiagnosticProfileSampleIndexInput(t *testing.T) {
	action, err := diagnosticsProfileAction()
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{`{}`, `{"sampleIndex":"inuse"}`, `{"sampleIndex":"alloc","captureSeconds":10}`} {
		if err := applet.Validate(action.InputSchema, input); err != nil {
			t.Fatalf("%s: %v", input, err)
		}
	}
	for _, input := range []string{`{"sampleIndex":"alloc_space"}`, `{"sampleIndex":null}`, `{"sampleIndex":1}`} {
		if err := applet.Validate(action.InputSchema, input); err == nil {
			t.Fatalf("accepted %s", input)
		}
	}
	a, _ := providerTestApp(t)
	if _, err := a.executeDiagnosticProfile(diagnosticContext(), `{"sampleIndex":"invalid"}`); err == nil {
		t.Fatal("execution accepted invalid sample index")
	}
}
