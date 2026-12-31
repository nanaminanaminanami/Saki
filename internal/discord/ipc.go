// Package discord shows what is playing as the user's Discord status. It talks
// to the Discord app on the same computer over its local socket, so it needs no
// login and sees nothing of the account.
package discord

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync"
	"time"
)

const (
	opHandshake uint32 = iota
	opFrame
	opClose
	opPing
	opPong
)

const (
	maxFrame    = 1 << 20
	ipcTimeout  = 3 * time.Second
	clientCount = 10
)

var errNotRunning = errors.New("Discord is not running")

// client is one connection to a running Discord.
type client struct {
	conn  net.Conn
	write sync.Mutex
	nonce int

	// rejected gets Discord's complaint about an activity it did not accept.
	rejected chan string
	// done is closed when the connection is gone.
	done chan struct{}
}

type message struct {
	Command string          `json:"cmd,omitempty"`
	Event   string          `json:"evt,omitempty"`
	Nonce   string          `json:"nonce,omitempty"`
	Args    any             `json:"args,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
}

type failure struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// connect finds a running Discord and introduces this program as appID.
func connect(dial func(index int) (net.Conn, error), appID string) (*client, error) {
	err := errNotRunning
	for index := 0; index < clientCount; index++ {
		conn, dialErr := dial(index)
		if dialErr != nil {
			continue
		}
		c := &client{conn: conn, rejected: make(chan string, 1), done: make(chan struct{})}
		if err = c.handshake(appID); err == nil {
			go c.read()
			return c, nil
		}
		_ = conn.Close()
	}
	return nil, err
}

func (c *client) handshake(appID string) error {
	_ = c.conn.SetDeadline(time.Now().Add(ipcTimeout))
	defer func() { _ = c.conn.SetDeadline(time.Time{}) }()
	if err := c.send(opHandshake, map[string]any{"v": 1, "client_id": appID}); err != nil {
		return err
	}
	op, data, err := readFrame(c.conn)
	if err != nil {
		return err
	}
	if op == opClose {
		var why failure
		_ = json.Unmarshal(data, &why)
		return fmt.Errorf("Discord refused: %s", why.Message)
	}
	return nil
}

func (c *client) send(op uint32, body any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	frame := make([]byte, 8, 8+len(data))
	binary.LittleEndian.PutUint32(frame, op)
	binary.LittleEndian.PutUint32(frame[4:], uint32(len(data)))
	c.write.Lock()
	defer c.write.Unlock()
	_, err = c.conn.Write(append(frame, data...))
	return err
}

func readFrame(from io.Reader) (uint32, []byte, error) {
	var head [8]byte
	if _, err := io.ReadFull(from, head[:]); err != nil {
		return 0, nil, err
	}
	size := binary.LittleEndian.Uint32(head[4:])
	if size > maxFrame {
		return 0, nil, fmt.Errorf("Discord sent a frame of %d bytes", size)
	}
	data := make([]byte, size)
	_, err := io.ReadFull(from, data)
	return binary.LittleEndian.Uint32(head[:4]), data, err
}

func (c *client) read() {
	defer close(c.done)
	defer c.conn.Close()
	for {
		op, data, err := readFrame(c.conn)
		if err != nil {
			return
		}
		switch op {
		case opClose:
			return
		case opPing:
			_ = c.send(opPong, json.RawMessage(data))
		case opFrame:
			var got message
			if json.Unmarshal(data, &got) == nil && got.Event == "ERROR" {
				var why failure
				_ = json.Unmarshal(got.Data, &why)
				select {
				case c.rejected <- why.Message:
				default:
				}
			}
		}
	}
}

// show sets the status; nil takes it away.
func (c *client) show(activity *activity) error {
	c.nonce++
	args := map[string]any{"pid": os.Getpid()}
	if activity != nil {
		args["activity"] = activity
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(ipcTimeout))
	return c.send(opFrame, message{Command: "SET_ACTIVITY", Nonce: strconv.Itoa(c.nonce), Args: args})
}

func (c *client) close() { _ = c.conn.Close() }

func (c *client) gone() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}
