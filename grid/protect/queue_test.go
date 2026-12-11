package protect

import (
	"context"
	"errors"
	"testing"
	"time"
)

func waitQueued(t *testing.T, q *Queue, expected int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for q.Queued() != expected {
		if time.Now().After(deadline) {
			t.Fatalf("queued = %d, want %d", q.Queued(), expected)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestSetLimitPreservesActiveSessions(t *testing.T) {
	q := New(2, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		if err := q.acquire(ctx, false); err != nil {
			t.Fatal(err)
		}
		q.Create()
	}
	q.SetLimit(1)
	result := make(chan error, 1)
	go func() { result <- q.acquire(ctx, false) }()
	waitQueued(t, q, 1)

	q.Release()
	if got := q.Stats(); got != (Stats{Limit: 1, Used: 1, Queued: 1}) {
		t.Fatalf("after releasing at capacity: %+v", got)
	}
	q.SetLimit(2)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if got := q.Stats(); got != (Stats{Limit: 2, Used: 1, Pending: 1}) {
		t.Fatalf("after raising limit: %+v", got)
	}
}

func TestPausedQueueFIFOAndCancellation(t *testing.T) {
	q := New(0, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := q.acquire(ctx, true); !errors.Is(err, errNoWait) {
		t.Fatalf("no-wait admission: %v", err)
	}
	cancelled, cancelFirst := context.WithCancel(ctx)
	results := make(chan int, 3)
	go func() {
		if err := q.acquire(cancelled, false); errors.Is(err, context.Canceled) {
			results <- 0
		}
	}()
	waitQueued(t, q, 1)
	go func() {
		if q.acquire(ctx, false) == nil {
			results <- 1
		}
	}()
	waitQueued(t, q, 2)
	go func() {
		if q.acquire(ctx, false) == nil {
			results <- 2
		}
	}()
	waitQueued(t, q, 3)
	cancelFirst()
	waitQueued(t, q, 2)
	select {
	case id := <-results:
		if id != 0 {
			t.Fatalf("admitted while paused: %d", id)
		}
	case <-ctx.Done():
		t.Fatal("cancelled waiter did not exit")
	}

	q.SetLimit(1)
	for _, want := range []int{1, 2} {
		select {
		case id := <-results:
			if id != want {
				t.Fatalf("got waiter %d, want %d", id, want)
			}
			q.Drop()
		case <-ctx.Done():
			t.Fatal("queued waiter did not resume")
		}
	}
}

func TestClientQuotaAllowsOtherClientsAndReleasesCapacity(t *testing.T) {
	q := New(3, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := q.acquireClient(ctx, false, "studio", 1); err != nil {
		t.Fatal(err)
	}
	q.Create()
	result := make(chan error, 1)
	go func() { result <- q.acquireClient(ctx, false, "studio", 1) }()
	waitQueued(t, q, 1)
	if err := q.acquireClient(ctx, true, "n8n", 1); err != nil {
		t.Fatalf("another client could not use a free grid slot: %v", err)
	}
	q.Drop("n8n")
	if err := q.acquireClient(ctx, true, "n8n", 1); err != nil {
		t.Fatalf("failed startup did not release the client slot: %v", err)
	}
	q.Create()
	q.Release("studio")
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	q.Drop("studio")
	q.Release("n8n")
	if got := q.Stats(); got != (Stats{Limit: 3}) {
		t.Fatalf("unexpected remaining allocations: %+v", got)
	}
}

func TestCancelledClientWaiterDoesNotConsumeQuota(t *testing.T) {
	q := New(2, false)
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- q.acquireClient(ctx, false, "generator", 0) }()
	waitQueued(t, q, 1)
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled request returned %v", err)
	}
	waitQueued(t, q, 0)
	if err := q.acquireClient(context.Background(), true, "generator", 1); err != nil {
		t.Fatal(err)
	}
	q.Drop("generator")
}
