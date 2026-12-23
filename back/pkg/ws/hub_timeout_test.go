package ws

import (
	"net/http"
	"testing"
	"time"
)

func TestHubSendsReturnWhenRunIsNotReading(t *testing.T) {
	hub := NewHub(func(*http.Request) bool { return true }, nil, nil)

	for i := 0; i < cap(hub.broadcast); i++ {
		hub.broadcast <- envelope{conversationID: 1, payload: []byte("x")}
	}
	for i := 0; i < cap(hub.notifyUser); i++ {
		hub.notifyUser <- userEnvelope{userID: 1, payload: []byte("x")}
	}
	for i := 0; i < cap(hub.kickUser); i++ {
		hub.kickUser <- userEnvelope{userID: 1, payload: []byte("x")}
	}
	for i := 0; i < cap(hub.presenceAll); i++ {
		hub.presenceAll <- []byte("x")
	}
	for i := 0; i < cap(hub.presenceHeads); i++ {
		hub.presenceHeads <- []byte("x")
	}
	for i := 0; i < cap(hub.onlineReq); i++ {
		hub.onlineReq <- make(chan onlineSnapshot, 1)
	}

	done := make(chan struct{})
	go func() {
		hub.BroadcastTo(1, []byte(`{"type":"message"}`))
		hub.NotifyUser(1, []byte(`{"type":"notify"}`))
		hub.KickUser(1, "kicked")
		hub.BroadcastPresence([]byte(`{"type":"presence"}`))
		hub.BroadcastPresenceHeads([]byte(`{"type":"random_stats"}`))
		_ = hub.OnlineUserIDs()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("hub sends blocked HTTP path while Run was not reading")
	}
}
