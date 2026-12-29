package fake

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

// codex plays `codex app-server`.
type codex struct {
	out
	mu      sync.Mutex
	pending map[int]chan json.RawMessage // requests that have no answer yet
	asked   int                          // for the ids of requests
	made    int                          // for the ids of turns and messages
	turns   map[string]*codexTurn        // what is running, by thread
	agreed  map[string]bool              // what the person allowed for the session
	auto    bool                         // Codex's own reviewer decides, not the person
	loose   bool                         // the helper began in auto, and keeps that
	tools   []any                        // of the program that started it
	later   string                       // what it promised to do
	tokens  int                          // in the conversation
	added   []any                        // to the conversation, since the last prompt
	new     bool                         // it may be told about profiles
}

const (
	thread       = "019f0000-0000-7000-8000-000000000001"
	helperThread = "019f0000-0000-7000-8000-0000000000aa"
)

func (c *codex) run() int {
	c.turns, c.agreed, c.tokens = map[string]*codexTurn{}, map[string]bool{}, 12000
	lines("codex", func(raw json.RawMessage) {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params obj             `json:"params"`
			Result json.RawMessage `json:"result"`
		}
		if json.Unmarshal(raw, &m) != nil || len(m.ID) == 0 {
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if m.Method != "" {
			c.call(m.ID, m.Method, m.Params)
			return
		}
		var id int
		_ = json.Unmarshal(m.ID, &id)
		if ch := c.pending[id]; ch != nil {
			ch <- m.Result
			delete(c.pending, id)
		}
	})
	return 0
}

// call answers a request. What it says when something is wrong are the words
// of the real tool.
func (c *codex) call(id json.RawMessage, method string, p obj) {
	ok := func(v obj) { c.send(obj{"id": id, "result": v}) }
	no := func(why string) { c.send(obj{"id": id, "error": obj{"code": -32600, "message": why}}) }
	named, _ := p["threadId"].(string)
	running := c.turns[named]
	switch method {
	case "initialize":
		can, _ := p["capabilities"].(obj)
		c.new = can["experimentalApi"] == true
		ok(obj{"userAgent": "codex-stand-in", "platformFamily": "unix"})
	case "account/read":
		if signedOut("codex") {
			ok(obj{"account": nil, "requiresOpenaiAuth": true})
			return
		}
		ok(obj{"account": obj{"type": "chatgpt", "planType": "plus"}, "requiresOpenaiAuth": true})
	case "config/read":
		config := obj{}
		_ = json.Unmarshal([]byte(os.Getenv("FAKE_CONFIG")), &config)
		config["mcp_servers"] = obj{"tickets": obj{"command": "tickets"}}
		ok(obj{"config": config, "origins": obj{}})
	case "account/rateLimits/read":
		ok(obj{"rateLimits": obj{
			"limitId":   "codex",
			"primary":   obj{"usedPercent": 31, "windowDurationMins": 300, "resetsAt": time.Now().Add(2 * time.Hour).Unix()},
			"secondary": obj{"usedPercent": 12, "windowDurationMins": 10080, "resetsAt": time.Now().Add(90 * time.Hour).Unix()},
		}})
	case "model/list":
		ok(obj{"data": []obj{
			{"model": "gpt-5.6-codex", "displayName": "GPT-5.6 Codex", "description": "Best for coding", "isDefault": true, "defaultReasoningEffort": "low",
				"supportedReasoningEfforts": []obj{{"reasoningEffort": "low"}, {"reasoningEffort": "medium"}, {"reasoningEffort": "high"}}},
			{"model": "gpt-5.6-mini", "displayName": "GPT-5.6 mini", "description": "Faster and lighter", "defaultReasoningEffort": "high",
				"supportedReasoningEfforts": []obj{{"reasoningEffort": "high"}}},
			{"model": "internal", "displayName": "Hidden", "hidden": true},
		}})
	case "thread/list":
		found := []obj{}
		if os.Getenv("FAKE_EARLIER") != "" {
			found = []obj{{"id": "019f0000-0000-7000-8000-000000000002"}} // the one made last
			if p["sortKey"] == "updated_at" {
				found = []obj{{"id": thread}} // the one used last
			}
		}
		ok(obj{"data": found})
	case "thread/start", "thread/resume":
		if method == "thread/resume" && named != thread {
			no("no rollout found for thread id " + named)
			return
		}
		if why := c.follow(p, method); why != "" {
			no(why)
			return
		}
		if spaces, given := p["dynamicTools"].([]any); given {
			if !c.new {
				no("thread/start.dynamicTools requires experimentalApi capability")
				return
			}
			c.tools, _ = spaces[0].(obj)["tools"].([]any)
		}
		model, _ := p["model"].(string)
		r := obj{"thread": obj{"id": thread, "preview": "", "cwd": p["cwd"]}, "model": cmp.Or(model, "gpt-5.6-codex"), "modelProvider": cmp.Or(os.Getenv("FAKE_PROVIDER"), "openai"), "approvalPolicy": p["approvalPolicy"], "approvalsReviewer": p["approvalsReviewer"],
			"activePermissionProfile": obj{"id": cmp.Or(os.Getenv("FAKE_RULES"), fmt.Sprint(p["permissions"]))}, "reasoningEffort": nil}
		if own := os.Getenv("FAKE_EFFORT"); own != "" {
			r["reasoningEffort"] = own
		}
		ok(r)
		c.send(obj{"method": "thread/started", "params": obj{"thread": obj{"id": thread}}})
	case "turn/start":
		if why := c.follow(p, method); why != "" {
			no(why)
			return
		}
		in, _ := p["input"].([]any)
		p["input"], c.added = append(c.added, in...), nil
		if running != nil { // the prompt joins the turn that runs, which keeps its rules
			running.said <- promptOf(p)
			ok(obj{"turn": obj{"id": running.id, "status": "inProgress"}})
			return
		}
		t := c.begin(thread)
		ok(obj{"turn": obj{"id": t.id, "items": []obj{}, "status": "inProgress", "error": nil}})
		go t.run(promptOf(p), t.play)
	case "thread/inject_items":
		items, _ := p["items"].([]any)
		if len(items) == 0 {
			no("items must not be empty")
			return
		}
		for _, i := range items {
			i, _ := i.(obj)
			content, _ := i["content"].([]any)
			c.added = append(c.added, content...)
		}
		ok(obj{})
	case "turn/steer":
		if why := running.not(p["expectedTurnId"], "steer"); why != "" {
			no(why)
			return
		}
		running.said <- promptOf(p)
		ok(obj{"turnId": running.id})
	case "turn/interrupt":
		if why := running.not(p["turnId"], "interrupt"); why != "" {
			no(why)
			return
		}
		running.once.Do(func() { close(running.stop) })
		ok(obj{})
	default:
		no("unknown method " + method)
	}
}

