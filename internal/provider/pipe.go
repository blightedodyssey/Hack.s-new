package provider

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/blightedodyssey/hack.s/internal/procs"
	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// maxMessage bounds one message from a tool. Real ones are far smaller; the
// limit keeps a broken tool from using up the memory.
const maxMessage = 64 << 20

const (
	// leftover is how long to keep reading after the tool itself has ended,
	// and how long it may take to end after it has closed its output.
	leftover = 500 * time.Millisecond
	// grace is how long the tool may take to end after it was told to.
	grace = 1500 * time.Millisecond
)

// unreadable is what the person hears of a message that got lost.
const unreadable = "Border-line could not read a message of this tool. If it seems to wait for something, press Esc and ask again."

// Pipe is an official tool that talks in lines of JSON.
type Pipe struct {
	cmd  *exec.Cmd
	tool *procs.Tool
	in   io.WriteCloser
	done chan struct{}
	once sync.Once

	out, errOut *os.File

	wmu     sync.Mutex
	more    *sync.Cond // there is something to write, or nothing will come any more
	waiting [][]byte   // messages that are not written yet
	shut    bool       // the tool takes no more messages

	lost atomic.Int64 // messages that could not be read

	emu    sync.Mutex
	stderr []byte

	events  chan Event
	quit    chan struct{}
	evmu    sync.Mutex
	sending sync.WaitGroup
	ended   bool
}

// StartPipe runs a tool. Nothing it says is read until Listen is called, so an
// adapter can store the pipe before the first message arrives.
func StartPipe(o Options, args []string) (*Pipe, error) {
	return StartPipeWith(o, args, (*procs.Tool).Start)
}

