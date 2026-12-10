package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

func trackConnections(s *http.Server) *atomic.Int64 {
	var connections atomic.Int64
	s.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			connections.Add(1)
		case http.StateClosed, http.StateHijacked:
			connections.Add(-1)
		}
	}
	return &connections
}

func drainHTTP(s *http.Server, connections *atomic.Int64, deadline time.Time) error {
	ctx, cancel := context.WithDeadline(context.Background(), minDeadline(deadline, time.Now().Add(5*time.Second)))
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		log.Printf("shutdown forcing remaining connections closed count=%d: %v", connections.Load(), err)
		if err := s.Close(); err != nil {
			return fmt.Errorf("force close HTTP: %w", err)
		}
	}
	return nil
}
func minDeadline(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
