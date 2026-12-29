package pick

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

func TestChoices(t *testing.T) {
	a := map[string]Plan{"codex": {}, "claude": {}}
	for _, tc := range []struct {
		task                Task
		best, other, effort string
	}{
		{Task{Kind: Tests}, "codex", "claude", "low"},
		{Task{Kind: Tests, Size: Medium}, "codex", "claude", "medium"},
		{Task{Kind: Tests, Risk: High}, "codex", "claude", "high"},
		{Task{Kind: Tests, Size: High}, "codex", "claude", "high"},
		{Task{Kind: Review, Writer: "OpenAI"}, "claude", "codex", "low"},
	} {
		r, ok := Choose(tc.task, a)
		if !ok || r.Best.Agent != tc.best || r.Other.Agent != tc.other || r.Best.Effort != tc.effort || r.Other.Model == "" {
			t.Fatal(tc, r)
		}
	}
	if _, ok := Choose(Task{Kind: PlanWork}, nil); ok {
		t.Fatal("no agents")
	}
	if _, ok := Choose(Task{Kind: Tests}, map[string]Plan{"absent": {}}); ok {
		t.Fatal("unknown agent")
	}
	task := Task{Kind: Review, Writer: "OpenAI"}
	only := map[string]Plan{"codex": {}}
	r, ok := Choose(task, only)
	if !ok || r.Other != (Choice{}) || !strings.Contains(r.Why, "Only the writer’s company") || r.Best.Agent != "codex" {
		t.Fatal(r)
	}
	if again, _ := Choose(task, only); again != r {
		t.Fatal("cannot reuse")
	}
}

func TestBalance(t *testing.T) {
	for _, tc := range []struct {
		a, b Plan
		want string
	}{
		{Plan{80, 100, true}, Plan{9, 10, true}, "claude"},
		{Plan{0, 100, true}, Plan{1, 10, true}, "claude"},
		{Plan{0, 100, true}, Plan{}, "codex"},
		{Plan{}, Plan{10, 10, true}, "codex"},
		{Plan{1, 2, true}, Plan{5, 10, true}, "codex"},
	} {
		agents := map[string]Plan{"codex": tc.a, "claude": tc.b}
		r, _ := Choose(Task{Kind: Tests}, agents)
		if r.Best.Agent != tc.want {
			t.Fatal(tc, r)
		}
		r, _ = Choose(Task{Kind: SmallChange}, agents)
		if r.Best.Agent != "codex" {
			t.Fatal("balance overrode a clear lead", r)
		}
	}
}

func TestTable(t *testing.T) {
	if _, err := time.Parse(time.DateOnly, table.Date); err != nil || !table.Placeholders {
		t.Fatal(table.Date, err)
	}
	for _, row := range table.Rows {
		if row.Agent == "" || row.Model == "" || row.Company == "" || len(row.Scores) != len(kinds) {
			t.Fatal(row)
		}
		for _, k := range kinds {
			if row.Scores[k] <= 0 {
				t.Fatal(k, row)
			}
		}
	}
}

var kinds = []Kind{PlanWork, SmallChange, LargeChange, Tests, Review, CodeQuestions, WebResearch, Documents, Pictures, TextSorting}

func TestRandomChoices(t *testing.T) {
	rng := rand.New(rand.NewPCG(12, 29))
	for range 5000 {
		a := map[string]Plan{}
		task := Task{Kind: kinds[rng.IntN(len(kinds))], Size: Level(rng.IntN(3)), Risk: Level(rng.IntN(3)), Writer: table.Rows[rng.IntN(len(table.Rows))].Company}
		companies := map[string]bool{}
		for _, row := range table.Rows {
			if rng.IntN(2) == 0 {
				continue
			}
			a[row.Agent] = Plan{rng.Uint64(), rng.Uint64(), rng.IntN(2) == 0}
			companies[row.Company] = true
		}
		r, ok := Choose(task, a)
		again, ok2 := Choose(task, a)
		if ok != (len(a) > 0) || ok != ok2 || again != r {
			t.Fatal(a, r)
		}
		if !ok {
			continue
		}
		if _, present := a[r.Best.Agent]; !present || r.Best.Model == "" || r.Best.Effort == "" || strings.Count(r.Why, ".") != 1 {
			t.Fatal(a, r)
		}
		if (len(companies) > 1) != (r.Other.Agent != "") {
			t.Fatal(a, r)
		}
		if len(companies) > 1 {
			if _, present := a[r.Other.Agent]; !present || r.Other.Company == r.Best.Company || task.Kind == Review && r.Best.Company == task.Writer {
				t.Fatal(task, a, r)
			}
		}
	}
}

func TestAbsentWriterAndThirdCompany(t *testing.T) {
	a := map[string]Plan{"claude": {}, "antigravity": {}}
	r, ok := Choose(Task{Kind: Review, Writer: "openai"}, a)
	if !ok || r.Best.Agent != "claude" || r.Other.Agent != "antigravity" {
		t.Fatal(r)
	}
	a["codex"] = Plan{10, 10, true}
	r, ok = Choose(Task{Kind: Review, Writer: "OpenAI"}, a)
	if !ok || r.Best.Company == "OpenAI" || r.Other.Company == "OpenAI" || !strings.Contains(r.Why, "different company") {
		t.Fatal(r)
	}
}

func TestHonestyAboutPlaceholdersAndWriter(t *testing.T) {
	a := map[string]Plan{"codex": {}, "claude": {}, "antigravity": {}}

	// Placeholder scores are disclosed in both the reason and the result fields.
	r, ok := Choose(Task{Kind: PlanWork}, a)
	if !ok || !r.Placeholders || r.Date != table.Date || !strings.Contains(r.Why, "placeholder") {
		t.Fatal(r)
	}

	// Naming the writing agent resolves to its company so it never reviews itself.
	r, ok = Choose(Task{Kind: Review, Writer: "codex"}, a)
	if !ok || r.Best.Company == "OpenAI" || r.Other.Company == "OpenAI" || !strings.Contains(r.Why, "different company") {
		t.Fatal(r)
	}

	// An unrecognized writer does not claim the reviewer is from another company.
	r, ok = Choose(Task{Kind: Review, Writer: "Acme"}, a)
	if !ok || strings.Contains(r.Why, "different company") || !strings.Contains(r.Why, "not in this list") {
		t.Fatal(r)
	}
}

func TestLargePlans(t *testing.T) {
	n := ^uint64(0)
	if !(Plan{n - 1, n, true}).more(Plan{n - 2, n - 1, true}) {
		t.Fatal("lost precision")
	}
}
