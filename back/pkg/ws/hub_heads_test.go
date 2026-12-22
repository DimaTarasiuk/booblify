package ws

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"
)

func TestBroadcastPresenceHeadsOnly(t *testing.T) {
	hub := NewHub(func(*http.Request) bool { return true }, nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	head := &Client{send: make(chan []byte, 8), userID: 1, username: "head", role: "head"}
	user := &Client{send: make(chan []byte, 8), userID: 2, username: "user", role: "user"}
	chat := &Client{send: make(chan []byte, 8), conversationID: 9, userID: 1, username: "head", role: "head"}

	hub.register <- head
	hub.register <- user
	hub.register <- chat

	drain := func(c *Client) {
		deadline := time.After(time.Second)
		for {
			select {
			case <-c.send:
			case <-deadline:
				return
			case <-time.After(20 * time.Millisecond):
				return
			}
		}
	}
	drain(head)
	drain(user)

	payload := []byte(`{"type":"random_stats","waiting":1}`)
	hub.BroadcastPresenceHeads(payload)

	select {
	case got := <-head.send:
		if !bytes.Equal(got, payload) {
			t.Fatalf("head got %s", got)
		}
	case <-time.After(time.Second):
		t.Fatal("head did not receive random_stats")
	}

	select {
	case got := <-user.send:
		t.Fatalf("user received %s", got)
	case got := <-chat.send:
		t.Fatalf("chat socket received %s", got)
	case <-time.After(50 * time.Millisecond):
	}
}
