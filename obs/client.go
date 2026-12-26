// Package obs drives OBS Studio through obs-websocket 5 (bundled with OBS since version 28): it switches scenes as
// the match goes, records each match to a file named after it, and starts and stops the stream when asked.
//
// The client in this file speaks the protocol directly over gorilla/websocket. The FMS uses six requests and two
// events, which is less code than adapting a general library, and the tests can stand in for OBS with a plain
// websocket server.
package obs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultPort is the port obs-websocket listens on unless it was changed in OBS.
const DefaultPort = 4455

// The opcodes of obs-websocket 5.
const (
	opHello           = 0
	opIdentify        = 1
	opIdentified      = 2
	opEvent           = 5
	opRequest         = 6
	opRequestResponse = 7
)

// The event groups listened to: changes to another scene collection, scene changes, output (recording, streaming and replay) changes, and played files
// coming to their end.
const (
	subscribeConfig  = 1 << 1
	subscribeScenes  = 1 << 2
	subscribeOutputs = 1 << 6
	subscribeMedia   = 1 << 8
)

// closeAuthenticationFailed is the close code OBS sends when the password is wrong.
const closeAuthenticationFailed = 4009

// ErrAuthentication means OBS refused the password.
var ErrAuthentication = errors.New("OBS refused the password")

// Event is an event OBS sent.
type Event struct {
	Type string
	Data json.RawMessage
}

// RequestError is a request that OBS answered but did not carry out.
type RequestError struct {
	Request string
	Code    int
	Comment string
}

func (err *RequestError) Error() string {
	if err.Comment != "" {
		return fmt.Sprintf("OBS refused %s: %s (code %d)", err.Request, err.Comment, err.Code)
	}
	return fmt.Sprintf("OBS refused %s (code %d)", err.Request, err.Code)
}

type message struct {
	Op   int             `json:"op"`
	Data json.RawMessage `json:"d"`
}

type requestResponse struct {
	RequestType   string `json:"requestType"`
	RequestId     string `json:"requestId"`
	RequestStatus struct {
		Result  bool   `json:"result"`
		Code    int    `json:"code"`
		Comment string `json:"comment"`
	} `json:"requestStatus"`
	ResponseData json.RawMessage `json:"responseData"`
}

type response struct {
	data json.RawMessage
	err  error
}

// Client is one connection to OBS.
type Client struct {
	conn      *websocket.Conn
	writeLock sync.Mutex
	lock      sync.Mutex
	nextId    int
	pending   map[string]chan response
	events    chan Event
	done      chan struct{}
	err       error // Why the connection ended; set before done is closed.
}

// WebsocketUrl turns what a person types for OBS's address into a websocket URL: "localhost", "10.0.100.5:4455" and
// "ws://host:port" all work.
func WebsocketUrl(address string) (string, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		address = "localhost"
	}
	if !strings.Contains(address, "://") {
		address = "ws://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "ws" && parsed.Scheme != "wss") {
		return "", fmt.Errorf("%q is not an address OBS can be reached at; write it as host or host:port", address)
	}
	if parsed.Port() == "" {
		parsed.Host = net.JoinHostPort(parsed.Hostname(), strconv.Itoa(DefaultPort))
	}
	return parsed.String(), nil
}

// Dial connects to OBS and identifies with the password, if OBS asks for one.
func Dial(ctx context.Context, address, password string) (*Client, error) {
	wsUrl, err := WebsocketUrl(address)
	if err != nil {
		return nil, err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := dialer.DialContext(ctx, wsUrl, nil)
	if err != nil {
		return nil, fmt.Errorf("could not reach OBS at %s: %w", wsUrl, err)
	}
	client := &Client{
		conn: conn, pending: make(map[string]chan response), events: make(chan Event, 64), done: make(chan struct{}),
	}
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetReadDeadline(deadline)
	}
	if err = client.identify(password); err != nil {
		conn.Close()
		return nil, err
	}
	conn.SetReadDeadline(time.Time{})
	go client.readLoop()
	return client, nil
}

func (client *Client) identify(password string) error {
	var hello message
	if err := client.conn.ReadJSON(&hello); err != nil {
		return fmt.Errorf("OBS did not greet: %w", err)
	}
	if hello.Op != opHello {
		return fmt.Errorf("OBS greeted with opcode %d instead of Hello", hello.Op)
	}
	var helloData struct {
		RpcVersion     int `json:"rpcVersion"`
		Authentication *struct {
			Challenge string `json:"challenge"`
			Salt      string `json:"salt"`
		} `json:"authentication"`
	}
	if err := json.Unmarshal(hello.Data, &helloData); err != nil {
		return fmt.Errorf("could not read OBS's greeting: %w", err)
	}
	identify := map[string]any{"rpcVersion": 1, "eventSubscriptions": subscribeConfig | subscribeScenes | subscribeOutputs |
		subscribeMedia}
	if helloData.Authentication != nil {
		if password == "" {
			return fmt.Errorf("%w: OBS asks for one and none is set", ErrAuthentication)
		}
		identify["authentication"] = authenticationString(
			password, helloData.Authentication.Salt, helloData.Authentication.Challenge,
		)
	}
	if err := client.write(opIdentify, identify); err != nil {
		return err
	}
	var identified message
	if err := client.conn.ReadJSON(&identified); err != nil {
		if websocket.IsCloseError(err, closeAuthenticationFailed) {
			return ErrAuthentication
		}
		return fmt.Errorf("OBS closed the connection while identifying: %w", err)
	}
	if identified.Op != opIdentified {
		return fmt.Errorf("OBS answered Identify with opcode %d", identified.Op)
	}
	return nil
}

