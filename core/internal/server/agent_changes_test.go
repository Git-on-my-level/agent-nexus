package server

import (
	"sync"
	"testing"
	"time"
)

func TestAgentChangeHubPublishNeverDeadlocksUnderConcurrentReads(t *testing.T) {
	t.Parallel()

	hub := newAgentChangeHub()
	const subscribers = 4
	const publishes = 2000

	var wg sync.WaitGroup
	stop := make(chan struct{})
	channels := make([]<-chan uint64, subscribers)
	cancels := make([]func(), subscribers)
	for i := 0; i < subscribers; i++ {
		ch, cancel := hub.subscribe()
		channels[i] = ch
		cancels[i] = cancel
		defer cancel()
	}

	for i := 0; i < subscribers; i++ {
		ch := channels[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			var last uint64
			for {
				select {
				case rev := <-ch:
					if rev < last {
						t.Errorf("revision moved backwards: %d < %d", rev, last)
					}
					last = rev
				case <-stop:
					return
				}
			}
		}()
	}

	published := make(chan struct{})
	go func() {
		defer close(published)
		for i := 0; i < publishes; i++ {
			hub.publish()
		}
	}()

	select {
	case <-published:
	case <-time.After(5 * time.Second):
		close(stop)
		t.Fatal("agentChangeHub.publish deadlocked under concurrent subscriber reads")
	}

	close(stop)
	wg.Wait()

	// Publish one final revision while no reader is draining and verify every
	// subscriber receives the exact latest revision.
	hub.publish()
	want := uint64(publishes + 1)
	for i, ch := range channels {
		var got uint64
		for {
			select {
			case rev := <-ch:
				got = rev
			default:
				goto checked
			}
		}
	checked:
		if got != want {
			t.Fatalf("subscriber %d latest revision = %d, want %d", i, got, want)
		}
	}
}

func TestAgentChangeHubPublishCoalescesUnreadRevisions(t *testing.T) {
	t.Parallel()

	hub := newAgentChangeHub()
	ch, cancel := hub.subscribe()
	defer cancel()

	// Initial revision 0 is queued on subscribe; subsequent publishes coalesce
	// to the latest revision without blocking.
	hub.publish()
	hub.publish()
	hub.publish()

	select {
	case got := <-ch:
		if got != 3 {
			t.Fatalf("coalesced revision = %d, want 3", got)
		}
	default:
		t.Fatal("expected latest revision in subscriber channel")
	}
}
