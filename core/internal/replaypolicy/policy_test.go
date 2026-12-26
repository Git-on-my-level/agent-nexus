package replaypolicy

import (
	"testing"
	"time"
)

func TestEmbeddedReplayPolicyInvariants(t *testing.T) {
	t.Parallel()

	if Retention() <= 0 {
		t.Fatalf("Retention() = %v, want > 0", Retention())
	}
	if Retention()%24*time.Hour != 0 && Retention() < 24*time.Hour {
		t.Fatalf("Retention() = %v, want at least 1 day", Retention())
	}
	if GCBatchSize() <= 0 {
		t.Fatalf("GCBatchSize() = %d, want > 0", GCBatchSize())
	}
	if policy.ReceiptRetentionDays <= policy.AutoRetryMaxAgeDays {
		t.Fatalf("retention days (%d) must exceed auto-retry window (%d)", policy.ReceiptRetentionDays, policy.AutoRetryMaxAgeDays)
	}
}
