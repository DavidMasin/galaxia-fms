// Copyright 2018 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package websocket

import (
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWebsocket(t *testing.T) {
	// Set up some fake notifiers.
	notifier1 := NewNotifier("messageType1", func() any { return "test message" })
	notifier2 := NewNotifier("messageType2", nil)
	// The third notifier describes a value that changes. The lock that guards the value is the notifier's producer
	// lock: the server reads the value under it for each client that connects, and the test holds it to change the
	// value and notify.
	var valueMutex sync.Mutex
	changingValue := 123.45
	notifier3 := NewNotifier("messageType3", func() any { return changingValue })
	notifier3.SetProducerLocker(&valueMutex)

	// Start up a fake server with a trivial websocket handler.
	testWebsocketHandler := func(w http.ResponseWriter, r *http.Request) {
		ws, err := NewWebsocket(w, r)
		assert.Nil(t, err)
		defer ws.Close()

		// Subscribe the websocket to the notifiers whose messages will be passed on, in a separate goroutine.
		go ws.HandleNotifiers(notifier3, notifier2, notifier1)

		// Loop, waiting for commands and responding to them, until the client closes the connection.
		for {
			messageType, data, err := ws.Read()
			if err != nil {
				if err == io.EOF {
					// Client has closed the connection; nothing to do here.
					return
				} else {
					assert.Fail(t, err.Error())
					return
				}
			}

			switch messageType {
			case "sendMessageType1":
				ws.WriteNotifier(notifier1)
			case "sendError":
				ws.WriteError("error message")
			default:
				// Echo the commands back out.
				err = ws.Write(messageType, data)
				assert.Nil(t, err)
			}
		}
	}
	handler := http.NewServeMux()
	handler.HandleFunc("/", testWebsocketHandler)
	server := httptest.NewServer(handler)
	defer server.Close()
	wsUrl := "ws" + server.URL[len("http"):]

	// Create a client connection to the websocket handler on the server.
	conn, _, err := websocket.DefaultDialer.Dial(wsUrl, nil)
	assert.Nil(t, err)
	ws := NewTestWebsocket(conn)

	// Ensure the initial messages are sent upon connection.
	assertMessage(t, ws, "messageType3", changingValue)
	assertMessage(t, ws, "messageType1", "test message")

	// Trigger and read notifications.
	notifier2.Notify()
	assertMessage(t, ws, "messageType2", nil)
	notifier1.Notify()
	assertMessage(t, ws, "messageType1", "test message")
	notifier3.Notify()
	assertMessage(t, ws, "messageType3", changingValue)
	valueMutex.Lock()
	changingValue = 254.254
	notifier3.Notify()
	valueMutex.Unlock()
	assertMessage(t, ws, "messageType3", 254.254)
	notifier1.NotifyWithMessage("test message 2")
	assertMessage(t, ws, "messageType1", "test message 2")
	notifier3.NotifyWithMessage("test message 3")
	assertMessage(t, ws, "messageType3", "test message 3")

	// Test sending commands back.
	ws.Write("sendMessageType1", nil)
	assertMessage(t, ws, "messageType1", "test message")
	ws.Write("messageType4", "test message 4")
	assertMessage(t, ws, "messageType4", "test message 4")
	ws.Write("sendError", nil)
	assertMessage(t, ws, "error", "error message")

	// While held, messages are kept back in order, and released together.
	ws.Hold()
	assert.Nil(t, ws.Write("messageType5", "held 1"))
	assert.Nil(t, ws.Write("messageType5", map[string]int{"held": 2}))
	assert.Equal(t, 2, len(ws.pending))
	assert.NotNil(t, ws.Write("messageType5", make(chan int)), "what cannot be written as JSON is refused at once")
	assert.Nil(t, ws.Release())
	assert.Equal(t, 0, len(ws.pending))
	assertMessage(t, ws, "messageType5", "held 1")
	assertMessage(t, ws, "messageType5", map[string]any{"held": 2.0})
	assert.Nil(t, ws.Release(), "releasing with nothing held is harmless")
	ws.Write("messageType4", "sent at once again")
	assertMessage(t, ws, "messageType4", "sent at once again")

	// Ensure the read times out if there is nothing to read.
	_, _, err = ws.ReadWithTimeout(time.Millisecond)
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "timed out")
	}

	// Test that closing the connection eliminates the listeners: the server's side notices when it next reads or
	// writes, and then stops listening to every notifier.
	assert.Nil(t, ws.Close())
	assert.Eventually(t, func() bool {
		notifier1.Notify()
		return listenerCount(notifier1) == 0 && listenerCount(notifier2) == 0 && listenerCount(notifier3) == 0
	}, 5*time.Second, 5*time.Millisecond)
}

func listenerCount(notifier *Notifier) int {
	notifier.mutex.Lock()
	defer notifier.mutex.Unlock()
	return len(notifier.listeners)
}

func assertMessage(t *testing.T, ws *Websocket, expectedMessageType string, expectedMessageBody any) {
	messageType, messageBody, err := ws.ReadWithTimeout(time.Second)
	if assert.Nil(t, err) {
		assert.Equal(t, expectedMessageType, messageType)
		assert.Equal(t, expectedMessageBody, messageBody)
	}
}

// A client may act on the first message it gets, and hears what comes of it from any of the notifiers.
func TestHandleNotifiersListensBeforeItSends(t *testing.T) {
	second := NewNotifier("second", nil)
	first := NewNotifier("first", func() any {
		second.NotifyWithMessage("what the client did")
		return "go ahead"
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := NewWebsocket(w, r)
		if assert.Nil(t, err) {
			defer ws.Close()
			ws.HandleNotifiers(first, second)
		}
	}))
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[len("http"):], nil)
	assert.Nil(t, err)
	defer conn.Close()
	ws := NewTestWebsocket(conn)
	assertMessage(t, ws, "first", "go ahead")
	assertMessage(t, ws, "second", "what the client did")
}

// A message past the limit ends the connection instead of being read into memory.
func TestAMessagePastTheLimitIsRefused(t *testing.T) {
	results := make(chan error, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := NewWebsocket(w, r)
		if err != nil {
			results <- err
			return
		}
		_, _, err = ws.Read()
		ws.Close()
		results <- err
	}))
	defer server.Close()
	conn, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[len("http"):], nil)
	assert.Nil(t, err)
	defer conn.Close()
	big := []byte(`{"type":"x","data":"` + strings.Repeat("a", MessageLimit) + `"}`)
	go func() { _ = conn.WriteMessage(websocket.TextMessage, big) }()
	select {
	case err := <-results:
		assert.Error(t, err)
	// Long, since the race detector makes reading this much slow. A refusal ends the wait at once.
	case <-time.After(2 * time.Minute):
		t.Fatal("the message past the limit was not refused")
	}
}
