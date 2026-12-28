// Package feed offers what the tiles of a window do to the panel in the
// desktop's bar. It can only be read: whatever a reader sends, no agent and no
// tile hears of it. Border-line works the same when nobody reads.
//
// Each window has a socket of its own in $XDG_RUNTIME_DIR/borderline/sources.
// Any program that speaks this language can put one there, and the panel's
// service finds it by itself. The language is that of the service,
// borderline.ipc.v1: one JSON object on each line. A reader says hello, and
// then asks for the state once (get_snapshot) or for the state now and after
// every change (watch).
package feed

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/blightedodyssey/hack.s/internal/sock"
)

// Card is what one tile does.
type Card struct {
	ID      string `json:"id"` // unique in this window
	Project string `json:"project_id"`
	Agent   string `json:"agent_name"`
	State   string `json:"state"`
	Summary string `json:"summary"` // the reason, in the app's words
	// Approval is on when the agent itself asked for permission. A tile that
	// waits for something else is only blocked.
	Approval bool `json:"trusted_structured_approval"`
}

// What a tile can do, in the words of the panel's service.
const (
	Idle    = "idle"
	Working = "working"
	Blocked = "blocked" // it waits for the person
	Done    = "done"
	Unknown = "unknown"
)

const (
	protocol   = "borderline.ipc.v1"
	maxRequest = 1 << 10 // bytes; a request has two short words
	maxReaders = 16
	// breath is the shortest time between two states for one reader. An agent
	// that changes its mind a thousand times a second must not keep the bar busy.
	breath = 100 * time.Millisecond
)

type (
	request struct {
		Protocol string `json:"protocol"`
		Kind     string `json:"kind"`
	}
	hello struct {
		request
		ReadOnly bool `json:"read_only"`
	}
	refusal struct {
		request
		Error string `json:"error"`
	}
	snapshot struct {
		request
		Epoch uint64 `json:"epoch"`
		Stale bool   `json:"stale"`
		Items []Card `json:"items"`
	}
)

// Feed is the socket of one window.
type Feed struct {
	socket *sock.Socket

	mu      sync.Mutex
	cards   []Card
	epoch   uint64
	changed chan struct{} // closed at the next change
	closed  bool
}

// Open makes the socket of a window. The id is that of its session.
func Open(id string) (*Feed, error) {
	f := &Feed{changed: make(chan struct{})}
	var err error
	if f.socket, err = sock.Open("sources", id, maxReaders, f.serve); err != nil {
		return nil, err
	}
	return f, nil
}

// Show says what the tiles do now. It never waits for a reader.
func (f *Feed) Show(cards []Card) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || slices.Equal(cards, f.cards) {
		return
	}
	f.cards = slices.Clone(cards)
	f.epoch++
	close(f.changed)
	f.changed = make(chan struct{})
}

// Close takes the socket away and hangs up on every reader.
func (f *Feed) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	f.socket.Close()
}

func (f *Feed) now() (snapshot, <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	items := f.cards
	if items == nil {
		items = []Card{} // a reader expects a list
	}
	return snapshot{request: request{protocol, "queue_snapshot"}, Epoch: f.epoch, Items: items}, f.changed
}

func (f *Feed) serve(s *sock.Socket, c net.Conn) {
	r := bufio.NewReaderSize(c, maxRequest)
	for asked := 0; ; asked++ {
		_ = c.SetReadDeadline(time.Now().Add(sock.Patience))
		kind, err := read(r)
		if err == nil && asked == 0 && kind != "hello" {
			err = errors.New("say hello first")
		}
		if err != nil {
			_ = write(c, refusal{request{protocol, "error"}, err.Error()})
			return
		}
		if asked > 2 { // Whoever asks again and again gets it slowly.
			time.Sleep(breath)
		}
		switch kind {
		case "hello":
			err = write(c, hello{request{protocol, "hello_ack"}, true})
		case "get_snapshot":
			now, _ := f.now()
			err = write(c, now)
		case "watch":
			f.watch(s, c, r)
			return
		}
		if err != nil {
			return
		}
	}
}

// watch sends the state now and after every change, until the reader hangs up.
// Meanwhile it can ask for the state, which shows that the window still answers.
func (f *Feed) watch(s *sock.Socket, c net.Conn, r *bufio.Reader) {
	_ = c.SetReadDeadline(time.Time{})
	asked, gone, over := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer close(over)
	s.Go(func() {
		defer close(gone)
		for {
			if kind, err := read(r); err != nil || kind != "get_snapshot" {
				return
			}
			select {
			case asked <- struct{}{}:
			case <-over:
				return
			}
		}
	})
	for {
		now, changed := f.now()
		if write(c, now) != nil {
			return
		}
		time.Sleep(breath)
		select {
		case <-changed:
		case <-asked:
		case <-gone:
			return
		}
	}
}

// read returns what a reader asks for.
func read(r *bufio.Reader) (string, error) {
	line, err := r.ReadSlice('\n')
	if err != nil {
		return "", err
	}
	var q request
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if err := d.Decode(&q); err != nil || d.More() {
		return "", errors.New("that is not a request")
	}
	switch {
	case q.Protocol != protocol:
		return "", errors.New("only " + protocol + " is spoken here")
	case !slices.Contains([]string{"hello", "get_snapshot", "watch"}, q.Kind):
		return "", errors.New("this can only be read, not " + fmt.Sprintf("%.40q", q.Kind))
	}
	return q.Kind, nil
}

func write(c net.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_ = c.SetWriteDeadline(time.Now().Add(sock.Patience))
	_, err = c.Write(append(b, '\n'))
	return err
}
