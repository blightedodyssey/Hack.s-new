package claude

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/fake/faketest"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

var echo = provider.Tool{Name: "echo", About: "Says it again", Schema: json.RawMessage(`{"type":"object"}`)}

// The agent uses a tool of Border-line's own, and gets what Border-line answers,
// once. The person is not asked for it.
func TestOwnTool(t *testing.T) {
	r := open(t, provider.Options{Tools: []provider.Tool{echo}})
	faketest.Next[provider.Ready](t, r)
	for _, ok := range []bool{true, false} {
		if err := r.Send(`call echo {"text":"hello"}`, ""); err != nil {
			t.Fatal(err)
		}
		c := faketest.Next[provider.Call](t, r)
		if c.Tool != "echo" || !strings.Contains(string(c.Args), "hello") {
			t.Fatalf("%+v", c)
		}
		if err := r.Result(c.ID, "said twice", ok); err != nil {
			t.Fatal(err)
		}
		if err := r.Result(c.ID, "again", ok); !errors.Is(err, provider.ErrStale) {
			t.Errorf("a second result gives %v", err)
		}
		if done := faketest.Next[provider.ToolDone](t, r); done.OK != ok || !strings.Contains(done.Output, "said twice") {
			t.Errorf("%+v", done)
		}
		if said := faketest.Next[provider.TextDone](t, r).Text; said != "Border-line said: said twice" {
			t.Error(said)
		}
		faketest.Next[provider.TurnEnded](t, r)
	}
}

// A stop takes back a use that was not answered.
func TestStopTakesOwnToolBack(t *testing.T) {
	r := open(t, provider.Options{Tools: []provider.Tool{echo}})
	faketest.Next[provider.Ready](t, r)
	if err := r.Send("call echo {}", ""); err != nil {
		t.Fatal(err)
	}
	c := faketest.Next[provider.Call](t, r)
	if err := r.Interrupt(); err != nil {
		t.Fatal(err)
	}
	if gone := faketest.Next[provider.Closed](t, r); gone.ID != c.ID {
		t.Errorf("%+v, want %s", gone, c.ID)
	}
	if err := r.Result(c.ID, "late", true); !errors.Is(err, provider.ErrStale) {
		t.Errorf("a late result gives %v", err)
	}
}

// Without tools nothing is offered.
func TestNoOwnTools(t *testing.T) {
	r := open(t, provider.Options{})
	faketest.Next[provider.Ready](t, r)
	if err := r.Send("call echo {}", ""); err != nil {
		t.Fatal(err)
	}
	if said := faketest.Next[provider.TextDone](t, r).Text; said != "Border-line said: there is no such tool" {
		t.Error(said)
	}
}

var _ provider.Caller = (*Session)(nil)
