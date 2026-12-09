//go:build linux

package httpclient

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// tcpUserTimeoutMS caps how long Linux will retransmit unacknowledged TCP data
// before failing a half-open socket (default tcp_retries2=15 can stall ~15m).
const tcpUserTimeoutMS = 20_000

func dialSocketControl(_, _ string, raw syscall.RawConn) error {
	var setErr error
	if err := raw.Control(func(fd uintptr) {
		setErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT, tcpUserTimeoutMS)
	}); err != nil {
		return err
	}
	return setErr
}
