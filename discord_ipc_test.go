package main

import (
	"encoding/json"
	"net"
	"testing"
)

func TestHandshakeAndActivity(t *testing.T) {
	srv, cli := net.Pipe()
	go func() {
		op, data, _ := readFrame(srv)
		var hs map[string]any
		json.Unmarshal(data, &hs)
		if op != opHandshake || hs["client_id"] != "123" || hs["v"].(float64) != 1 {
			t.Errorf("bad handshake %d %s", op, data)
		}
		writeFrame(srv, opFrame, []byte(`{"cmd":"DISPATCH","evt":"READY","data":{}}`))
		op, data, _ = readFrame(srv)
		if op != opFrame {
			t.Errorf("expected frame, got %d", op)
		}
		var req struct {
			Cmd   string
			Nonce string
			Args  struct {
				Pid      int
				Activity activity
			}
		}
		json.Unmarshal(data, &req)
		if req.Cmd != "SET_ACTIVITY" || req.Args.Pid != 42 || req.Args.Activity.State != "s" || req.Args.Activity.Timestamps.Start != 7 {
			t.Errorf("bad activity %s", data)
		}
		writeFrame(srv, opPing, []byte(`{}`))
		if pop, _, _ := readFrame(srv); pop != opPong {
			t.Errorf("expected pong, got %d", pop)
		}
		writeFrame(srv, opFrame, []byte(`{"cmd":"DISPATCH","evt":"ACTIVITY_JOIN","nonce":"other"}`))
		writeFrame(srv, opFrame, []byte(`{"cmd":"SET_ACTIVITY","evt":null,"nonce":"`+req.Nonce+`"}`))
	}()
	c := &rpcClient{conn: cli}
	if err := c.handshake("123"); err != nil {
		t.Fatal(err)
	}
	if err := c.setActivity(42, &activity{State: "s", Timestamps: &timestamps{Start: 7}}); err != nil {
		t.Fatal(err)
	}
}

func TestErrorAndClip(t *testing.T) {
	srv, cli := net.Pipe()
	go func() {
		readFrame(srv)
		writeFrame(srv, opFrame, []byte(`{"cmd":"DISPATCH","evt":"ERROR","data":{"code":4000}}`))
	}()
	c := &rpcClient{conn: cli}
	if err := c.handshake("1"); err == nil {
		t.Fatal("expected error")
	}
	long := make([]rune, 300)
	for i := range long {
		long[i] = 'あ'
	}
	if n := len([]rune(clip(string(long)))); n != maxFieldLen {
		t.Fatalf("clip %d", n)
	}
}

func TestFrameLimit(t *testing.T) {
	srv, cli := net.Pipe()
	go srv.Write([]byte{1, 0, 0, 0, 0xff, 0xff, 0xff, 0x7f})
	if _, _, err := readFrame(cli); err == nil {
		t.Fatal("expected size error")
	}
}
