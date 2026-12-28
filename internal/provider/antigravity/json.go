package antigravity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// document is a settings file whose text stays as the person wrote it, except
// for the entries that come and go.
type document struct {
	text    []byte
	top     object
	servers *object // the value of "mcpServers", or nil
}

// object is a JSON object at a place in the text.
type object struct {
	open, close int // of its braces
	list        []member
}

type member struct {
	name       string
	key        int // where its name begins
	start, end int // of its value
	value      json.RawMessage
}

func parse(text []byte) (*document, error) {
	d := &document{text: text}
	var err error
	if d.top, err = d.object(0, len(text)); err != nil {
		return nil, err
	}
	for _, m := range d.top.list {
		if m.name != "mcpServers" {
			continue
		}
		o, err := d.object(m.start, m.end)
		if err != nil {
			return nil, fmt.Errorf("mcpServers: %w", err)
		}
		d.servers = &o
	}
	return d, nil
}

// object reads the object that fills the text from one place to another.
func (d *document) object(from, to int) (object, error) {
	part := d.text[from:to]
	dec := json.NewDecoder(bytes.NewReader(part))
	at := func() int { return from + int(dec.InputOffset()) }
	if t, err := dec.Token(); err != nil {
		return object{}, err
	} else if t != json.Delim('{') {
		return object{}, errors.New("this is not an object")
	}
	o := object{open: at() - 1}
	seen := map[string]bool{}
	for dec.More() {
		before := at()
		t, err := dec.Token()
		if err != nil {
			return object{}, err
		}
		m := member{name: t.(string)}
		quote := bytes.IndexByte(d.text[before:to], '"')
		if err := dec.Decode(&m.value); err != nil {
			return object{}, err
		}
		m.end = at()
		m.key, m.start = before+quote, m.end-len(m.value)
		if quote < 0 || !bytes.Equal(d.text[m.start:m.end], m.value) {
			return object{}, errors.New("this can't be read exactly")
		}
		if seen[m.name] {
			return object{}, fmt.Errorf("%q is there twice", m.name)
		}
		seen[m.name] = true
		o.list = append(o.list, m)
	}
	if _, err := dec.Token(); err != nil {
		return object{}, err
	}
	o.close = at() - 1
	if len(bytes.TrimSpace(d.text[o.close+1:to])) > 0 {
		return object{}, errors.New("there is something after its end")
	}
	return o, nil
}

func (d *document) find(name string) (member, bool) {
	if d.servers != nil {
		for _, m := range d.servers.list {
			if m.name == name {
				return m, true
			}
		}
	}
	return member{}, false
}

// cut is the text without a server.
func (d *document) cut(name string) []byte {
	o := d.servers
	for i, m := range o.list {
		if m.name != name {
			continue
		}
		switch {
		case len(o.list) == 1:
			return splice(d.text, o.open+1, o.close, "")
		case i == 0:
			return splice(d.text, m.key, o.list[1].key, "")
		}
		return splice(d.text, o.list[i-1].end, m.end, "")
	}
	return d.text
}

// put is the text with one more server.
func (d *document) put(name string, value json.RawMessage) []byte {
	if d.servers == nil {
		inner := "{\n" + strings.Repeat(" ", 4) + pair(name, value, "    ") + "\n  }"
		return d.insert(d.top, `"mcpServers": `+inner, "  ")
	}
	return d.insert(*d.servers, pair(name, value, d.indent(*d.servers, "    ")), "    ")
}

func pair(name string, value json.RawMessage, indent string) string {
	var b bytes.Buffer
	if json.Indent(&b, value, indent, "  ") != nil {
		return fmt.Sprintf("%q: %s", name, value)
	}
	return fmt.Sprintf("%q: %s", name, b.String())
}

// insert puts a member at the end of an object.
func (d *document) insert(o object, text, usual string) []byte {
	if len(o.list) > 0 {
		last := o.list[len(o.list)-1].end
		return splice(d.text, last, last, ",\n"+d.indent(o, usual)+text)
	}
	return splice(d.text, o.open+1, o.close, "\n"+usual+text+"\n"+usual[2:])
}

// indent is what stands before the members of an object.
func (d *document) indent(o object, usual string) string {
	if len(o.list) == 0 {
		return usual
	}
	key := o.list[len(o.list)-1].key
	line := d.text[bytes.LastIndexByte(d.text[:key], '\n')+1 : key]
	if len(bytes.TrimSpace(line)) > 0 {
		return usual
	}
	return string(line)
}

func splice(text []byte, from, to int, with string) []byte {
	return []byte(string(text[:from]) + with + string(text[to:]))
}
