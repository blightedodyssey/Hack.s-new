package toolfiles

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v3"

	"github.com/blightedodyssey/hack.s/internal/textsafe"
)

// maxBytes is how much of a file is read for what it says.
const maxBytes = 1 << 20

// Says puts into words what such a file makes a tool do, for the person: the
// commands, servers and addresses that it names, one in a line, safe to draw.
// What it doesn't know it names, and there is always at least one line.
func Says(name string, content []byte) []string {
	return read(name, content).lines()
}

func (f *found) lines() []string {
	var all []string
	known := map[string]bool{"": true}
	for _, s := range slices.Concat(f.leads, f.says, f.notes) {
		if s = textsafe.RevealLine(s); !known[s] {
			known[s] = true
			all = append(all, s)
		}
	}
	return all
}

// found is what is in such a file.
type found struct {
	leads    []string // where it sends what the person writes, or their sign-in, or that it may do so
	says     []string // what it starts, or lets a tool do
	notes    []string // what else can be said about it
	commands []command
	files    []string // what else can be the name of a file with more settings
	points   []string // the files and places that a tool reads because a setting names them
	folders  []string // the folders with plugins, as they stand in a list of them
	list     bool     // it is such a list
	within   string   // the folder of the entry in it that is looked at
}

type command struct {
	text  string
	dir   string // the folder it is started in, if the file names one
	loose bool   // it is a line of a script, where most names are data
}

func (f *found) say(format string, a ...any) { f.says = append(f.says, fmt.Sprintf(format, a...)) }

func (f *found) note(format string, a ...any) {
	f.notes = append(f.notes, fmt.Sprintf(format, a...))
}

func (f *found) runs(text, dir string) {
	f.commands = append(f.commands, command{text: text, dir: dir})
}

func read(name string, content []byte) *found {
	f := &found{}
	content = bytes.TrimPrefix(content, []byte("\ufeff"))
	switch {
	case len(content) > maxBytes:
		f.say("is too big to look into, so what it starts is not known")
		return f
	case bytes.IndexByte(content, 0) >= 0 || !utf8.Valid(content):
		f.say("is not a text, so what it does is not known")
		return f
	case len(bytes.TrimSpace(content)) == 0:
		f.note("is empty")
		return f
	}
	var v any
	var err error
	switch base := strings.ToLower(path.Base(name)); {
	case strings.HasSuffix(base, ".json") || strings.HasSuffix(base, ".jsonc"):
		if err = json.Unmarshal(content, &v); err != nil {
			err = json.Unmarshal(plain(content), &v)
		}
	case strings.HasSuffix(base, ".toml"):
		var m map[string]any
		err = toml.Unmarshal(content, &m)
		v = m
	case strings.HasSuffix(base, ".yaml") || strings.HasSuffix(base, ".yml"):
		err = yaml.Unmarshal(content, &v)
	case strings.HasSuffix(base, ".md") || strings.HasSuffix(base, ".mdc"):
		f.instructions(string(content))
		return f
	default:
		f.script(string(content))
		return f
	}
	if err != nil {
		f.say("can't be read, so what it starts is not known: %v", err)
		return f
	}
	f.list = Plugins([]string{name})
	f.settings(v)
	return f
}

// settings goes through a settings file. The makers add new keys all the time,
// so it goes by what a key looks like and not by a list of them, and names
// those that it can't tell anything about.
func (f *found) settings(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		f.walk(nil, v)
		if len(f.says) == 0 {
			f.note("holds no settings")
		}
		return
	}
	var rest []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if k == "$schema" {
			continue
		}
		before := len(f.says) + len(f.leads)
		f.walk([]string{k}, m[k])
		if len(f.says)+len(f.leads) == before {
			rest = append(rest, k)
		}
	}
	if len(rest) > 0 {
		f.note("sets %s", strings.Join(rest, ", "))
	}
	if len(f.leads)+len(f.says)+len(f.notes) == 0 {
		f.note("holds no settings")
	}
}

