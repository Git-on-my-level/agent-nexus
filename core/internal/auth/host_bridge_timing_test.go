package auth

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"agent-nexus-core/internal/loopstats"
)

func TestHostBridgeRecordsOnlyCommittedJobChanges(t *testing.T) {
	s, host, actors := bridgeFixture(t)
	loopstats.Write(io.Discard)
	agent := BridgeAgent{ActorID: actors[0], Jobs: []BridgeJob{{"wake", true, false}, {"git", true, true}}}
	in := BridgeCheckIn{InstanceID: "instance", Version: "version", Agents: []BridgeAgent{agent}}
	put := func() {
		t.Helper()
		in.Sequence++
		if _, err := s.CheckInHostBridge(context.Background(), host, time.Now().UTC().Format(time.RFC3339Nano), in); err != nil {
			t.Fatal(err)
		}
	}
	put()
	agent.Jobs[0], agent.Jobs[1] = agent.Jobs[1], agent.Jobs[0]
	put()
	agent.Jobs[1].Ready = true
	put()
	in.Agents = []BridgeAgent{}
	put()
	if _, err := s.CheckInHostBridge(context.Background(), host, time.Now().UTC().Format(time.RFC3339Nano), in); err == nil {
		t.Fatal("replayed sequence accepted")
	}
	var report bytes.Buffer
	loopstats.Write(&report)
	for _, want := range []string{"bridge_checkin jobs_changed=true count=3\n", "bridge_checkin jobs_changed=false count=1\n"} {
		if !strings.Contains(report.String(), want) {
			t.Errorf("missing %q in %s", want, report.String())
		}
	}
}