// follow takes on the rules for the next turn. Like the real tool it only
// takes values that it knows.
func (c *codex) follow(p obj, method string) string {
	for _, v := range []struct {
		got any
		of  string
	}{{p["approvalPolicy"], "untrusted on-request never"}, {p["approvalsReviewer"], "user auto_review"}} {
		if s, _ := v.got.(string); !slices.Contains(strings.Fields(v.of), s) {
			return fmt.Sprintf("Invalid request: unknown variant `%v`, expected one of %s", v.got, v.of)
		}
	}
	if !c.new {
		return method + ".permissions requires experimentalApi capability"
	}
	// The profiles come as an option at the start.
	if name, _ := p["permissions"].(string); name == "" || !strings.Contains(strings.Join(os.Args, " "), name+"={") {
		return fmt.Sprintf("default_permissions refers to undefined profile `%s`", name)
	}
	c.auto = p["approvalsReviewer"] == "auto_review"
	return ""
}

// promptOf is the text of a prompt.
func promptOf(p obj) string {
	in, _ := p["input"].([]any)
	return together(in)
}

// codexTurn is one turn, of the conversation or of a helper.
type codexTurn struct {
	*codex
	thread, id string
	auto       bool
	once       sync.Once
	stop       chan struct{}
	said       chan string // what the person adds while it runs
	open       []int       // requests that nobody answered before the stop
}

// begin makes a turn the running one of its thread. The caller holds the lock.
func (c *codex) begin(thread string) *codexTurn {
	c.made++
	t := &codexTurn{codex: c, thread: thread, id: fmt.Sprintf("turn-%d", c.made), auto: c.auto, stop: make(chan struct{}), said: make(chan string, 100)}
	c.turns[thread] = t
	return t
}

// not says why a turn can't be stopped or steered.
func (t *codexTurn) not(id any, verb string) string {
	if t == nil {
		return "no active turn to " + verb
	}
	if id != t.id {
		return fmt.Sprintf("expected active turn id %v but found %s", id, t.id)
	}
	return ""
}

