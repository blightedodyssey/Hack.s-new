// Package pick suggests an agent without starting a tool or keeping usage data.
package pick

import (
	_ "embed"
	"encoding/json"
	"math/bits"
	"strings"
)

type Kind string

const (
	PlanWork      Kind = "plan"
	SmallChange   Kind = "small change"
	LargeChange   Kind = "large change"
	Tests         Kind = "tests"
	Review        Kind = "review"
	CodeQuestions Kind = "code questions"
	WebResearch   Kind = "web research"
	Documents     Kind = "documents"
	Pictures      Kind = "pictures"
	TextSorting   Kind = "text sorting"
)

type Level uint8

const (
	Low Level = iota
	Medium
	High
)

type Task struct {
	Kind       Kind
	Size, Risk Level
	Writer     string // writer's company for a review, if known
	ReadOnly   bool   // must not write; requires an agent with a read-only mode
}

// Effort is how much an agent should think for the task: low, medium or high.
// The larger of size and risk decides, so small but important work still gets
// thought through. It does not depend on the agent, so it holds also for one
// that the lead asked for instead of the pick.
func (t Task) Effort() string {
	return [...]string{"low", "medium", "high"}[min(max(t.Size, t.Risk), High)]
}

// Plan measures Left and Size in the same units. The zero value is unknown.
type Plan struct {
	Left, Size uint64
	Known      bool
}

func (p Plan) known() bool { return p.Known && p.Size > 0 && p.Left <= p.Size }

// Compare fractions without rounding or overflowing.
func (p Plan) more(q Plan) bool {
	a, b := bits.Mul64(p.Left, q.Size)
	c, d := bits.Mul64(q.Left, p.Size)
	return a > c || a == c && b > d
}

type Choice struct{ Agent, Company, Model, Effort string }
type Result struct {
	Best, Other  Choice // Other is zero if only one company is available.
	Why          string
	Placeholders bool   // true while scores.json holds placeholder numbers
	Date         string // date of the embedded score table
}

type row struct {
	Agent, Company, Model string
	ReadOnly              bool `json:"read_only"`
	Scores                map[Kind]int
}

// canReadOnly reports whether a row's agent has a real read-only mode.
// OpenCode and Antigravity have no read-only mode, so neither may be picked
// when the caller requires an agent that must not write.
func canReadOnly(r row) bool {
	if !r.ReadOnly {
		return false
	}
	return !strings.EqualFold(r.Agent, "opencode") && !strings.EqualFold(r.Agent, "antigravity")
}

//go:embed scores.json
var data []byte
var table struct {
	Date         string
	Placeholders bool
	Rows         []row
}

func init() {
	if err := json.Unmarshal(data, &table); err != nil {
		panic(err)
	}
}

// writerCompany resolves a company or agent name against the table so an
// unrecognized writer is never claimed to belong to another company.
func writerCompany(name string) (string, bool) {
	for _, r := range table.Rows {
		if strings.EqualFold(r.Company, name) || strings.EqualFold(r.Agent, name) {
			return r.Company, true
		}
	}
	return "", false
}

// Choose uses only the keys in available. It returns false for an unknown
// kind or when no listed model is available. A recommendation spends nothing.
func Choose(t Task, available map[string]Plan) (Result, bool) {
	if t.Size > High || t.Risk > High {
		return Result{}, false
	}
	rawWriter, writer, knownWriter := "", "", false
	if t.Kind == Review {
		rawWriter = strings.TrimSpace(t.Writer)
		if rawWriter != "" {
			writer, knownWriter = writerCompany(rawWriter)
		}
	}
	best, balanced := rank(t, available, writer)
	why := "This model has the highest score for " + string(t.Kind) + "."
	if table.Placeholders {
		why = "The scores are still placeholders, so this is the first one in a plain order."
	}
	if best.Agent == "" && writer != "" {
		best, _ = rank(t, available)
		why = "Only the writer’s company is available to review this work."
	} else if writer != "" {
		why = "This reviewer comes from a different company than the writer."
	} else if rawWriter != "" && !knownWriter {
		why = "The writer’s company is not in this list, so this model leads for review."
	} else if balanced {
		why = "The scores are close and this agent has a larger share of its plan left."
	}
	if best.Agent == "" {
		return Result{}, false
	}
	other, _ := rank(t, available, best.Company, writer)
	if other.Agent == "" && writer != "" {
		other, _ = rank(t, available, best.Company)
	}
	return Result{Best: best, Other: other, Why: why, Placeholders: table.Placeholders, Date: table.Date}, true
}

// While the scores are placeholders they say nothing, so the order of the list
// counts, and only one whose plan is used up goes behind the others. Otherwise
// compare to a fixed leader so a chain of near ties cannot promote a poor fit.
// A missing balance leaves the leader in place. Equal scores use file order.
func rank(t Task, a map[string]Plan, exclude ...string) (Choice, bool) {
	excluded := func(company string) bool {
		for _, e := range exclude {
			if e != "" && strings.EqualFold(company, e) {
				return true
			}
		}
		return false
	}
	var leader row
	var eligible []row
	for _, r := range table.Rows {
		if _, ok := a[r.Agent]; !ok || excluded(r.Company) || r.Scores[t.Kind] <= 0 {
			continue
		}
		if t.ReadOnly && !canReadOnly(r) {
			continue
		}
		eligible = append(eligible, r)
		if table.Placeholders {
			if leader.Agent == "" || spent(a[leader.Agent]) && !spent(a[r.Agent]) {
				leader = r
			}
		} else if r.Scores[t.Kind] > leader.Scores[t.Kind] {
			leader = r
		}
	}
	if leader.Agent == "" {
		return Choice{}, false
	}
	best := leader
	if !table.Placeholders && a[leader.Agent].known() {
		for _, r := range eligible {
			p := a[r.Agent]
			if r.Scores[t.Kind] >= leader.Scores[t.Kind]-1 && p.known() && p.more(a[best.Agent]) {
				best = r
			}
		}
	}
	return Choice{best.Agent, best.Company, best.Model, t.Effort()}, best.Agent != leader.Agent
}

// spent reports whether a plan is known to have nothing left.
func spent(p Plan) bool { return p.known() && p.Left == 0 }
