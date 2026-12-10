package loopstats

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestAccountingResetsCountsAndKeepsNames(t *testing.T) {
	registry.Lock()
	registry.loops = map[string]counters{}
	registry.Unlock()
	Register("dormant")
	ctx, finish := Start(context.Background(), "test_loop")
	Rows(ctx, 7)
	finish()
	var b bytes.Buffer
	Write(&b)
	if !strings.Contains(b.String(), "background_loop=test_loop runs=1 busy_ms=") || !strings.Contains(b.String(), " rows=7 wait_ms=0 hold_ms=0 io_ms=0\n") || !strings.Contains(b.String(), "background_loop=dormant runs=0 busy_ms=0 rows=0") {
		t.Fatal(b.String())
	}
	b.Reset()
	Write(&b)
	if !strings.Contains(b.String(), "background_loop=test_loop runs=0 busy_ms=0 rows=0") {
		t.Fatal(b.String())
	}
}

func TestPhaseAndTrafficReportsReset(t *testing.T) {
	ctx, end := Start(context.Background(), "test_phases")
	AddPhase(ctx, "writer_wait", 2*time.Millisecond)
	AddPhase(ctx, "write_hold", 3*time.Millisecond)
	AddPhase(ctx, "io", 5*time.Millisecond)
	end()
	TokenIssued("assertion")
	TokenIssued("unknown_input")
	BridgeCheckedIn(false)
	BridgeCheckedIn(true)
	var b bytes.Buffer
	Write(&b)
	for _, want := range []string{"wait_ms=2 hold_ms=3 io_ms=5", "token_issuance grant=assertion count=1", "bridge_checkin jobs_changed=false count=1", "bridge_checkin jobs_changed=true count=1"} {
		if !strings.Contains(b.String(), want) {
			t.Fatal(b.String())
		}
	}
	b.Reset()
	Write(&b)
	if strings.Contains(b.String(), "unknown_input") || !strings.Contains(b.String(), "token_issuance grant=assertion count=0") {
		t.Fatal(b.String())
	}
}