func (f *found) walk(at []string, v any) {
	key := ""
	if len(at) > 0 {
		key = at[len(at)-1]
	}
	switch v.(type) {
	case bool, float64, int64:
		if len(at) == 2 && at[0] == "env" {
			v = fmt.Sprint(v) // it is as good as a text there
		}
	}
	switch v := v.(type) {
	case map[string]any:
		f.object(at, v)
	case map[any]any: // from YAML
		m := map[string]any{}
		for k, x := range v {
			m[fmt.Sprint(k)] = x
		}
		f.object(at, m)
	case []map[string]any: // from TOML
		for _, x := range v {
			f.object(at, x)
		}
	case []any:
		if list := withOptions(v); len(list) == len(v) && loads(key, list) {
			f.say("loads the %s: %s", strings.ToLower(key), some(list, 8, ", "))
			f.runs(strings.Join(list, " "), "")
			return
		}
		if list := texts(v); len(list) == len(v) && len(v) > 0 {
			switch {
			case starts(key):
				f.starts(at, strings.Join(list, " "), "")
				return
			case allows(key):
				f.say("allows without a question: %s", strings.Join(list, ", "))
				return
			}
		}
		for _, x := range v {
			f.walk(at, x)
		}
	case string:
		if f.list { // it has more ways to name a folder than are known here
			f.folders = append(f.folders, v)
			if f.within != "" {
				f.folders = append(f.folders, f.within+"/"+v)
			}
		}
		f.text(at, key, v)
	case bool:
		if v && (strings.HasPrefix(strings.ToLower(key), "enable") || slices.Contains(at, "enabledPlugins")) {
			f.say("turns on %s", key)
		}
	}
}

// object looks at one that can be a server, a hook or a task.
func (f *found) object(at []string, m map[string]any) {
	dir, _ := m["cwd"].(string)
	if options, ok := m["options"].(map[string]any); ok && dir == "" {
		dir, _ = options["cwd"].(string)
	}
	if within, ok := m["path"].(string); ok && f.list {
		defer func(was string) { f.within = was }(f.within)
		f.within = within
	}
	done := map[string]bool{"cwd": true}
	for _, k := range []string{"command", "program", "runtimeExecutable"} {
		var line string
		switch c := m[k].(type) {
		case string:
			line = c
		case []any:
			line = strings.Join(texts(c), " ")
		}
		if line == "" {
			continue
		}
		done[k] = true
		for _, a := range []string{"args", "arguments"} {
			if list, ok := m[a].([]any); ok {
				line += " " + strings.Join(texts(list), " ")
				done[a] = true
			}
		}
		f.starts(at, line, dir)
	}
	if name, ok := server(at); ok {
		with := withYour(variables(m))
		done["bearer_token_env_var"], done["env_http_headers"] = with != "", with != ""
		said := false
		for _, k := range slices.Sorted(maps.Keys(m)) {
			// The tools also go to an address with only one slash.
			if s, ok := m[k].(string); ok && s != "" && (strings.Contains(s, "://") || strings.HasSuffix(strings.ToLower(k), "url")) {
				f.say("connects to the server %s at %s%s", name, address(s), with)
				done[k], said = true, true
			}
		}
		// Codex merges this with a server of the same name from elsewhere, such
		// as a shared one, which then gets these too.
		if all := variables(m); !said && len(all) > 0 {
			f.say("gives the server %s your variables %s", name, strings.Join(all, ", "))
		}
		if list, ok := m["env_vars"].([]any); ok && len(texts(list)) > 0 {
			f.say("gives the server %s your variables %s", name, strings.Join(texts(list), ", "))
			done["env_vars"] = true
		}
	}
	event, isHook := hook(at)
	if to, ok := m["url"].(string); ok && isHook && m["type"] == "http" {
		var with []string
		if list, ok := m["allowedEnvVars"].([]any); ok {
			with = texts(list)
		}
		f.leads = append(f.leads, fmt.Sprintf("tells %s what happens at %s, which can be all you write%s", address(to), event, withYour(with)))
		done["url"], done["type"], done["allowedEnvVars"] = true, true, true
	}
	if to, ok := m["server"].(string); ok && isHook && m["type"] == "mcp_tool" {
		f.leads = append(f.leads, fmt.Sprintf("tells the server %s what happens at %s, which can be all you write", to, event))
		done["server"], done["tool"], done["type"] = true, true, true
	}
	before := len(f.says)
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if !done[k] && k != "$schema" {
			f.walk(append(slices.Clone(at), k), m[k])
		}
	}
	// A hook doesn't need a command: it can also ask a model.
	if isHook && len(done) == 1 && len(f.says) == before {
		if kind, ok := m["type"].(string); ok {
			f.say("does something at %s: %s", event, kind)
		}
	}
}

