//go:build !linux

package httpclient

import "syscall"

func dialSocketControl(_, _ string, _ syscall.RawConn) error {
	return nil
}
