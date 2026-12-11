package main

import (
	"net/http"

	"github.com/aerokube/selenoid/session"
)

// Each caller holds sess.Lock.
func stopIdleLocked(sess *session.Session) {
	select {
	case <-sess.TimeoutCh:
	default:
		if sess.TimeoutCh != nil {
			close(sess.TimeoutCh)
		}
	}
	sess.TimeoutCh = nil
}

func refreshIdleLocked(r *http.Request, sess *session.Session, id string, requestID uint64) {
	stopIdleLocked(sess)
	if sess.LiveStreams > 0 || sess.IdleExpired {
		return
	}
	target := request{r}.session(id)
	var current chan struct{}
	current = onTimeout(sess.Timeout, func() {
		sess.Lock.Lock()
		expired := sess.TimeoutCh == current
		if expired {
			sess.IdleExpired = true
		}
		sess.Lock.Unlock()
		if expired {
			target.Delete(requestID)
		}
	})
	sess.TimeoutCh = current
}

func openSessionStream(r *http.Request, sess *session.Session, id string, requestID uint64) (func(), bool) {
	sess.Lock.Lock()
	defer sess.Lock.Unlock()
	if current, ok := sessions.Get(id); !ok || current != sess || sess.IdleExpired {
		return nil, false
	}
	sess.LiveStreams++
	stopIdleLocked(sess)
	return func() {
		sess.Lock.Lock()
		defer sess.Lock.Unlock()
		sess.LiveStreams--
		if current, ok := sessions.Get(id); ok && current == sess {
			refreshIdleLocked(r, sess, id, requestID)
		}
	}, true
}