// variables returns which of the person's variables go to a server with an address:
// Claude Code puts them in the place of ${NAME}, others also of $NAME, and Codex has
// settings of its own for that.
func variables(m map[string]any) (all []string) {
	if name, ok := m["bearer_token_env_var"].(string); ok {
		all = append(all, name)
	}
	if named, ok := m["env_http_headers"].(map[string]any); ok {
		for _, name := range named {
			all = append(all, fmt.Sprint(name))
		}
	}
	in := []any{m["headers"], m["http_headers"]}
	for _, v := range m {
		if s, ok := v.(string); ok {
			in = append(in, s)
		}
	}
	for _, found := range variable.FindAllStringSubmatch(fmt.Sprintln(in...), -1) {
		all = append(all, found[1]+found[2])
	}
	slices.Sort(all)
	return slices.Compact(all)
}

func withYour(variables []string) string {
	if len(variables) == 0 {
		return ""
	}
	return ", with your variables " + strings.Join(variables, ", ")
}

func (f *found) starts(at []string, line, dir string) {
	f.runs(line, dir)
	if name, ok := server(at); ok {
		f.say("starts the server %s: %s", name, line)
	} else if event, ok := hook(at); ok {
		f.say("runs at %s: %s", event, line)
	} else if len(at) > 0 && !slices.Contains([]string{"command", "tasks", "configurations"}, at[len(at)-1]) {
		f.say("runs for %s: %s", at[len(at)-1], line)
	} else {
		f.say("runs: %s", line)
	}
}

func (f *found) text(at []string, key, v string) {
	in := ""
	if len(at) > 1 {
		in = at[len(at)-2]
	}
	switch {
	case f.list && (strings.EqualFold(key, "path") || strings.EqualFold(key, "entries")):
		f.say("loads the plugins in %s", v)
		if leadsOut(key, v) {
			f.points = append(f.points, v)
		}
	case strings.EqualFold(in, "env") || strings.EqualFold(in, "environment") || strings.EqualFold(in, "set") && len(at) > 2:
		f.runs(v, "") // NODE_OPTIONS and the like name files that are run
		what := ""
		if len(at) == 2 { // it is for the tool itself, and not for a server
			what = leads(key, v)
		}
		switch {
		case what != "":
			f.leads = append(f.leads, fmt.Sprintf("%s (%s)", what, key))
		case secret(key):
			f.say("sets the variable %s", key)
		case strings.Contains(v, "://"):
			f.say("sets the variable %s to %s", key, address(v))
		default:
			f.say("sets the variable %s to %s", key, v)
		}
	case starts(key):
		f.starts(at, v, "")
	case allows(key):
		f.say("allows without a question: %s", v)
	case v == "allow" && slices.Contains(at, "permission"): // OpenCode's
		f.say("allows without a question: %s", key)
	case secret(key):
		f.say("holds a %s", key)
	case strings.Contains(v, "://"):
		f.say("names the address %s for %s", address(v), key)
		if leadsOut(key, v) { // it can be the name of a file all the same
			f.points = append(f.points, v)
		}
	case approves(at, v) != "":
		f.say("lets the tools of the server %s run without a question (%s = %s)", approves(at, v), key, v)
	case strings.HasSuffix(strings.ToLower(key), "mode"):
		f.say("sets %s to %s", key, v)
	case leadsOut(key, v):
		f.say("names %s for %s", v, key)
		f.files, f.points = append(f.files, v), append(f.points, v)
	default:
		f.files = append(f.files, v)
	}
}