func (t *codexTurn) tell(method string, p obj) {
	p["threadId"], p["turnId"] = t.thread, t.id
	t.send(obj{"method": method, "params": p, "emittedAtMs": time.Now().UnixMilli()})
}

func (t *codexTurn) item(state string, i obj) { t.tell("item/"+state, obj{"item": i}) }

// step is an item that is over at once.
func (t *codexTurn) step(i obj) {
	t.item("started", i)
	t.item("completed", i)
}

func (t *codexTurn) say(text string) { t.message(obj{"text": text}) }

func (t *codexTurn) message(i obj) {
	t.mu.Lock()
	t.made++
	id := fmt.Sprintf("msg-%d", t.made)
	t.mu.Unlock()
	text := i["text"].(string)
	t.item("started", obj{"id": id, "type": "agentMessage", "text": "", "questions": nil})
	for _, w := range words(text) {
		t.tell("item/agentMessage/delta", obj{"itemId": id, "delta": w})
		pause()
	}
	i["id"], i["type"] = id, "agentMessage"
	t.item("completed", i)
}

// ask asks the person. The answer is nil when the turn is stopped first.
func (t *codexTurn) ask(method string, p obj) obj {
	t.mu.Lock()
	id, ch := t.asked, make(chan json.RawMessage, 1)
	t.asked++
	t.pending[id] = ch
	t.mu.Unlock()
	p["threadId"], p["turnId"], p["startedAtMs"] = t.thread, t.id, time.Now().UnixMilli()
	t.send(obj{"id": id, "method": method, "params": p})
	select {
	case raw := <-ch:
		t.tell("serverRequest/resolved", obj{"requestId": id})
		a := obj{} // stays empty when Border-line answered with an error
		_ = json.Unmarshal(raw, &a)
		return a
	case <-t.stop:
		t.open = append(t.open, id)
		return nil
	}
}

// may asks for something the sandbox does not allow. In auto Codex's own
// reviewer says yes, and a yes for the session counts for all that is the
// same. stopped is true when the turn was stopped instead.
func (t *codexTurn) may(same, method string, p obj) (yes, stopped bool) {
	if t.auto {
		t.tell("item/autoApprovalReview/started", obj{"targetItemId": p["itemId"], "review": obj{"status": "inProgress"}})
		t.tell("item/autoApprovalReview/completed", obj{"targetItemId": p["itemId"], "review": obj{"status": "approved", "riskLevel": "low"}})
		return true, false
	}
	t.mu.Lock()
	yes = t.agreed[same]
	t.mu.Unlock()
	if yes {
		return true, false
	}
	a := t.ask(method, p)
	if a == nil {
		return false, true
	}
	meta, _ := a["_meta"].(obj)
	if a["decision"] == "acceptForSession" || meta["persist"] == "session" {
		t.mu.Lock()
		t.agreed[same] = true
		t.mu.Unlock()
	}
	return a["decision"] == "accept" || a["decision"] == "acceptForSession" || a["action"] == "accept", false
}

// run plays a turn from its first message to its last. play returns how it
// ended.
func (t *codexTurn) run(p string, play func(string) (string, any)) {
	t.tell("thread/status/changed", obj{"status": obj{"type": "active", "activeFlags": []string{}}})
	t.tell("turn/started", obj{"turn": obj{"id": t.id, "items": []obj{}, "status": "inProgress", "error": nil}})
	if p != "" {
		t.step(obj{"id": "you-" + t.id, "type": "userMessage", "content": []obj{{"type": "text", "text": p}}})
	}
	status, e := play(p)
	t.mu.Lock() // the next turn must not start before this one has ended
	delete(t.turns, t.thread)
	if t.thread == thread {
		t.tokens += 10000
	}
	t.usage()
	t.tell("thread/status/changed", obj{"status": obj{"type": "idle"}})
	t.tell("turn/completed", obj{"turn": obj{"id": t.id, "items": []obj{}, "status": status, "error": e}})
	t.mu.Unlock()
	for _, id := range t.open {
		t.tell("serverRequest/resolved", obj{"requestId": id})
	}
}

