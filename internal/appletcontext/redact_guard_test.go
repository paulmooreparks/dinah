package appletcontext

import (
	"strings"
	"testing"
)

func TestRedactPrefixGuardPreservesPattern(t *testing.T) {
	for _, text := range []string{"invented text", Prefix, Prefix + strings.Repeat("A", 26) + "." + strings.Repeat("B", 26), "x " + Prefix + strings.Repeat("A", 128) + "." + strings.Repeat("B", 128) + " tail", Prefix + "invalid", strings.ToUpper(Prefix)} {
		if got, want := Redact(text), pattern.ReplaceAllString(text, Redacted); got != want {
			t.Fatalf("guard changed redaction")
		}
	}
	if n := testing.AllocsPerRun(100, func() { Redact("invented ordinary message") }); n != 0 {
		t.Fatalf("ordinary text allocated %v times", n)
	}
}
