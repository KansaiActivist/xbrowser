package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"
)

const (
	opHandshake = 0
	opFrame     = 1
	opClose     = 2
	opPing      = 3
	opPong      = 4

	maxFrame    = 1 << 20
	ioTimeout   = 5 * time.Second
	maxFieldLen = 128
)

type timestamps struct {
	Start int64 `json:"start,omitempty"`
}

type assets struct {
	LargeImage string `json:"large_image,omitempty"`
	LargeText  string `json:"large_text,omitempty"`
}

type activity struct {
	Details    string      `json:"details,omitempty"`
	State      string      `json:"state,omitempty"`
	Timestamps *timestamps `json:"timestamps,omitempty"`
	Assets     *assets     `json:"assets,omitempty"`
}

type rpcClient struct {
	conn  io.ReadWriteCloser
	nonce int
}

type response struct {
	Cmd   string          `json:"cmd"`
	Evt   string          `json:"evt"`
	Nonce string          `json:"nonce"`
	Data  json.RawMessage `json:"data"`
}

func writeFrame(w io.Writer, op uint32, payload []byte) error {
	buf := make([]byte, 8+len(payload))
	binary.LittleEndian.PutUint32(buf[0:4], op)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(payload)))
	copy(buf[8:], payload)
	_, err := w.Write(buf)
	return err
}

func readFrame(r io.Reader) (uint32, []byte, error) {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	op := binary.LittleEndian.Uint32(head[0:4])
	n := binary.LittleEndian.Uint32(head[4:8])
	if n > maxFrame {
		return 0, nil, errors.New("frame too large")
	}
	data := make([]byte, n)
	if _, err := io.ReadFull(r, data); err != nil {
		return 0, nil, err
	}
	return op, data, nil
}

func withTimeout(c *rpcClient, fn func() error) error {
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		return err
	case <-time.After(ioTimeout):
		if cc, ok := c.conn.(interface{ cancelIO() }); ok {
			cc.cancelIO()
		}
		c.conn.Close()
		return errors.New("timeout")
	}
}

func (c *rpcClient) readResponse() (response, uint32, error) {
	for {
		op, data, err := readFrame(c.conn)
		if err != nil {
			return response{}, 0, err
		}
		switch op {
		case opPing:
			if err := writeFrame(c.conn, opPong, data); err != nil {
				return response{}, 0, err
			}
			continue
		case opClose:
			return response{}, op, fmt.Errorf("discord closed the connection: %s", string(data))
		}
		var r response
		if err := json.Unmarshal(data, &r); err != nil {
			return response{}, op, err
		}
		return r, op, nil
	}
}

func (c *rpcClient) handshake(clientID string) error {
	return withTimeout(c, func() error {
		payload, _ := json.Marshal(map[string]any{"v": 1, "client_id": clientID})
		if err := writeFrame(c.conn, opHandshake, payload); err != nil {
			return err
		}
		r, _, err := c.readResponse()
		if err != nil {
			return err
		}
		if r.Evt != "READY" {
			return fmt.Errorf("unexpected handshake reply: %s %s", r.Cmd, r.Evt)
		}
		return nil
	})
}

func (c *rpcClient) setActivity(pid int, a *activity) error {
	return withTimeout(c, func() error {
		c.nonce++
		nonce := strconv.Itoa(c.nonce)
		args := map[string]any{"pid": pid, "activity": a}
		payload, err := json.Marshal(map[string]any{"cmd": "SET_ACTIVITY", "args": args, "nonce": nonce})
		if err != nil {
			return err
		}
		if err := writeFrame(c.conn, opFrame, payload); err != nil {
			return err
		}
		var r response
		for {
			var err error
			r, _, err = c.readResponse()
			if err != nil {
				return err
			}
			if r.Nonce == nonce {
				break
			}
		}
		if r.Evt == "ERROR" {
			return fmt.Errorf("discord rejected the activity: %s", string(r.Data))
		}
		return nil
	})
}

func (c *rpcClient) close() {
	if c.conn != nil {
		c.conn.Close()
	}
}

func clip(s string) string {
	r := []rune(s)
	n := 0
	for i, ch := range r {
		w := 1
		if ch > 0xFFFF {
			w = 2
		}
		if n+w > maxFieldLen-1 {
			if n+w == maxFieldLen && i == len(r)-1 {
				return s
			}
			// Drop back if needed so the trailing ellipsis fits within maxFieldLen UTF-16 code units.
			return string(r[:i]) + "…"
		}
		n += w
	}
	return s
}