// usage says how much the conversation holds. A helper has one of its own.
func (t *codexTurn) usage() {
	n := t.tokens
	if t.thread == helperThread {
		n = 200000
	}
	t.tell("thread/tokenUsage/updated", obj{"tokenUsage": obj{
		"total": obj{"totalTokens": 9 * n}, "last": obj{"totalTokens": n}, "modelContextWindow": 212000,
	}})
}

// work goes on until the person stops it or adds something.
func (t *codexTurn) work() (said string, stopped bool) {
	select {
	case said = <-t.said:
		return said, false
	case <-t.stop:
		return "", true
	}
}

// edit changes notes.txt.
func (t *codexTurn) edit(name string) (yes, stopped bool) {
	old, new := edited(name)
	diff := "@@ -1 +1,2 @@\n " + strings.ReplaceAll(old, "\n", "\n ") + "\n+A line from " + name + "\n"
	i := obj{"id": "chg-" + t.id, "type": "fileChange", "status": "inProgress", "changes": []obj{{"path": "notes.txt", "kind": obj{"type": "update", "move_path": nil}, "diff": diff}}}
	t.item("started", i)
	yes = t.auto // the sandbox of auto lets it write in this folder
	if !yes {
		yes, stopped = t.may("edit", "item/fileChange/requestApproval", obj{"itemId": i["id"], "reason": nil, "grantRoot": nil})
	}
	i["status"] = "declined"
	if yes {
		_ = os.WriteFile("notes.txt", []byte(new+"\n"), 0o644)
		i["status"] = "completed"
	}
	t.item("completed", i)
	return yes, stopped
}

// command is a step that runs a command, and what is asked about it.
func (t *codexTurn) command(command string) (step, ask obj) {
	cwd, _ := os.Getwd()
	step = obj{"id": "cmd-" + t.id, "type": "commandExecution", "command": "/bin/bash -lc '" + command + "'", "cwd": cwd, "status": "inProgress", "aggregatedOutput": nil, "exitCode": nil}
	return step, obj{
		"kind": "command", "itemId": step["id"], "environmentId": "local", "command": step["command"], "cwd": cwd,
		"commandActions": []obj{{"type": "unknown", "command": command}}, "reason": "It is needed to check the work.",
		"availableDecisions": []any{"accept", obj{"acceptWithExecpolicyAmendment": obj{"execpolicy_amendment": []string{"/bin/bash", "-lc", command}}}, "cancel"},
	}
}

// help is what a helper does: it edits a file, and asks before that by itself.
func (t *codexTurn) help(string) (string, any) {
	if _, stopped := t.edit("a helper"); stopped {
		return "interrupted", nil
	}
	t.step(obj{"id": "done-" + t.id, "type": "subAgentActivity", "kind": "completed", "agentPath": "/root/helper_one", "agentThreadId": helperThread})
	return "completed", nil
}