// authenticationString is obs-websocket's answer to its challenge:
// base64(sha256(base64(sha256(password + salt)) + challenge)).
func authenticationString(password, salt, challenge string) string {
	secret := sha256.Sum256([]byte(password + salt))
	secretBase64 := base64.StdEncoding.EncodeToString(secret[:])
	answer := sha256.Sum256([]byte(secretBase64 + challenge))
	return base64.StdEncoding.EncodeToString(answer[:])
}

func (client *Client) write(op int, data any) error {
	encoded, err := json.Marshal(data)
	if err != nil {
		return err
	}
	client.writeLock.Lock()
	defer client.writeLock.Unlock()
	client.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return client.conn.WriteJSON(message{Op: op, Data: encoded})
}

func (client *Client) readLoop() {
	var err error
	defer func() {
		client.lock.Lock()
		client.err = err
		for id, waiting := range client.pending {
			waiting <- response{err: fmt.Errorf("the connection to OBS was lost: %w", err)}
			delete(client.pending, id)
		}
		client.lock.Unlock()
		close(client.events)
		close(client.done)
		client.conn.Close()
	}()
	for {
		var received message
		if err = client.conn.ReadJSON(&received); err != nil {
			return
		}
		switch received.Op {
		case opRequestResponse:
			var answer requestResponse
			if json.Unmarshal(received.Data, &answer) != nil {
				continue
			}
			client.lock.Lock()
			waiting, ok := client.pending[answer.RequestId]
			delete(client.pending, answer.RequestId)
			client.lock.Unlock()
			if !ok {
				continue
			}
			if answer.RequestStatus.Result {
				waiting <- response{data: answer.ResponseData}
			} else {
				waiting <- response{err: &RequestError{
					Request: answer.RequestType, Code: answer.RequestStatus.Code, Comment: answer.RequestStatus.Comment,
				}}
			}
		case opEvent:
			var event struct {
				EventType string          `json:"eventType"`
				EventData json.RawMessage `json:"eventData"`
			}
			if json.Unmarshal(received.Data, &event) != nil {
				continue
			}
			select {
			case client.events <- Event{Type: event.EventType, Data: event.EventData}:
			default: // Nobody is reading fast enough; the state is asked for again on the next change anyway.
			}
		}
	}
}

// Request sends a request and waits for OBS to carry it out. It returns the response data.
func (client *Client) Request(ctx context.Context, requestType string, data any) (json.RawMessage, error) {
	waiting := make(chan response, 1)
	client.lock.Lock()
	if client.err != nil || isClosed(client.done) {
		client.lock.Unlock()
		return nil, errors.New("the connection to OBS is closed")
	}
	client.nextId++
	id := strconv.Itoa(client.nextId)
	client.pending[id] = waiting
	client.lock.Unlock()

	request := map[string]any{"requestType": requestType, "requestId": id}
	if data != nil {
		request["requestData"] = data
	}
	if err := client.write(opRequest, request); err != nil {
		client.forget(id)
		return nil, fmt.Errorf("could not send %s to OBS: %w", requestType, err)
	}
	select {
	case answer := <-waiting:
		return answer.data, answer.err
	case <-ctx.Done():
		client.forget(id)
		return nil, fmt.Errorf("OBS did not answer %s in time", requestType)
	}
}

func (client *Client) forget(id string) {
	client.lock.Lock()
	delete(client.pending, id)
	client.lock.Unlock()
}

// Events returns the events OBS sends. It is closed when the connection ends.
func (client *Client) Events() <-chan Event {
	return client.events
}

// Done is closed when the connection ends.
func (client *Client) Done() <-chan struct{} {
	return client.done
}

// Err says why the connection ended, once Done is closed.
func (client *Client) Err() error {
	client.lock.Lock()
	defer client.lock.Unlock()
	return client.err
}

// Close ends the connection.
func (client *Client) Close() {
	client.writeLock.Lock()
	client.conn.WriteControl(
		websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
		time.Now().Add(time.Second),
	)
	client.writeLock.Unlock()
	client.conn.Close()
	<-client.done
}

func isClosed(channel chan struct{}) bool {
	select {
	case <-channel:
		return true
	default:
		return false
	}
}
