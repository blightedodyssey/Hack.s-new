package ui

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/blightedodyssey/hack.s/internal/agents"
	"github.com/blightedodyssey/hack.s/internal/config"
	"github.com/blightedodyssey/hack.s/internal/crew"
	"github.com/blightedodyssey/hack.s/internal/provider"
)

// A model that the tool took is kept for the next windows, by tool. One that it
// refused is not.
func TestAChosenModelIsKept(t *testing.T) {
	b := window(t, 120, 40, 1)
	b.event(0, provider.Ready{Model: "opus", Models: []provider.Model{{ID: "opus", Name: "Opus"}, {ID: "tiny", Name: "Tiny"}}})
	p := b.panes[0]
	saved := func() map[string]string {
		t.Helper()
		var c config.Choices
		if data, err := os.ReadFile(config.ChoicesPath()); err == nil {
			if err := json.Unmarshal(data, &c); err != nil {
				t.Fatal(err)
			}
		}
		return c.Models
	}
	b.keys("ctrl+]")
	b.write("m2")
	b.keys("enter")
	b.event(0, provider.ModelChanged{Model: "opus", Answer: true, For: "tiny", Refused: "no such model"})
	if got := saved(); len(got) != 0 {
		t.Errorf("a refused model is kept: %v", got)
	}
	b.keys("ctrl+]")
	b.write("m2")
	b.keys("enter")
	b.event(0, provider.ModelChanged{Model: "tiny", Answer: true, For: "tiny"})
	if got := saved(); got[p.Key] != "tiny" || len(got) != 1 {
		t.Errorf("kept %v", got)
	}
}

// The model that a helper's task proposes counts for that helper only. It is not
// kept for the next windows, and the lead keeps its own. After a restart the
// helper has it again. What the person chooses is still kept.
func TestAHelpersModelIsNotKept(t *testing.T) {
	l := leader(t)
	ag, _ := agents.Find("claude")
	ag.Start = l.opt.Agents[0].Start
	l.opt.Helpers = []agents.Agent{ag}
	l.says("write tests")
	l.event(0, provider.Call{ID: "c1", Tool: startThreads, Args: json.RawMessage(`{"threads":[{"title":"tests","task":"test it","kind":"tests","size":"small"}]}`)})
	l.event(0, provider.TurnEnded{})
	l.answers("y")
	task, ok := l.crew.Task(1)
	h := l.tileOf("t1")
	if !ok || task.Model == "" || h == nil {
		t.Fatalf("no helper with a model of its task: %+v", task)
	}
	model := task.Model
	l.event(1, provider.Ready{Models: []provider.Model{{ID: model}, {ID: "other"}}})
	if got := l.helpers[0].told(); !strings.Contains(got, "model "+model) || h.want != model {
		t.Fatalf("the helper was not given its model %q:\n%s", h.want, got)
	}
	l.event(1, provider.ModelChanged{Model: model, Answer: true, For: model})
	if err := l.chooser.write(); err != nil {
		t.Fatal(err)
	}
	if got := savedModels(t); len(got) != 0 {
		t.Errorf("the helper's model is kept for later windows: %v", got)
	}
	if lead := l.tileOf(crew.Lead); lead.want != "" {
		t.Errorf("the lead has the helper's model %q", lead.want)
	}
	if c, err := l.cfg.Chosen(); err != nil || c.Tools[h.Key].Model != l.cfg.Tools[h.Key].Model {
		t.Errorf("later windows get %q: %v", c.Tools[h.Key].Model, err)
	}
	if p := l.again().tileOf("t1"); p == nil || p.want != model {
		t.Fatalf("after a restart the helper has %+v", p)
	}

	l.event(0, provider.Ready{Model: "opus", Models: []provider.Model{{ID: "opus", Name: "Opus"}, {ID: "tiny", Name: "Tiny"}}})
	l.keys("ctrl+]")
	l.write("m2")
	l.keys("enter")
	l.event(0, provider.ModelChanged{Model: "tiny", Answer: true, For: "tiny"})
	if err := l.chooser.write(); err != nil {
		t.Fatal(err)
	}
	if got := savedModels(t); got[l.panes[0].Key] != "tiny" || len(got) != 1 {
		t.Errorf("the person's choice is not kept: %v", got)
	}
}

// savedModels are the models kept for the next windows.
func savedModels(t *testing.T) map[string]string {
	t.Helper()
	var c config.Choices
	if data, err := os.ReadFile(config.ChoicesPath()); err == nil {
		if err := json.Unmarshal(data, &c); err != nil {
			t.Fatal(err)
		}
	}
	return c.Models
}