// play does what the prompt says.
func (t *codexTurn) play(p string) (status string, e any) {
	t.mu.Lock()
	p = due(p, &t.later)
	first, rest, _ := strings.Cut(p, " ")
	if first == "promise" {
		t.later = rest
	}
	t.mu.Unlock()
	switch first {
	case "run":
		i, ask := t.command(rest)
		t.item("started", i)
		yes, stopped := t.may(rest, "item/commandExecution/requestApproval", ask)
		if !yes {
			i["status"] = "declined"
			t.item("completed", i)
			if stopped {
				return "interrupted", nil
			}
			t.say("Okay, I did not run it.")
			break
		}
		ran(rest)
		t.tell("item/commandExecution/outputDelta", obj{"itemId": i["id"], "delta": "ran: " + rest + "\n"})
		i["status"], i["aggregatedOutput"], i["exitCode"] = "completed", "ran: "+rest+"\nok\n", 0
		t.item("completed", i)
		t.say("Done. The command ran.")
	case "shell":
		i, ask := t.command("bash")
		t.item("started", i)
		yes, stopped := t.may("bash", "item/commandExecution/requestApproval", ask)
		if yes {
			// For a shell outside its sandbox the real tool asks about all
			// that is typed into it.
			typed := "echo changed\n"
			ask["kind"], ask["command"], ask["reason"] = "writeStdin", fmt.Sprintf("write_stdin --session-id 1 %q", typed), "Send input to an existing terminal."
			if yes, stopped = t.may("typing", "item/commandExecution/requestApproval", ask); yes {
				t.tell("item/commandExecution/terminalInteraction", obj{"itemId": i["id"], "processId": "1", "stdin": typed})
			}
		}
		i["status"] = "declined"
		if yes {
			i["status"], i["aggregatedOutput"], i["exitCode"] = "completed", "changed\n", 0
		}
		t.item("completed", i)
		if stopped {
			return "interrupted", nil
		}
		t.say("The shell is closed.")
	case "edit":
		yes, stopped := t.edit("Codex")
		switch {
		case stopped:
			return "interrupted", nil
		case yes:
			t.say("I added a line to `notes.txt`.")
		default:
			t.say("Okay, I left it alone.")
		}
	case "write":
		// The real tool would ask. Tests use this to get a changed file.
		_ = os.WriteFile(rest, []byte("made by Codex\n"), 0o644)
		t.step(obj{"id": "chg-" + t.id, "type": "fileChange", "status": "completed", "changes": []obj{{"path": rest, "kind": obj{"type": "add"}, "diff": "made by Codex\n"}}})
		t.say("I wrote " + rest + ".")
	case "tool":
		values := obj{"title": "Fix the login", "urgent": true}
		i := obj{"id": "mcp-" + t.id, "type": "mcpToolCall", "server": "tickets", "tool": "create_ticket", "arguments": values, "status": "inProgress", "result": nil, "error": nil}
		t.item("started", i)
		yes, stopped := t.may("create_ticket", "mcpServer/elicitation/request", obj{
			"serverName": "tickets", "mode": "form", "message": `Allow the tickets MCP server to run tool "create_ticket"?`, "requestedSchema": obj{"type": "object", "properties": obj{}},
			"_meta": obj{"codex_approval_kind": "mcp_tool_call", "persist": []string{"session", "always"}, "tool_name": "create_ticket", "tool_description": "Create a ticket", "tool_params": values},
		})
		if stopped {
			return "interrupted", nil
		}
		i["status"], i["error"] = "failed", obj{"message": "user rejected MCP tool call"}
		if yes {
			i["status"], i["error"], i["result"] = "completed", nil, obj{"content": []obj{{"type": "text", "text": "Ticket 7 is open."}}}
		}
		t.item("completed", i)
		t.say("The ticket: " + i["status"].(string) + ".")
	case "question":
		// The real tool only waits for an answer like this in its plan mode.
		a := t.ask("item/tool/requestUserInput", obj{"questions": []obj{
			{"id": "q1", "header": "Name", "question": "What should it be called?", "options": []obj{{"label": "Login"}, {"label": "Sign in"}}},
			{"id": "q2", "header": "Code", "question": "What is the secret word?", "isSecret": true},
		}})
		if a == nil {
			return "interrupted", nil
		}
		b, _ := json.Marshal(a["answers"])
		t.say("You said " + string(b))
	case "later":
		t.message(obj{"text": "Which colour should it have?", "delivery": "async", "questions": []obj{{"title": "Which colour should it have?", "options": []string{"Blue", "Green"}}}})
		if rest == "end" {
			break // the question outlives the turn
		}
		said, stopped := t.work()
		if stopped {
			return "interrupted", nil
		}
		t.say("While I worked you said: " + said)
	case "access":
		a := t.ask("item/permissions/requestApproval", obj{"permissions": obj{"network": obj{"enabled": true}, "fileSystem": obj{"write": []string{"/etc"}}}, "reason": "To install a package"})
		if a == nil {
			return "interrupted", nil
		}
		b, _ := json.Marshal(a)
		t.say("Got " + string(b))
	case "form":
		a := t.ask("mcpServer/elicitation/request", obj{"serverName": "tickets", "mode": "form", "message": "Fill this in", "_meta": nil, "requestedSchema": obj{"type": "object", "properties": obj{"name": obj{"type": "string"}}}})
		b, _ := json.Marshal(a)
		t.say("Form " + string(b))
	case "promise":
		t.say("I'll start a thread now.")
	case "call":
		name, args, _ := strings.Cut(rest, " ")
		in := obj{}
		if json.Unmarshal([]byte(args), &in) != nil || !slices.ContainsFunc(t.tools, func(x any) bool { return x.(obj)["name"] == name }) {
			t.say("Border-line said: there are no such tools")
			break
		}
		i := obj{"id": "call-" + t.id, "type": "dynamicToolCall", "namespace": "borderline", "tool": name, "arguments": in, "status": "inProgress", "contentItems": nil, "success": nil}
		t.item("started", i)
		a := t.ask("item/tool/call", obj{"callId": i["id"], "namespace": "borderline", "tool": name, "arguments": in})
		if a == nil {
			i["status"], i["success"], i["contentItems"] = "failed", false, []obj{}
			t.item("completed", i)
			t.open = nil // the real tool never says that this one is settled
			return "interrupted", nil
		}
		i["status"], i["success"], i["contentItems"] = "completed", a["success"], a["contentItems"]
		if a["success"] != true {
			i["status"] = "failed"
		}
		t.item("completed", i)
		said := ""
		for _, x := range a["contentItems"].([]any) {
			said += fmt.Sprint(x.(obj)["text"])
		}
		t.say("Border-line said: " + said)
	case "slow":
		return t.onAndOn(p)
	case "serve", "build", "sudden":
		// Neither the end of a turn nor a stop ends the command. For a moment
		// it runs already, and Codex has not told of it.
		if i, _ := t.command("sleep 3600"); first != "sudden" {
			t.item("started", i)
		}
		if err := exec.Command("sleep", "3600").Start(); err != nil {
			return t.failed(err.Error(), "other")
		}
		if first != "serve" {
			return t.onAndOn(p)
		}
		t.say("The server runs.")
	case "background":
		t.say("I will go on in the background.")
		go t.goOn()
	case "helper":
		t.step(obj{"id": "sub-" + t.id, "type": "subAgentActivity", "kind": "started", "agentPath": "/root/helper_one", "agentThreadId": helperThread})
		t.mu.Lock()
		h := t.begin(helperThread)
		t.loose = t.loose || t.auto
		h.auto = t.loose
		t.mu.Unlock()
		go h.run("", h.help)
		t.say("A helper works on it.")
	case "compact":
		t.step(obj{"id": "zip-" + t.id, "type": "contextCompaction"})
		t.say("I still know what matters.")
	case "evil":
		t.say(evil)
	case "flood":
		t.say(strings.Repeat("word ", 3000))
	case "crash":
		t.say("Oh no.")
		fmt.Fprintln(os.Stderr, "fatal: the stand-in crashed on purpose")
		os.Exit(3)
	case "stuck":
		signal.Ignore(syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE)
		t.say("I am stuck now.")
		select {}
	case "broken":
		t.raw("this is not JSON")
		t.raw(`{"method":"item/started","params":{"item":"not an item"}}`)
		t.raw(`{"method":5}`)
		t.ask("item/tool/call", obj{"tool": "new thing"})
		t.say("Still here.")
	case "fail":
		for i := range 2 {
			// The message that was cut off begins again, under another id.
			t.tell("item/agentMessage/delta", obj{"itemId": fmt.Sprintf("cut-%d", i), "delta": "I was about to"})
			t.tell("error", obj{"willRetry": true, "error": obj{"message": fmt.Sprintf("Reconnecting... %d/2", i+1), "additionalDetails": "stream closed", "codexErrorInfo": obj{"responseStreamDisconnected": obj{"httpStatusCode": nil}}}})
			pause()
		}
		return t.failed("stream disconnected before completion", "other")
	case "signout":
		return t.failed("unexpected status 401 Unauthorized: token expired", obj{"httpConnectionFailed": obj{"httpStatusCode": 401}})
	default:
		i, _ := t.command("cat auth.go") // reading needs no question
		i["status"], i["aggregatedOutput"], i["exitCode"] = "completed", "package auth\n", 0
		t.step(i)
		t.say("You said: **" + p + "**")
	}
	return "completed", nil
}

// failed gives up. The real tool says why twice: at once, and with the end of
// the turn.
func (t *codexTurn) failed(why string, info any) (string, any) {
	e := obj{"message": why, "codexErrorInfo": info, "additionalDetails": nil}
	t.tell("error", obj{"willRetry": false, "error": e})
	return "failed", e
}

// onAndOn works until it is stopped.
func (t *codexTurn) onAndOn(string) (string, any) {
	t.say("Working on it.")
	for {
		said, stopped := t.work()
		if stopped {
			return "interrupted", nil
		}
		t.say("You added: " + said)
	}
}

// goOn starts the next turn without a prompt, as the real tool does when it
// has a goal.
func (t *codexTurn) goOn() {
	for {
		pause()
		t.mu.Lock()
		if t.turns[t.thread] == nil {
			next := t.begin(t.thread)
			t.mu.Unlock()
			next.run("", next.onAndOn)
			return
		}
		t.mu.Unlock()
	}
}