// StartPipeWith is StartPipe with a way of its own to start the tool.
func StartPipeWith(o Options, args []string, start func(*procs.Tool) error) (*Pipe, error) {
	cmd := exec.Command(o.Command, args...)
	cmd.Dir, cmd.Env = o.Dir, o.Env
	tool := procs.Mark(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	// Plain pipes, so the end of the tool is noticed even while a helper it
	// left running still holds the other end.
	out, outW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	errOut, errW, err := os.Pipe()
	if err != nil {
		out.Close()
		outW.Close()
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = outW, errW
	err = start(tool)
	outW.Close()
	errW.Close()
	if err != nil {
		out.Close()
		errOut.Close()
		return nil, err
	}
	p := &Pipe{
		cmd: cmd, tool: tool, in: in, out: out, errOut: errOut,
		done: make(chan struct{}), events: make(chan Event, 256), quit: make(chan struct{}),
	}
	p.more = sync.NewCond(&p.wmu)
	return p, nil
}

// Listen calls line for each message, in order, from one goroutine. When the
// tool ends, last is called and the events are closed. It must be called once,
// right after StartPipe.
func (p *Pipe) Listen(line func(json.RawMessage), last func(err string)) {
	cmd, out, errOut := p.cmd, p.out, p.errOut
	errDone := make(chan struct{})
	go func() {
		defer close(errDone)
		buf := make([]byte, 4096)
		for {
			n, err := errOut.Read(buf)
			p.emu.Lock()
			p.stderr = append(p.stderr, buf[:n]...)
			if k := len(p.stderr) - 8192; k > 0 {
				p.stderr = append([]byte(nil), p.stderr[k:]...)
			}
			p.emu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	wrote := make(chan error, 1)
	go func() {
		if p.deliver() == nil || p.endsBy(leftover) {
			wrote <- nil
			return
		}
		// It would never hear of an answer or a stop.
		p.tool.Stop(syscall.SIGTERM, p.done, grace)
		wrote <- errors.New("it closed its input but went on running, so it was stopped")
	}()
	read := make(chan error, 1)
	go func() {
		err := readLines(out, line, func() { p.lost.Add(1); p.Emit(Notice{Text: unreadable}) })
		if err == nil && !p.endsBy(leftover) {
			err = errors.New("it closed its connection but went on running, so it was stopped")
		}
		if err != nil {
			// Without its messages a request for approval could be missed.
			p.tool.Stop(syscall.SIGTERM, p.done, grace)
		}
		read <- err
	}()
	go func() {
		werr := cmd.Wait()
		close(p.done)
		p.hangUp()
		// What the tool started ends with it, also when nobody closed it.
		p.tool.Stop(syscall.SIGTERM, nil, 0)
		// The last messages are usually still in the pipe.
		cut := time.AfterFunc(leftover, func() { out.Close(); errOut.Close() })
		rerr := cmp.Or(<-wrote, <-read)
		<-errDone
		cut.Stop()
		out.Close()
		errOut.Close()
		var said []string
		if rerr != nil {
			said = append(said, rerr.Error())
		}
		if own := p.ErrText(); own != "" && (rerr != nil || werr != nil) {
			said = append(said, own)
		} else if rerr == nil && werr != nil {
			said = append(said, werr.Error())
		}
		last(strings.Join(said, "\n"))
		p.evmu.Lock()
		p.ended = true
		p.evmu.Unlock()
		p.sending.Wait()
		close(p.events)
	}()
}

// endsBy waits for the tool to end, but not longer than d.
func (p *Pipe) endsBy(d time.Duration) bool {
	select {
	case <-p.done:
		return true
	case <-time.After(d):
		return false
	}
}

// readLines calls line for each message, and lost for one it can't read.
func readLines(r io.Reader, line func(json.RawMessage), lost func()) error {
	br := bufio.NewReaderSize(r, 256*1024)
	var buf []byte
	for {
		part, err := br.ReadSlice('\n')
		buf = append(buf, part...)
		if errors.Is(err, bufio.ErrBufferFull) {
			if len(buf) > maxMessage {
				return errors.New("the tool sent a message that is too large")
			}
			continue
		}
		if ok := messages(buf, line); !ok && err == nil { // the last one may be cut off
			lost()
		}
		buf = buf[:0]
		if err != nil {
			return nil
		}
	}
}

// messages reads what a line holds. That can be more than one message: a hook
// or a library of the tool may print something and not end its line. Text
// without a message is skipped. It is false if there is one it can't read.
func messages(text []byte, line func(json.RawMessage)) bool {
	at := bytes.Index(text, []byte(`{"`))
	if at < 0 {
		return true
	}
	d := json.NewDecoder(bytes.NewReader(text[at:]))
	for {
		var m json.RawMessage
		if err := d.Decode(&m); err != nil {
			return err == io.EOF
		}
		line(m)
	}
}

// Emit hands an event to the window. It gives up when the session is closed,
// so a tool can always be stopped. After the tool has ended it does nothing.
func (p *Pipe) Emit(e Event) {
	p.evmu.Lock()
	if p.ended {
		p.evmu.Unlock()
		return
	}
	p.sending.Add(1)
	p.evmu.Unlock()
	defer p.sending.Done()
	select {
	case p.events <- e:
	case <-p.quit:
	}
}

// Events is the stream of events.
func (p *Pipe) Events() <-chan Event { return p.events }

// Write sends one message to the tool. It never waits, so the function that
// Listen calls may use it: a tool may not read before its own output is read.
// When a message can't be delivered, the tool is ended.
func (p *Pipe) Write(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	p.wmu.Lock()
	defer p.wmu.Unlock()
	if p.shut {
		return ErrGone
	}
	p.waiting = append(p.waiting, append(b, '\n'))
	p.more.Signal()
	return nil
}

// deliver writes the messages to the tool in order. After the last one it
// closes the tool's input.
func (p *Pipe) deliver() error {
	defer p.in.Close()
	defer p.hangUp()
	for {
		p.wmu.Lock()
		for len(p.waiting) == 0 && !p.shut {
			p.more.Wait()
		}
		out := p.waiting
		p.waiting = nil
		p.wmu.Unlock()
		if len(out) == 0 {
			return nil
		}
		for _, b := range out {
			if _, err := p.in.Write(b); err != nil {
				return err
			}
		}
	}
}

// hangUp takes no more messages for the tool.
func (p *Pipe) hangUp() {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	p.shut = true
	p.more.Signal()
}

// Lost is how many messages of the tool could not be read. Each can have been the
// end of a turn.
func (p *Pipe) Lost() int64 { return p.lost.Load() }

// Helpers returns the numbers of the programs that the tool has started and
// that still run.
func (p *Pipe) Helpers() []int { return p.tool.Helpers() }

// ErrText is the end of what the tool wrote to its error output, made short.
func (p *Pipe) ErrText() string {
	p.emu.Lock()
	defer p.emu.Unlock()
	lines := strings.Split(strings.TrimSpace(textsafe.Clean(string(p.stderr))), "\n")
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// Close ends the tool: first by closing its input, which is how these tools
// are told to finish, then harder.
func (p *Pipe) Close() {
	p.once.Do(func() {
		close(p.quit)
		p.hangUp()
		p.endsBy(700 * time.Millisecond)
		p.tool.Stop(syscall.SIGTERM, p.done, grace)
	})
	p.endsBy(time.Second)
}

// ChildMark lets a peer forward the same cleanup mark to local helpers
// even if it builds their environment from scratch.
func (p *Pipe) ChildMark() (string, string) {
	for i := len(p.cmd.Env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(p.cmd.Env[i], procs.Variable+"="); ok {
			return procs.Variable, v
		}
	}
	return procs.Variable, ""
}

// Stop ends a failed peer while keeping the final events readable.
func (p *Pipe) Stop() {
	p.hangUp()
	if !p.endsBy(700 * time.Millisecond) {
		p.tool.Stop(syscall.SIGTERM, p.done, grace)
	}
}
