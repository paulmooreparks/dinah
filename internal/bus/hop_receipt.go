package bus

import "context"

// HopHold describes a pending recipient excluded by the direct-message hop
// guard. It is an observation for receipts and changes no delivery state.
type HopHold struct {
	Recipient string
	Limit     int
}

// HopLimitedRecipients is retained for compatibility. Explicit actions have no
// inherited hop suppression; trust and configured spending holds still apply.
func (b *Bus) HopLimitedRecipients(ctx context.Context, messageID int64) ([]HopHold, error) {
	return nil, ctx.Err()
}
