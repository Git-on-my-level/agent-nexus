package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// connectionCounter tracks open HTTP connections so shutdown can join handlers.
// http.Server.Close closes sockets and returns before ServeHTTP does.
type connectionCounter struct {
	n    atomic.Int64
	mu   sync.Mutex
	cond sync.Cond
}

func trackConnections(s *http.Server) *connectionCounter {
	c := &connectionCounter{}
	c.cond.L = &c.mu
	s.ConnState = func(_ net.Conn, state http.ConnState) {
		var delta int64
		switch state {
		case http.StateNew:
			delta = 1
		case http.StateClosed, http.StateHijacked:
			delta = -1
		default:
			return
		}
		c.mu.Lock()
		if c.n.Add(delta) <= 0 {
			c.cond.Broadcast()
		}
		c.mu.Unlock()
	}
	return c
}

func (c *connectionCounter) wait() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.n.Load() > 0 {
		c.cond.Wait()
	}
}

func drainHTTP(s *http.Server, connections *connectionCounter, deadline time.Time) error {
	ctx, cancel := context.WithDeadline(context.Background(), minDeadline(deadline, time.Now().Add(5*time.Second)))
	defer cancel()
	var closeErr error
	if err := s.Shutdown(ctx); err != nil {
		log.Printf("shutdown forcing remaining connections closed count=%d: %v", connections.n.Load(), err)
		// Close drops sockets without waiting for handlers. A serving query can
		// stay inside SQLite for the connection busy timeout after that.
		closeErr = s.Close()
	}
	connections.wait()
	if closeErr != nil {
		return fmt.Errorf("force close HTTP: %w", closeErr)
	}
	return nil
}

// joinBackground cancels maintenance and waits until it and the sidecar have
// left the database. The shutdown budget must not abandon this wait: a
// checkpoint that runs while they are still inside SQLite is not the last use.
func joinBackground(cancel context.CancelFunc, workers *sync.WaitGroup, waitSidecar func()) {
	if cancel != nil {
		cancel()
	}
	if workers != nil {
		workers.Wait()
	}
	if waitSidecar != nil {
		waitSidecar()
	}
}

func minDeadline(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
