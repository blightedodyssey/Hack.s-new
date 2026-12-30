package service

import (
	"encoding/json"
	"fmt"
	"image/color"
	"net"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
)

// protocol goes up with every change to what goes over the connection. Status
// and Stop stay as they are, so that any version can end an older service.
const protocol = 1

// patience is how long one end waits for the other to take what it sends.
var patience = 10 * time.Second

// message is one line on the connection, in either direction. One field is set.
type message struct {
	// Asked of the service first, by a program that connects.
	Open   *Open `json:"open,omitempty"`
	Status bool  `json:"status,omitempty"`
	Stop   bool  `json:"stop,omitempty"`

	// From the program that shows a window.
	Key   *tea.Key `json:"key,omitempty"`
	Paste *string  `json:"paste,omitempty"`
	Mouse *mouse   `json:"mouse,omitempty"`
	Size  *size    `json:"size,omitempty"`
	Focus *bool    `json:"focus,omitempty"`
	Ran   *ran     `json:"ran,omitempty"`

	// From the service.
	OK      bool      `json:"ok,omitempty"`    // the window is there
	Retry   bool      `json:"retry,omitempty"` // this service is ending; ask the next one
	Frame   *frame    `json:"frame,omitempty"`
	Clip    *string   `json:"clip,omitempty"`
	Bell    bool      `json:"bell,omitempty"`
	Run     *run      `json:"run,omitempty"`
	Gone    *gone     `json:"gone,omitempty"` // nothing comes after it
	Windows *[]Status `json:"windows,omitempty"`
}

type size struct {
	W int `json:"w"`
	H int `json:"h"`
}

type mouse struct {
	Kind string    `json:"kind"` // click, release, wheel or motion
	At   tea.Mouse `json:"at"`
}

// run asks the program that shows a window to give its terminal to a command,
// such as a sign-in.
type run struct {
	ID   int      `json:"id"`
	Path string   `json:"path"`
	Args []string `json:"args"`
	Dir  string   `json:"dir"`
	Env  []string `json:"env"`
}

type ran struct {
	ID  int    `json:"id"`
	Err string `json:"err,omitempty"`
}

type gone struct {
	Why   string   `json:"why,omitempty"`  // why it is not shown here any more
	Left  bool     `json:"left,omitempty"` // the person left it, and it goes on
	Lines []string `json:"lines,omitempty"`
}

// frame is what a window looks like. It can be compared, so that the same one
// is not sent twice.
type frame struct {
	Content string `json:"content"`
	Title   string `json:"title,omitempty"`
	Alt     bool   `json:"alt,omitempty"`
	Focus   bool   `json:"focus,omitempty"`
	Mouse   int    `json:"mouse,omitempty"`
	Bg      rgb    `json:"bg,omitzero"`
	Fg      rgb    `json:"fg,omitzero"`
	Cursor  cursor `json:"cursor,omitzero"`
}

type rgb struct {
	Set     bool `json:"set"`
	R, G, B uint8
}

type cursor struct {
	Set   bool `json:"set"`
	X, Y  int
	Shape int
	Blink bool
	Color rgb
}

func toRGB(c color.Color) rgb {
	if c == nil {
		return rgb{}
	}
	x := color.RGBAModel.Convert(c).(color.RGBA)
	return rgb{true, x.R, x.G, x.B}
}

func (c rgb) color() color.Color {
	if !c.Set {
		return nil
	}
	return color.RGBA{c.R, c.G, c.B, 0xff}
}

func toFrame(v tea.View) frame {
	f := frame{
		Content: v.Content, Title: v.WindowTitle, Alt: v.AltScreen, Focus: v.ReportFocus,
		Mouse: int(v.MouseMode), Bg: toRGB(v.BackgroundColor), Fg: toRGB(v.ForegroundColor),
	}
	if c := v.Cursor; c != nil {
		f.Cursor = cursor{Set: true, X: c.X, Y: c.Y, Shape: int(c.Shape), Blink: c.Blink, Color: toRGB(c.Color)}
	}
	return f
}

func (f frame) view() tea.View {
	v := tea.NewView(f.Content)
	v.WindowTitle, v.AltScreen, v.ReportFocus = f.Title, f.Alt, f.Focus
	v.MouseMode = tea.MouseMode(f.Mouse)
	v.BackgroundColor, v.ForegroundColor = f.Bg.color(), f.Fg.color()
	if c := f.Cursor; c.Set {
		v.Cursor = &tea.Cursor{Position: tea.Position{X: c.X, Y: c.Y}, Shape: tea.CursorShape(c.Shape), Blink: c.Blink, Color: c.Color.color()}
	}
	return v
}

// line is one end of a connection.
type line struct {
	c   net.Conn
	in  *json.Decoder
	mu  sync.Mutex // for writing
	out *json.Encoder
}

func newLine(c net.Conn) *line {
	return &line{c: c, in: json.NewDecoder(c), out: json.NewEncoder(c)}
}

func (l *line) send(m message) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.c.SetWriteDeadline(time.Now().Add(patience))
	return l.out.Encode(m)
}

func (l *line) read() (m message, err error) {
	if err = l.in.Decode(&m); err != nil {
		return message{}, fmt.Errorf("the connection ended: %w", err)
	}
	return m, nil
}