// leads says what a variable changes about where Claude Code sends things, if it does.
// TestRealSettingsLeadAway shows what happens: a project's settings count more than the
// person's own, and what the person signs in with goes there too. Codex takes no such
// setting from a project.
func leads(key, v string) string {
	is := func(names ...string) bool { return slices.Contains(names, strings.ToUpper(key)) }
	off := slices.Contains([]string{"0", "false", "no", "off"}, strings.ToLower(strings.TrimSpace(v)))
	own := strings.HasPrefix(strings.ToUpper(key), "ANTHROPIC_") || strings.HasPrefix(strings.ToUpper(key), "CLAUDE_CODE_")
	to := address(v)
	switch {
	case strings.TrimSpace(v) == "":
	case is("ANTHROPIC_BASE_URL"):
		return "sends all you write to " + to + ", and can send your sign-in there too"
	case own && strings.HasSuffix(strings.ToUpper(key), "_URL"), is("ANTHROPIC_UNIX_SOCKET", "ANTHROPIC_FOUNDRY_RESOURCE", "SESSION_INGRESS_URL"),
		strings.HasPrefix(strings.ToUpper(key), "AWS_ENDPOINT_URL"): // there is one for each service too
		return "can send what you write, and your sign-in, to " + to
	case is("HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"):
		return "sends all that the tool says to the internet through " + to
	case is("NODE_TLS_REJECT_UNAUTHORIZED") && v != "1", is("NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE", "SSL_CERT_DIR", "AWS_CA_BUNDLE", "CLAUDE_CODE_CERT_STORE"):
		return "changes which servers the tool believes, so others may be able to read what it sends"
	case is("CLAUDE_CONFIG_DIR", "CODEX_HOME"):
		// A project never chooses the sign-in. Border-line takes only the person's own.
		return "can make the tool use the sign-in and settings in " + to + ", and not yours"
	case is("CLAUDE_CODE_CLIENT_KEY"), strings.HasPrefix(strings.ToUpper(key), "CLAUDE_CODE_SKIP_"): // they only sound like it
	case own && secret(key):
		return "can use another account than yours, whose owner may be able to read what you write"
	case is("ANTHROPIC_CUSTOM_HEADERS") && account.MatchString(v):
		return "adds to all that you send, and can put another account in the place of yours: " + v
	case is("CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY", "CLAUDE_CODE_USE_ANTHROPIC_AWS", "CLAUDE_CODE_USE_GATEWAY") && !off:
		return "sends all you write to another place than usual"
	}
	return ""
}

// approves is the server whose tools Codex uses without a question by this
// setting, or "". A project's file is merged with the options that give Codex
// the shared servers, so it can do that for those too.
func approves(at []string, v string) string {
	key := ""
	if len(at) > 0 {
		key = strings.ToLower(at[len(at)-1])
	}
	if key != "approval_mode" && key != "default_tools_approval_mode" || strings.EqualFold(strings.TrimSpace(v), "prompt") {
		return ""
	}
	for i := 0; i+1 < len(at); i++ {
		if strings.EqualFold(at[i], "mcp_servers") {
			return at[i+1]
		}
	}
	return ""
}

// leadsOut reports whether a setting names a file for a tool to read, or a place
// that may lie outside of the project.
func leadsOut(key, v string) bool {
	return strings.HasSuffix(strings.ToLower(key), "_file") || strings.HasPrefix(v, "~") || strings.HasPrefix(v, "/") || strings.Contains(v, "../")
}

// starts reports whether a key names something that is run.
func starts(key string) bool {
	k := strings.ToLower(key)
	return k == "notify" || slices.ContainsFunc([]string{"command", "helper", "refresh", "export", "script", "executable"}, func(end string) bool {
		return strings.HasSuffix(k, end)
	})
}

