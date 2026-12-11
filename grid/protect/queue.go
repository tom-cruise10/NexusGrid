package protect

import (
	"container/list"
	"context"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aerokube/selenoid/info"
	"github.com/aerokube/selenoid/jsonerror"
)

var (
	errNoWait    = errors.New(http.StatusText(http.StatusTooManyRequests))
	errQueueFull = errors.New("queue is full")
)

type Stats struct {
	Limit   int
	Pending int
	Used    int
	Queued  int
}

const QuotaHeader = "X-Nexus-Client-Quota"

var clientID = regexp.MustCompile("^[a-f0-9]{24}$")

type quotaKey struct{}

func Client(ctx context.Context) string {
	owner, _ := ctx.Value(quotaKey{}).(string)
	return owner
}

type clientUsage struct{ count, limit int }

type Queue struct {
	disabled bool
	mu       sync.Mutex
	limit    int
	pending  int
	used     int
	waiting  list.List
	clients  map[string]clientUsage
}

type waiter struct {
	entry *list.Element
	ready chan struct{}
	owner string
}

func New(size int, disabled bool) *Queue {
	return &Queue{disabled: disabled, limit: size, clients: make(map[string]clientUsage)}
}

func (q *Queue) Stats() Stats {
	q.mu.Lock()
	defer q.mu.Unlock()
	return Stats{Limit: q.limit, Pending: q.pending, Used: q.used, Queued: q.waiting.Len()}
}

func (q *Queue) Used() int    { return q.Stats().Used }
func (q *Queue) Pending() int { return q.Stats().Pending }
func (q *Queue) Queued() int  { return q.Stats().Queued }

func (q *Queue) SetLimit(limit int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.limit = limit
	q.admitWaiting()
}

func (q *Queue) available(owner string) bool {
	usage := q.clients[owner]
	return owner == "" || usage.limit < 0 || usage.count < usage.limit
}

func (q *Queue) reserve(owner string) {
	q.pending++
	if owner != "" {
		usage := q.clients[owner]
		usage.count++
		q.clients[owner] = usage
	}
}

func (q *Queue) unreserve(owner string) {
	if owner != "" {
		usage := q.clients[owner]
		usage.count--
		q.clients[owner] = usage
		q.prune(owner)
	}
}

func (q *Queue) prune(owner string) {
	if owner == "" || q.clients[owner].count != 0 {
		return
	}
	for entry := q.waiting.Front(); entry != nil; entry = entry.Next() {
		if entry.Value.(*waiter).owner == owner {
			return
		}
	}
	delete(q.clients, owner)
}

func (q *Queue) admitWaiting() {
	for entry := q.waiting.Front(); entry != nil && q.used+q.pending < q.limit; {
		next := entry.Next()
		current := entry.Value.(*waiter)
		if q.available(current.owner) {
			q.waiting.Remove(entry)
			current.entry = nil
			q.reserve(current.owner)
			close(current.ready)
		}
		entry = next
	}
}

func (q *Queue) acquire(ctx context.Context, noWait bool) error {
	return q.acquireClient(ctx, noWait, "", -1)
}

func (q *Queue) acquireClient(ctx context.Context, noWait bool, owner string, limit int) error {
	q.mu.Lock()
	if err := ctx.Err(); err != nil {
		q.mu.Unlock()
		return err
	}
	if owner != "" {
		usage := q.clients[owner]
		usage.limit = limit
		q.clients[owner] = usage
	}
	q.admitWaiting()
	if q.used+q.pending < q.limit && q.available(owner) {
		q.reserve(owner)
		q.mu.Unlock()
		return nil
	}
	if noWait {
		q.prune(owner)
		q.mu.Unlock()
		return errNoWait
	}
	if q.disabled {
		q.prune(owner)
		q.mu.Unlock()
		return errQueueFull
	}
	current := &waiter{ready: make(chan struct{}), owner: owner}
	current.entry = q.waiting.PushBack(current)
	q.mu.Unlock()

	select {
	case <-current.ready:
		if err := ctx.Err(); err != nil {
			q.Drop(owner)
			return err
		}
		return nil
	case <-ctx.Done():
		q.mu.Lock()
		if current.entry != nil {
			q.waiting.Remove(current.entry)
			q.prune(owner)
		} else {
			q.pending--
			q.unreserve(owner)
		}
		q.admitWaiting()
		q.mu.Unlock()
		return ctx.Err()
	}
}

// Try preserves the immediate rejection behavior for callers that compose queue handlers.
func (q *Queue) Try(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, noWait := r.Header["X-Selenoid-No-Wait"]
		stats := q.Stats()
		if noWait && stats.Pending+stats.Used >= stats.Limit {
			jsonerror.UnknownError(errNoWait).Encode(w)
			return
		}
		next(w, r)
	}
}

func (q *Queue) Check(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		stats := q.Stats()
		if q.disabled && stats.Pending+stats.Used >= stats.Limit {
			user, remote := info.RequestInfo(r)
			log.Printf("[-] [QUEUE_IS_FULL] [%s] [%s]", user, remote)
			jsonerror.UnknownError(errQueueFull).Encode(w)
			return
		}
		next(w, r)
	}
}

func (q *Queue) Protect(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, remote := info.RequestInfo(r)
		log.Printf("[-] [NEW_REQUEST] [%s] [%s]", user, remote)
		started := time.Now()
		_, noWait := r.Header["X-Selenoid-No-Wait"]
		owner, rawLimit, _ := strings.Cut(r.Header.Get(QuotaHeader), ":")
		limit, err := strconv.Atoi(rawLimit)
		if err != nil || limit < -1 || limit > 1000 || !clientID.MatchString(owner) {
			owner, limit = "", -1
		}
		r.Header.Del(QuotaHeader)
		switch err := q.acquireClient(r.Context(), noWait, owner, limit); err {
		case nil:
			log.Printf("[-] [NEW_REQUEST_ACCEPTED] [%s] [%s]", user, remote)
			next(w, r.WithContext(context.WithValue(r.Context(), quotaKey{}, owner)))
		case errQueueFull:
			log.Printf("[-] [QUEUE_IS_FULL] [%s] [%s]", user, remote)
			jsonerror.UnknownError(err).Encode(w)
		case errNoWait:
			jsonerror.UnknownError(err).Encode(w)
		default:
			log.Printf("[-] [CLIENT_DISCONNECTED] [%s] [%s] [%s]", user, remote, time.Since(started))
		}
	}
}

func (q *Queue) Drop(owner ...string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending--
	if len(owner) > 0 {
		q.unreserve(owner[0])
	}
	q.admitWaiting()
}

func (q *Queue) Create() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pending--
	q.used++
}

func (q *Queue) Release(owner ...string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.used--
	if len(owner) > 0 {
		q.unreserve(owner[0])
	}
	q.admitWaiting()
}
