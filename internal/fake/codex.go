package fake

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

type codex struct {
	out
	pmu     sync.Mutex
	pending map[int]chan json.RawMessage
	seq     int
	turnN   int
	stop    chan struct{}
}

const thread = "019f0000-0000-7000-8000-000000000001"

func (c *codex) run() int {
	c.stop = make(chan struct{}, 1)
	quit := make(chan int, 1)
	go func() {
		lines("codex", func(raw json.RawMessage) {
			var m struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Params obj             `json:"params"`
				Result json.RawMessage `json:"result"`
			}
			if json.Unmarshal(raw, &m) != nil {
				return
			}
			if m.Method == "" {
				var id int
				_ = json.Unmarshal(m.ID, &id)
				c.pmu.Lock()
				ch := c.pending[id]
				c.pmu.Unlock()
				if ch != nil {
					ch <- m.Result
				}
				return
			}
			if len(m.ID) > 0 {
				c.call(m.ID, m.Method, m.Params, quit)
			}
		})
		quit <- 0
	}()
	return <-quit
}

func (c *codex) call(id json.RawMessage, method string, p obj, quit chan int) {
	ok := func(v any) { c.send(obj{"id": id, "result": v}) }
	switch method {
	case "initialize":
		ok(obj{"userAgent": "codex-stand-in"})
	case "account/read":
		if signedOut("codex") {
			ok(obj{"account": nil, "requiresOpenaiAuth": true})
			return
		}
		ok(obj{"account": obj{"type": "chatgpt", "planType": "plus"}, "requiresOpenaiAuth": true})
	case "account/rateLimits/read":
		ok(obj{"rateLimits": obj{
			"limitId":   "codex",
			"primary":   obj{"usedPercent": 31, "windowDurationMins": 300, "resetsAt": time.Now().Add(2 * time.Hour).Unix()},
			"secondary": obj{"usedPercent": 12, "windowDurationMins": 10080, "resetsAt": time.Now().Add(90 * time.Hour).Unix()},
		}})
	case "model/list":
		ok(obj{"data": []obj{
			{"model": "gpt-5.6-codex", "displayName": "GPT-5.6 Codex", "description": "Best for coding"},
			{"model": "gpt-5.6-mini", "displayName": "GPT-5.6 mini", "description": "Faster and lighter"},
			{"model": "internal", "displayName": "Hidden", "hidden": true},
		}})
	case "thread/list":
		if os.Getenv("FAKE_EARLIER") != "" {
			ok(obj{"data": []obj{{"id": thread}}})
			return
		}
		ok(obj{"data": []obj{}})
	case "thread/start":
		ok(obj{"thread": obj{"id": thread}, "model": "gpt-5.6-codex"})
	case "thread/resume":
		if p["threadId"] != thread {
			c.send(obj{"id": id, "error": obj{"code": -32600, "message": "no conversation with this id"}})
			return
		}
		ok(obj{"thread": obj{"id": thread}, "model": "gpt-5.6-codex"})
	case "turn/start":
		c.turnN++
		turn := fmt.Sprintf("turn-%d", c.turnN)
		ok(obj{"turn": obj{"id": turn, "status": "inProgress"}})
		text := ""
		if in, _ := p["input"].([]any); len(in) > 0 {
			text, _ = in[0].(obj)["text"].(string)
		}
		select {
		case <-c.stop:
		default:
		}
		go func() {
			if code := c.turn(turn, text); code >= 0 {
				quit <- code
			}
		}()
	case "turn/interrupt":
		ok(obj{})
		select {
		case c.stop <- struct{}{}:
		default:
		}
	default:
		c.send(obj{"id": id, "error": obj{"code": -32601, "message": "unknown method " + method}})
	}
}

func (c *codex) tell(method string, p obj) {
	p["threadId"] = thread
	c.send(obj{"method": method, "params": p})
}

func (c *codex) request(method string, p obj) (int, chan json.RawMessage) {
	c.pmu.Lock()
	c.seq++
	id := c.seq
	ch := make(chan json.RawMessage, 1)
	c.pending[id] = ch
	c.pmu.Unlock()
	p["threadId"] = thread
	c.send(obj{"id": id, "method": method, "params": p})
	return id, ch
}

func (c *codex) ask(method string, p obj) obj {
	id, ch := c.request(method, p)
	select {
	case r := <-ch:
		v := obj{}
		_ = json.Unmarshal(r, &v)
		return v
	case <-c.stop:
		c.tell("serverRequest/resolved", obj{"requestId": id})
		return nil
	}
}

func (c *codex) say(text string) {
	c.pmu.Lock()
	c.seq++
	id := fmt.Sprintf("msg-%d", c.seq)
	c.pmu.Unlock()
	c.tell("item/started", obj{"item": obj{"id": id, "type": "agentMessage", "text": ""}})
	for _, w := range words(text) {
		c.tell("item/agentMessage/delta", obj{"itemId": id, "delta": w})
		pause()
	}
	c.tell("item/completed", obj{"item": obj{"id": id, "type": "agentMessage", "text": text}})
}

