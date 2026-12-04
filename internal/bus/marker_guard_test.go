package bus

import "testing"

func TestStripMarkersPrefixGuardsPreserveComposition(t *testing.T) {
	for _, text := range []string{"invented text", "[Dinah chat: invented] x [Dinah turn: invented]", "[Dinah chat: bad value]", "[Dinah chat: a[Dinah turn: b]c]", "[Dinah turn: a[Dinah chat: b]c]", "[Dinah chat: ", "[dinah chat: invented]"} {
		if got, want := StripMarkers(text), turnMarkerRE.ReplaceAllString(steerMarkerRE.ReplaceAllString(text, ""), ""); got != want {
			t.Fatalf("marker guards changed composition")
		}
	}
	if n := testing.AllocsPerRun(100, func() { StripMarkers("invented ordinary message") }); n != 0 {
		t.Fatalf("ordinary text allocated %v times", n)
	}
}
