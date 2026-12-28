// Package door lets the desktop go to a tile of a window, and nothing else.
//
// It is apart from package feed on purpose. Reading what the tiles do is always
// fine, and this is the one place where something from outside does something.
// There is no word here for answering an agent, giving it work, starting or
// stopping one, and none for typing. A new word needs a decision of the person.
//
// Each window has a socket of its own in $XDG_RUNTIME_DIR/borderline/doors,
// with the same name as the one that says what its tiles do. The language is
// borderline.door.v1: one JSON object on each line, and one answer to each.
//
//	look                where the window is, and which tile has the keyboard
//	show, with a tile   go to that tile, as a click on it does
package door

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/blightedodyssey/hack.s/internal/sock"
)

const (
	protocol   = "borderline.door.v1"
	maxRequest = 1 << 10 // bytes
	maxCallers = 4

	// breath slows down somebody who asks again and again.
	breath = 100 * time.Millisecond
)

// limit is the longest time until an answer. A window can be away for long, for
// example while somebody signs in to a tool in it.
var limit = 2 * sock.Patience

// Why a window does not go to a tile.
const (
	Gone = "gone" // there is no such tile, or its tool was started again
	Busy = "busy" // the person is typing here or has a box open, or the window does something else
)

// Here is where a window and its keyboard are.
type Here struct {
	Tile   string // "" when what is typed goes to every agent
	Window string // the desktop's name for the window, or "" when nobody knows
	Busy   bool   // it would not go to another tile now
}

// Request is something that the window is asked. It has to answer.
type Request struct {
	Show string    // the tile to go to, or "" to only look
	At   time.Time // when it was asked

	answer chan reply
}

// Late reports whether it is too late to go anywhere. Whoever asked can have
// given up by now, and the person can be somewhere else.
func (r Request) Late(now time.Time) bool { return now.Sub(r.At) > sock.Patience }

type reply struct {
	Protocol string `json:"protocol"`
	Kind     string `json:"kind"`
	Tile     string `json:"tile,omitempty"`
	Window   string `json:"window,omitempty"`
	Busy     bool   `json:"busy,omitempty"`
	Why      string `json:"why,omitempty"`
}

// Is answers where the window is now.
func (r Request) Is(h Here) { r.answer <- reply{protocol, "here", h.Tile, h.Window, h.Busy, ""} }

// Not answers why the window does not go there.
func (r Request) Not(why string) { r.answer <- reply{Protocol: protocol, Kind: "no", Why: why} }

// Door is the socket of one window.
type Door struct {
	socket *sock.Socket
	asked  chan Request
}

// Open makes the door of a window. The id is that of its session.
func Open(id string) (*Door, error) {
	d := &Door{asked: make(chan Request)}
	var err error
	if d.socket, err = sock.Open("doors", id, maxCallers, d.serve); err != nil {
		return nil, err
	}
	return d, nil
}

// Next waits for the next request. There is none after Close.
func (d *Door) Next() (Request, bool) {
	select {
	case r := <-d.asked:
		return r, true
	case <-d.socket.Done():
		return Request{}, false
	}
}

// Close takes the socket away and hangs up on everybody.
func (d *Door) Close() { d.socket.Close() }

func (d *Door) serve(s *sock.Socket, c net.Conn) {
	r := bufio.NewReaderSize(c, maxRequest)
	for asked := 0; ; asked++ {
		_ = c.SetReadDeadline(time.Now().Add(sock.Patience))
		line, err := r.ReadSlice('\n')
		if err != nil {
			return
		}
		tile, err := read(line)
		if err != nil {
			_ = write(c, reply{Protocol: protocol, Kind: "no", Why: err.Error()})
			return
		}
		if asked > 2 {
			time.Sleep(breath)
		}
		q := Request{Show: tile, At: time.Now(), answer: make(chan reply, 1)}
		a, ask, over := reply{Protocol: protocol, Kind: "no", Why: Busy}, d.asked, time.After(limit)
	wait:
		for {
			select {
			case ask <- q:
				ask = nil // It was heard, and now the answer is due.
			case a = <-q.answer:
				break wait
			case <-over:
				break wait
			case <-s.Done():
				return
			}
		}
		if write(c, a) != nil {
			return
		}
	}
}

// read returns the tile that somebody wants to go to, or "" to only look.
func read(line []byte) (string, error) {
	var q struct {
		Protocol string  `json:"protocol"`
		Kind     string  `json:"kind"`
		Tile     *string `json:"tile"`
	}
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(&struct{}{}) != io.EOF {
		return "", errors.New("that is not a request")
	}
	switch {
	case q.Protocol != protocol:
		return "", errors.New("only " + protocol + " is spoken here")
	case q.Kind == "look" && q.Tile == nil:
		return "", nil
	case q.Kind == "show" && q.Tile != nil && *q.Tile != "":
		return *q.Tile, nil
	}
	return "", fmt.Errorf("this door only knows look, and show with a tile, not %.40q", q.Kind)
}

func write(c net.Conn, a reply) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_ = c.SetWriteDeadline(time.Now().Add(sock.Patience))
	_, err = c.Write(append(b, '\n'))
	return err
}