func (c *codex) turn(turn, p string) int {
	c.tell("turn/started", obj{"turn": obj{"id": turn, "status": "inProgress"}})
	end := func(status string, e any) int {
		c.tell("turn/completed", obj{"turn": obj{"id": turn, "status": status, "error": e}})
		return -1
	}
	item := func(state string, i obj) { c.tell("item/"+state, obj{"item": i}) }
	first, rest, _ := strings.Cut(p, " ")
	switch first {
	case "run":
		i := obj{"id": "cmd-" + turn, "type": "commandExecution", "command": "/bin/bash -lc '" + rest + "'", "status": "inProgress"}
		item("started", i)
		a := c.ask("item/commandExecution/requestApproval", obj{"itemId": i["id"], "command": i["command"], "reason": "It is needed to check the work."})
		if a == nil {
			i["status"] = "declined"
			item("completed", i)
			return end("interrupted", nil)
		}
		if d := a["decision"]; d == "accept" || d == "acceptForSession" {
			c.tell("item/commandExecution/outputDelta", obj{"itemId": i["id"], "delta": "ran: " + rest + "\n"})
			i["status"], i["aggregatedOutput"], i["exitCode"] = "completed", "ran: "+rest+"\nok\n", 0
			item("completed", i)
			c.say("Done. The command ran.")
		} else {
			i["status"] = "declined"
			item("completed", i)
			c.say("Okay, I did not run it.")
		}
	case "edit":
		old, new := edited("ChatGPT")
		diff := "@@ -1 +1,2 @@\n " + strings.ReplaceAll(old, "\n", "\n ") + "\n+A line from ChatGPT\n"
		i := obj{"id": "chg-" + turn, "type": "fileChange", "status": "inProgress", "changes": []obj{{"path": "notes.txt", "kind": obj{"type": "update"}, "diff": diff}}}
		item("started", i)
		a := c.ask("item/fileChange/requestApproval", obj{"itemId": i["id"]})
		if a == nil {
			return end("interrupted", nil)
		}
		if d := a["decision"]; d == "accept" || d == "acceptForSession" {
			_ = os.WriteFile("notes.txt", []byte(new+"\n"), 0o644)
			i["status"] = "completed"
			item("completed", i)
			c.say("I added a line to `notes.txt`.")
		} else {
			i["status"] = "declined"
			item("completed", i)
			c.say("Okay, I left it alone.")
		}
	case "write":
		_ = os.WriteFile(rest, []byte("made by ChatGPT\n"), 0o644)
		i := obj{"id": "chg-" + turn, "type": "fileChange", "status": "completed", "changes": []obj{{"path": rest, "kind": obj{"type": "add"}, "diff": "made by ChatGPT\n"}}}
		item("started", i)
		item("completed", i)
		c.say("I wrote " + rest + ".")
	case "question":
		a := c.ask("item/tool/requestUserInput", obj{"questions": []obj{
			{"id": "q1", "header": "Name", "question": "What should it be called?", "options": []obj{{"label": "Login"}, {"label": "Sign in"}}},
			{"id": "q2", "header": "Code", "question": "What is the secret word?", "isSecret": true},
		}})
		if a == nil {
			return end("interrupted", nil)
		}
		b, _ := json.Marshal(a["answers"])
		c.say("You said " + string(b))
	case "access":
		a := c.ask("item/permissions/requestApproval", obj{"permissions": obj{"network": obj{"enabled": true}, "fileSystem": obj{"write": []string{"/etc"}}}, "reason": "To install a package"})
		if a == nil {
			return end("interrupted", nil)
		}
		b, _ := json.Marshal(a)
		c.say("Got " + string(b))
	case "form":
		_, ch := c.request("mcpServer/elicitation/request", obj{"serverName": "tickets", "message": "Fill this in"})
		c.say("Form " + string(<-ch))
	case "slow":
		c.say("Working on it.")
		<-c.stop
		return end("interrupted", nil)
	case "evil":
		c.say(evil)
	case "crash":
		c.say("Oh no.")
		fmt.Fprintln(os.Stderr, "fatal: the stand-in crashed on purpose")
		return 3
	case "stuck":
		signal.Ignore(syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE)
		c.say("I am stuck now.")
		select {}
	case "broken":
		c.raw("this is not JSON")
		c.raw(`{"method":"item/started","params":{"item":"not an item"}}`)
		c.raw(`{"method":5}`)
		_, ch := c.request("item/tool/call", obj{"tool": "new thing"})
		<-ch
		c.say("Still here.")
	case "fail":
		return end("failed", obj{"message": "stream disconnected before completion"})
	case "helper":
		c.send(obj{"method": "item/started", "params": obj{"threadId": "other", "item": obj{"id": "h1", "type": "commandExecution", "command": "ls", "status": "inProgress"}}})
		c.send(obj{"method": "item/completed", "params": obj{"threadId": "other", "item": obj{"id": "h1", "type": "commandExecution", "command": "ls", "status": "completed", "exitCode": 0}}})
		c.say("The helper is done.")
	default:
		i := obj{"id": "cmd-" + turn, "type": "commandExecution", "command": "/bin/bash -lc 'cat auth.go'", "status": "completed", "aggregatedOutput": "package auth\n", "exitCode": 0}
		item("started", i)
		item("completed", i)
		c.say("You said: **" + p + "**")
	}
	return end("completed", nil)
}
