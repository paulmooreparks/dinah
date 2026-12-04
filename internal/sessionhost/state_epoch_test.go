package sessionhost

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestStateEpochJSONPreservesDecimalPrecision(t *testing.T) {
	c := stateConversation("large-epoch")
	c.clock.epoch = 9007199254740993
	info := c.InfoVersioned()
	data, err := json.Marshal(info)
	if err != nil || !strings.Contains(string(data), `"stateEpoch":"9007199254740993"`) {
		t.Fatalf("epoch lost decimal precision: %s (%v)", data, err)
	}
}

func TestStateEpochConcurrentOwnerAllocation(t *testing.T) {
	var mu sync.Mutex
	seen := map[uint64]bool{}
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			info := stateConversation("same-chat").InfoVersioned()
			epoch, err := strconv.ParseUint(info.StateEpoch, 10, 64)
			if err != nil || epoch == 0 {
				t.Errorf("invalid epoch %q: %v", info.StateEpoch, err)
			}
			mu.Lock()
			defer mu.Unlock()
			if seen[epoch] {
				t.Errorf("duplicate epoch %d", epoch)
			}
			seen[epoch] = true
		})
	}
	wg.Wait()
}

func TestStateEpochReplacementOnSameAttachment(t *testing.T) {
	first := stateConversation("same-chat")
	attachment := NativeAttachment{Provider: "fixture", NativeID: "native", ProviderSessionID: "provider-session", Generation: 3}
	first.ActivateNativeAttachment(attachment)
	old := first.InfoVersioned()
	observation := first.ObserveStatus()
	second := stateConversation("same-chat")
	second.ActivateNativeAttachment(attachment)
	current := second.InfoVersioned()
	a, _ := strconv.ParseUint(old.StateEpoch, 10, 64)
	b, _ := strconv.ParseUint(current.StateEpoch, 10, 64)
	if b <= a || old.StateGen == current.StateGen {
		t.Fatalf("replacement owner did not advance: old=%+v new=%+v", old, current)
	}
	if observation.CurrentFor(second) {
		t.Fatal("an epoch cannot authorize an observation from the replaced owner")
	}
}

func TestStateEpochAttachmentChangeUsesSameVersionClock(t *testing.T) {
	c := stateConversation("same-chat")
	c.ActivateNativeAttachment(NativeAttachment{Provider: "fixture", NativeID: "old", Generation: 3})
	old := c.InfoVersioned()
	observation := c.ObserveStatus()
	c.ActivateNativeAttachment(NativeAttachment{Provider: "fixture", NativeID: "new", Generation: 4})
	current := c.InfoVersioned()
	if current.StateEpoch != old.StateEpoch || current.StateGen != old.StateGen || current.StateVer <= old.StateVer {
		t.Fatalf("same-owner attachment replacement lost ordering: old=%+v new=%+v", old, current)
	}
	if observation.Current() {
		t.Fatal("an earlier attachment observation remained current")
	}
}
