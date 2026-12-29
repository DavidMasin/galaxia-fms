// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)
//
// Functions for the server side of handling websockets.

package websocket

import (
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"io"
	"log"
	"net"
	"net/http"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"
)

const pingInterval = time.Second * 10

// Wraps the Gorilla Websocket module so that we can define additional functions on it.
type Websocket struct {
	conn       *websocket.Conn
	writeMutex *sync.Mutex
	// While held, messages are kept here instead of being sent. Guarded by writeMutex.
	held    bool
	pending []Message
}

type Message struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

var websocketUpgrader = websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 2014}

// Upgrades the given HTTP request to a websocket connection.
func NewWebsocket(w http.ResponseWriter, r *http.Request) (*Websocket, error) {
	conn, err := websocketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil, err
	}
	// The pages send short commands; a message far past any of them is not read into memory.
	conn.SetReadLimit(MessageLimit)
	return &Websocket{conn: conn, writeMutex: new(sync.Mutex)}, nil
}

// MessageLimit is the largest message a page may send over its websocket.
const MessageLimit = 8 << 20

func NewTestWebsocket(conn *websocket.Conn) *Websocket {
	return &Websocket{conn: conn, writeMutex: new(sync.Mutex)}
}

func (ws *Websocket) Close() error {
	return ws.conn.Close()
}

// NetConn is the network connection under the websocket.
func (ws *Websocket) NetConn() net.Conn {
	return ws.conn.NetConn()
}

func (ws *Websocket) Read() (string, any, error) {
	var message Message
	err := ws.conn.ReadJSON(&message)
	if websocket.IsCloseError(
		err, websocket.CloseAbnormalClosure, websocket.CloseGoingAway, websocket.CloseNoStatusReceived,
	) {
		// This error indicates that the browser terminated the connection normally; rewrite it so that clients don't
		// log it.
		return "", nil, io.EOF
	}
	if err != nil {
		// Include the caller of this method in the error message.
		_, file, line, _ := runtime.Caller(1)
		filePathParts := strings.Split(file, "/")
		return "", nil, fmt.Errorf("[%s:%d] Websocket read error: %v", filePathParts[len(filePathParts)-1], line, err)
	}
	return message.Type, message.Data, nil
}

func (ws *Websocket) ReadWithTimeout(timeout time.Duration) (string, any, error) {
	type wsReadResult struct {
		messageType string
		message     any
		err         error
	}
	readChan := make(chan wsReadResult, 1)
	go func() {
		messageType, message, err := ws.Read()
		readChan <- wsReadResult{messageType, message, err}
	}()

	select {
	case result := <-readChan:
		return result.messageType, result.message, result.err
	case <-time.After(timeout):
		return "", nil, fmt.Errorf("Websocket read timed out after waiting for %v", timeout)
	}
}

// Hold makes Write keep messages instead of sending them, until Release. Code that answers a client while it holds a
// lock others wait for uses this, so that a client that is slow to read cannot keep the lock held: the answers go
// out once the lock is released. Messages from notifiers are kept back in the same way, in order.
func (ws *Websocket) Hold() {
	ws.writeMutex.Lock()
	defer ws.writeMutex.Unlock()
	ws.held = true
}

// Release sends the messages kept since Hold, in order, and lets Write send again.
func (ws *Websocket) Release() error {
	ws.writeMutex.Lock()
	defer ws.writeMutex.Unlock()
	ws.held = false
	pending := ws.pending
	ws.pending = nil
	for _, message := range pending {
		if err := ws.conn.WriteJSON(message); err != nil {
			return fmt.Errorf("Websocket write error: %v", err)
		}
	}
	return nil
}

func (ws *Websocket) Write(messageType string, data any) error {
	ws.writeMutex.Lock()
	defer ws.writeMutex.Unlock()
	if ws.held {
		// Written out now rather than when it is sent: by then the caller may no longer own what data refers to.
		encoded, err := json.Marshal(data)
		if err != nil {
			return fmt.Errorf("Websocket write error: %v", err)
		}
		ws.pending = append(ws.pending, Message{messageType, json.RawMessage(encoded)})
		return nil
	}
	err := ws.conn.WriteJSON(Message{messageType, data})
	if err != nil {
		// Include the caller of this method in the error message.
		_, file, line, _ := runtime.Caller(1)
		filePathParts := strings.Split(file, "/")
		return fmt.Errorf("[%s:%d] Websocket write error: %v", filePathParts[len(filePathParts)-1], line, err)
	}
	return nil
}

// Writes the notifier's current message. The message is produced under the notifier's producer lock if it has one,
// so this must not be called by code that already holds that lock.
func (ws *Websocket) WriteNotifier(notifier *Notifier) error {
	messageBody, err := notifier.snapshot()
	if err != nil {
		return fmt.Errorf("Websocket write error: %v", err)
	}
	return ws.Write(notifier.messageType, messageBody)
}

func (ws *Websocket) WriteError(errorMessage string) error {
	return ws.Write("error", errorMessage)
}

// Creates listeners for the given notifiers and loops forever to pass their output directly through to the websocket.
func (ws *Websocket) HandleNotifiers(notifiers ...*Notifier) {
	// Use reflection to dynamically build a select/case structure for all the notifiers.
	// All of them listen before the first message goes out: a client that has heard from one may act at once, and must
	// not miss what another says about it.
	listeners := make([]reflect.SelectCase, len(notifiers))
	for i, notifier := range notifiers {
		listener := notifier.listen()
		defer notifier.unlisten(listener)
		listeners[i] = reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(listener)}
	}

	// Send each notifier's respective data immediately upon connection to bootstrap the client state.
	for _, notifier := range notifiers {
		if notifier.messageProducer != nil {
			err := ws.WriteNotifier(notifier)
			if err != nil {
				log.Printf("Websocket error writing inital value for notifier %s: %v", notifier.messageType, err)
				return
			}
		}
	}

	// Add an additional case to periodically ping the websocket to detect whether the client has closed it.
	pingCase := reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(time.Tick(pingInterval))}
	pingIndex := len(listeners)
	listeners = append(listeners, pingCase)

	for {
		// Block until a message is available on any of the channels.
		chosenIndex, value, ok := reflect.Select(listeners)
		if ok && chosenIndex == pingIndex {
			err := ws.Write("ping", nil)
			if err != nil {
				// The client has probably closed the connection; bail out of the loop.
				return
			}
			continue
		}
		if !ok {
			log.Printf("Channel for notifier %v closed unexpectedly.", notifiers[chosenIndex])
			return
		}
		message, ok := value.Interface().(messageEnvelope)
		if !ok {
			log.Printf("Channel for notifier %v sent unexpected value %v.", notifiers[chosenIndex], value)
			continue
		}

		// Forward the message verbatim on to the websocket.
		err := ws.Write(message.messageType, message.messageBody)
		if err != nil {
			// The client has probably closed the connection; bail out of the loop.
			return
		}
	}
}