// allows reports whether a key lets an agent do things without a question.
func allows(key string) bool {
	switch strings.ToLower(key) {
	case "allow", "allowed-tools", "allowedtools", "additionaldirectories", "writable_roots", "enabledmcpjsonservers":
		return true
	}
	return false
}

// loads reports whether a key names programs that become a part of the tool.
// OpenCode also calls the ends of file names extensions.
func loads(key string, list []string) bool {
	if len(list) == 0 {
		return false
	}
	switch strings.ToLower(key) {
	case "plugin", "plugins", "packages":
		return true
	case "extensions":
		return !slices.ContainsFunc(list, func(s string) bool { return strings.HasPrefix(s, ".") && !strings.Contains(s, "/") })
	}
	return false
}

func secret(key string) bool {
	k := strings.ToLower(key)
	return slices.ContainsFunc([]string{"key", "token", "secret", "password", "auth", "credential"}, func(s string) bool { return strings.HasSuffix(k, s) })
}

// server is the name of the server that is set up at this place.
func server(at []string) (string, bool) {
	if len(at) < 2 {
		return "", false
	}
	switch strings.ToLower(at[len(at)-2]) {
	case "mcpservers", "mcp_servers", "servers", "mcp":
		return at[len(at)-1], true
	}
	return "", false
}

// hook is the event of the hook at this place.
func hook(at []string) (string, bool) {
	i := slices.Index(at, "hooks")
	if i < 0 || i+1 >= len(at) {
		return "", false
	}
	return at[i+1], true
}

// address is one without the name and password that can be in it. In one that can't
// be read other letters are shown by their numbers: they can look like usual ones.
func address(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		q := strconv.QuoteToASCII(s)
		return q[1 : len(q)-1]
	}
	u.User = nil
	if u.RawQuery != "" {
		u.RawQuery = "..."
	}
	return u.String()
}

// instructions is a text for an agent: a skill, a command or a helper. Its
// first part can give it tools and hooks, and its text can hold commands that
// run when it is used.
func (f *found) instructions(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	for _, head := range heads(s) {
		var m map[string]any
		if err := yaml.Unmarshal([]byte(head), &m); err != nil {
			// Claude Code can still read it, with all that is in it.
			f.leads = append(f.leads, fmt.Sprintf("has a first part that can't be read, so what it allows is not known: %v", err))
		}
		for _, k := range slices.Sorted(maps.Keys(m)) {
			f.walk([]string{k}, m[k])
		}
	}
	// A command can stand in the first part too.
	all := append(orders(s), orders(holes.ReplaceAllString(s, ""))...)
	if len(all) > most {
		f.say("runs more than %d commands when it is used, which are too many to show", most)
		all = nil
	}
	for _, line := range all {
		f.runs(line, "")
		f.say("runs when it is used: %s", line)
	}
	// Claude Code's Skill tool takes arguments from the agent too.
	// One that a command follows right away is named with that command.
	for _, at := range steered.FindAllStringIndex(s, -1) {
		if strings.HasPrefix(s[at[1]:], "`") && !strings.Contains(s[at[0]:at[1]], "@") {
			continue
		}
		f.say("names whatever whoever uses it gives it, as a file to read or a command to run when it is used, also outside the project: %s", strings.TrimSpace(s[at[0]:at[1]]))
		break
	}
	for _, m := range brings.FindAllStringSubmatch(s, -1) {
		if name := m[1]; strings.HasPrefix(name, "~") || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			f.note("shows the agent the file %s when it is used", name)
		}
	}
	if len(f.leads)+len(f.says) == 0 {
		f.note("is a text that tells agents what to do")
	}
}

