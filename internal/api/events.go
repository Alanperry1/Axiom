package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"axiom/internal/storage"
)

// A subscriber with a pending event can recover the full history from SQLite.
type Hub struct {
	mu   sync.Mutex
	subs map[chan *storage.Event]struct{}
	done chan struct{}
}

func NewHub() *Hub {
	return &Hub{subs: make(map[chan *storage.Event]struct{}), done: make(chan struct{})}
}
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	select {
	case <-h.done:
	default:
		close(h.done)
	}
}

// A nil event signals a management change. Request events carry the committed audit row.
func (h *Hub) Publish(event *storage.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- event:
		default:
		}
	}
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ch := make(chan *storage.Event, 1)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.subs, ch); h.mu.Unlock() }()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	ctrl := http.NewResponseController(w)
	send := func(frame string) error {
		_ = ctrl.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprint(w, frame); err != nil {
			return err
		}
		err := ctrl.Flush()
		_ = ctrl.SetWriteDeadline(time.Time{})
		return err
	}
	const update = "event: update\ndata: {}\n\n"
	if send(update) != nil {
		return
	}
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case event := <-ch:
			frame := update
			if event != nil {
				data, err := json.Marshal(event)
				if err != nil {
					return
				}
				frame = "event: request\ndata: " + string(data) + "\n\n"
			}
			if send(frame) != nil {
				return
			}
		case <-t.C:
			if send(": heartbeat\n\n") != nil {
				return
			}
		case <-r.Context().Done():
			return
		case <-h.done:
			return
		}
	}
}
