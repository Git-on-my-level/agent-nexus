package loopstats

import (
	"fmt"
	"io"
	"sync/atomic"
)

var grants = [...]struct {
	name string
	n    atomic.Uint64
}{
	{name: "host_assertion"}, {name: "refresh_token"}, {name: "assertion"}, {name: "workspace_human_grant"}, {name: "workspace_managed_agent_grant"},
}
var bridgeJobs [2]atomic.Uint64

func TokenIssued(grant string) {
	for i := range grants {
		if grants[i].name == grant {
			grants[i].n.Add(1)
			return
		}
	}
}
func BridgeCheckedIn(changed bool) {
	if changed {
		bridgeJobs[1].Add(1)
	} else {
		bridgeJobs[0].Add(1)
	}
}
func writeTraffic(w io.Writer) {
	for i := range grants {
		fmt.Fprintf(w, "token_issuance grant=%s count=%d\n", grants[i].name, grants[i].n.Swap(0))
	}
	for i := range bridgeJobs {
		fmt.Fprintf(w, "bridge_checkin jobs_changed=%t count=%d\n", i == 1, bridgeJobs[i].Swap(0))
	}
}