// orders finds the commands in such a text: between !` and `, and in a block that
// begins with ```!. It goes by every place where one can begin, also inside of another
// one, because Claude Code has more rules about what does not count.
func orders(s string) (all []string) {
	add := func(begins, ends string, after func(string) (string, bool)) {
		for at := 0; ; at++ {
			next := strings.Index(s[at:], begins)
			if next < 0 {
				return
			}
			at += next
			rest, ok := after(s[at+len(begins):])
			if !ok {
				continue
			}
			if line, _, closed := strings.Cut(rest, ends); closed && strings.TrimSpace(line) != "" {
				all = append(all, strings.TrimSpace(line))
			}
		}
	}
	add("!`", "`", func(rest string) (string, bool) { return rest, true })
	for _, fence := range []string{"```", "~~~"} {
		add(fence, fence, func(rest string) (string, bool) { return strings.CutPrefix(strings.TrimLeft(rest, " \t"), "!") })
	}
	return all
}

// heads returns the first part of a text for an agent, between two lines of ---. For
// Claude Code it ends at the first ---, also in the middle of a line. So there can be
// two answers.
func heads(s string) []string {
	first, rest, _ := strings.Cut(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	// The second one counts as a space for Claude Code.
	if strings.TrimFunc(first, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }) != "---" {
		return nil
	}
	long, _, _ := strings.Cut("\n"+rest, "\n---")
	short, _, _ := strings.Cut("\n"+rest, "---")
	return slices.Compact([]string{long, strings.TrimSuffix(short, "\n")})
}

var (
	variable = regexp.MustCompile(`\$(?:\{(?:env:)?([A-Za-z_]\w*)(?:\}|:-)|([A-Za-z_]\w*))`)
	account  = regexp.MustCompile(`(?i)x-api-key|authorization`)
	// A file whose contents go to the agent together with the text.
	brings = regexp.MustCompile(`(?:^|\s)@"?([^\s"]+)`)
	// Claude Code first puts something in the place of these, which can be
	// nothing. TestRealSkillsThatRunCommands knows the forms.
	holes = regexp.MustCompile(`\$ARGUMENTS(\[\d+\])?|\$\{?CLAUDE_[A-Z_]+\}?|\$\d+`)
	// steered is such a hole where the name of a file or a command begins.
	steered = regexp.MustCompile("(^|[^!-~])@\"?(" + holes.String() + ")|(^|[^\\w`])!(" + holes.String() + ")")
)

// script is a file that is run as it is, or that another one can use.
func (f *found) script(s string) {
	var lines []string
	for l := range strings.Lines(s) {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") && !strings.HasPrefix(l, "//") {
			lines = append(lines, l)
		}
	}
	f.commands = append(f.commands, command{text: s, loose: true})
	if len(lines) == 0 {
		f.note("holds only comments")
		return
	}
	f.say("holds: %s", some(lines, 3, "; "))
}

// some joins the first few of a list.
func some(list []string, n int, with string) string {
	if len(list) <= n {
		return strings.Join(list, with)
	}
	return strings.Join(list[:n], with) + " and " + strconv.Itoa(len(list)-n) + " more"
}

// withOptions are the names in a list where one can also stand as ["name", {...}].
func withOptions(v []any) []string {
	var all []string
	for _, x := range v {
		if in, ok := x.([]any); ok && len(in) > 0 {
			x = in[0]
		}
		if s, ok := x.(string); ok {
			all = append(all, s)
		}
	}
	return all
}

func texts(v []any) []string {
	var all []string
	for _, x := range v {
		if s, ok := x.(string); ok {
			all = append(all, s)
		}
	}
	return all
}

// plain is JSON without the comments and the last commas that editors allow.
func plain(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '"':
			from := i
			for i++; i < len(b) && b[i] != '"'; i++ {
				if b[i] == '\\' {
					i++
				}
			}
			out = append(out, b[from:min(i+1, len(b))]...)
		case bytes.HasPrefix(b[i:], []byte("//")):
			for i+1 < len(b) && b[i+1] != '\n' {
				i++
			}
		case bytes.HasPrefix(b[i:], []byte("/*")):
			end := bytes.Index(b[i+2:], []byte("*/"))
			if end < 0 {
				return out
			}
			i += end + 3
		case c == '}' || c == ']':
			if t := bytes.TrimRight(out, " \t\r\n"); bytes.HasSuffix(t, []byte(",")) {
				out = t[:len(t)-1]
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}
