package bus

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAskDeadlineReportUsesWorkingNotice(t *testing.T) {
	raw, err := json.Marshal(HostReport{InvocationID: "ask-1", Status: "timeout", Error: "context deadline exceeded", Text: "The chat is still working and did not answer within the deadline. This request will not deliver a later answer."})
	if err != nil {
		t.Fatal(err)
	}
	got := formatHostReport(string(raw))
	if strings.Contains(got, "is timeout") || strings.Contains(got, "Error:") || !strings.Contains(got, "still working") {
		t.Fatalf("misleading completion: %s", got)
	}
}
