package bus

import (
	"context"
	"slices"
	"testing"
)

// RoleSaid is what a role sent to its team after a message, oldest first,
// newest kept when they do not all fit: not what it sent before, not what it
// sent to another group, and not what others sent.
func TestRoleSaidIsWhatTheRoleToldItsTeam(t *testing.T) {
	b, review, lead, member, _, _ := teamBus(t)
	ctx := context.Background()
	group, err := b.SetLeadWithRemit(ctx, member.ID, lead.ID, "Invented remit.")
	if err != nil {
		t.Fatal(err)
	}
	sendTo(t, b, member, group, "Said before the brief.")
	brief := sendTo(t, b, lead, group, "Invented brief.", member.ID)
	sendTo(t, b, member, group, "First thing said.")
	sendTo(t, b, member, review.Name, "Said in another group.")
	sendTo(t, b, lead, group, "The lead's line.")
	sendTo(t, b, member, group, "Second thing said.")

	said, err := b.RoleSaid(ctx, member.ID, brief.ID, 1000)
	if err != nil || !slices.Equal(said, []string{"First thing said.", "Second thing said."}) {
		t.Fatalf("said after the brief: %q %v", said, err)
	}
	said, err = b.RoleSaid(ctx, member.ID, brief.ID, len("Second thing said.")+3)
	if err != nil || !slices.Equal(said, []string{"Second thing said."}) {
		t.Fatalf("said within the limit: %q %v", said, err)
	}
	said, err = b.RoleSaid(ctx, member.ID, 0, 1000)
	if err != nil || len(said) != 3 || said[0] != "Said before the brief." {
		t.Fatalf("said from the start: %q %v", said, err)
	}
	said, err = b.RoleSaid(ctx, lead.ID, 0, 1000)
	if err != nil || !slices.Equal(said, []string{"Invented brief.", "The lead's line."}) {
		t.Fatalf("the lead said to the group it leads: %q %v", said, err)
	}
}
