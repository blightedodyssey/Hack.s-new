// Package promise tells from an orchestrator's answer whether it announces
// work. An answer that does, from a turn that started nothing, is an empty
// promise: when the turn is over, nothing goes on by itself.
//
// It only knows common English wordings. What it doesn't recognize counts as
// an ordinary answer, and when it is in doubt it takes the answer for one.
package promise

import (
	"regexp"
	"slices"
	"strings"
)

// Kind is what an answer announces.
type Kind int

const (
	None Kind = iota
	Work      // that something happens now, or has begun already
	Asks      // the same, but it asks the person whether or when to begin
)

// maxAnswer is how much of an answer is read, in bytes. The window waits for
// this, and nobody announces work in more words.
const maxAnswer = 16 << 10

const (
	// me begins what someone says about themselves, up to the verb. A "not"
	// in between keeps it from matching, and so does "I'd".
	me = `\b(?:i'll|i will|i'm going to|i am going to|i'm about to|i am about to|let me|let's|let us)` + soon
	us = `\b(?:i'll|i will|i'm going to|i am going to|i'm about to|i am about to|let me|let's|let us|we'll|we will)` + soon

	soon  = `(?: (?:now|then|also|first|next|just|quickly|immediately|directly|right away|again|both|be|go ahead and|go and|proceed to|try to))* `
	did   = `(?:\b(?:i've|i have|i|we've|we have|we)(?: (?:now|just|already|also|both|successfully|gone ahead and|went ahead and))* |^)`
	am    = `\b(?:i'm|i am|we're|we are)(?: (?:now|already|just|also|currently))* `
	eager = `^(?:(?:ok|okay|great|sure|alright|right|perfect|got it|understood|good|sounds good|yes|done)(?:[,.!:;]| [–—-])? )?(?:now )?`

	start    = `(?:start|launch|spin up|spawn|kick off|fire up|delegate|dispatch|hand out)(?:ing)?`
	starting = `(?:starting|launching|spinning up|spawning|kicking off|firing up|delegating|dispatching|handing out)`
	started  = `(?:started|launched|spun up|spawned|kicked off|fired up|delegated|dispatched|handed out)`

	model = `(?:claude|chatgpt|codex|sonnet|opus|haiku|fable|gpt\S*)\b`
	hired = `(?:threads?|(?:sub-?)?agents?|t\d+)\b`
	agent = `(?:` + hired + `|` + model + `)`
	some  = `(?:\d+|one|two|three|four|five|six)`
	near  = `\b[^.?!]{0,80}?\b`
	// them is what someone starts: threads, or a word for them.
	them = `(?:` + near + agent + `| (?:(?:up|off|all|both|the) )*(?:it|this|that|them|these|those|both|all|` + some + `)\b)`
)

var (
	// It says in so many words that it starts threads.
	starts = regexp.MustCompile(us + start + them +
		`|` + us + `(?:kick|spin|fire) (?:\w+ ){1,3}(?:off|up)\b` +
		`|(?:` + eager + `|` + am + `)` + starting + them +
		`|` + us + `(?:call|use|invoke|run)(?:ing)?` + near + `start threads\b` +
		`|(?:` + eager + `|` + am + `)(?:calling|using|invoking) (?:the )?(?:tool )?start threads\b`)
	// It gives work to others in other words.
	hands = regexp.MustCompile(me + `(?:have|ask|get|let) (?:\w+ ){0,4}?` + agent +
		`|` + us + `(?:open|create|set up|run|use|bring in) (?:\w+ ){0,4}?` + hired +
		`|` + us + `(?:hand|assign|send|give|pass)` + near + `to (?:\w+ ){0,3}?` + agent +
		`|` + us + `(?:assign|give) (?:\w+ )?` + agent +
		`|` + us + `put (?:\w+ ){0,2}?` + agent + ` on\b` +
		`|` + us + `(?:split|divide|distribute)` + near + `(?:threads|agents|(?:work)?streams|in parallel)\b` +
		`|(?:` + eager + `|` + am + `)(?:handing|assigning|giving)` + near + agent +
		`|(?:` + eager + `|` + am + `)splitting` + near + `(?:threads|agents)\b` +
		`|(?:` + eager + `|` + am + `)running (?:the |both |all |` + some + ` )+(?:\w+ ){0,2}?` + hired +
		`|` + am + `(?:asking|getting|having) (?:\w+ ){0,4}?` + agent)
	// But that is about what they do already.
	waits = regexp.MustCompile(`\b(?:finish|finished|time|reports?|results?|summary|find|found|findings)\b`)
	// It goes on with something itself.
	goes = regexp.MustCompile(me + `(?:start|begin|look|take a (?:quick |closer )?look|have a (?:quick |closer )?look|check|read|review|run|fix|work|inspect|explore|investigate|examine|dig|split|plan|implement|write|create|prepare|compare|find|search|analy[sz]e|go through|map|draft|build|test|verify|proceed|continue|handle|tackle|take care|coordinate|orchestrate|get (?:started|going|to work|on it|it done|this done|that done)|do (?:it|that|this|so))\b` +
		`|^(?:(?:i'm |i am )?on it|will do|right away|consider it done|(?:i'm |i am )?working on (?:it|this|that)|(?:i'm |i am )?doing (?:it|that|this|so) now|(?:just )?(?:give me )?(?:a|one) (?:moment|minute|second))\b`)
	// Or it only leads over to what the answer says.
	leads = regexp.MustCompile(`^(?:let me|let's|let us)\b`)
	tells = regexp.MustCompile(`: |:$|\b(?:antigravity|prompt|you can)\b`)

	// It says that others have begun.
	begun = regexp.MustCompile(did + started + `(?:` + them + `|:)` +
		`|` + did + `(?:created|set up|opened) (?:\w+ ){0,4}?` + hired +
		`|` + did + `asked ` + agent + ` to\b` +
		`|` + did + `(?:assigned|handed|given)` + near + `to (?:\w+ ){0,3}?` + agent +
		`|^(?:` + eager + `)?(?:the |your |both |all |these |` + some + ` |new )*` + hired + `(?: (?:is|are|have been|has been|will be))?(?: (?:now|both|all|already|currently|just|being|off and|up and))* (?:running|working|started|launched|active|queued|created|underway|under way|at work|on it|in progress|kicked off|spun up)` +
		`(?: (?:now|already|in parallel|side by side|in the background|on (?:it|this|that|them|your \w+)|and\b.*))*[.!]*(?:$|[,;:])` +
		`|^` + model + ` is (?:now |already |currently )*(?:working on|at work)\b` +
		`|^(?:the )?work (?:is|has) (?:now |already )?(?:underway|under way|in progress|started|begun)\b`)
	over = regexp.MustCompile(`\b(?:done|finished|complete|completed|earlier|before|ago)\b`)

	// It lists threads. A line of a table has no colon, but names a model.
	lists = regexp.MustCompile(`^(?:\d+[.)] ?)?(?:thread|agent) ?(?:(?:\d+|[a-h])\b ?)?(?:[:(–—-]|` + near + model + `)` +
		`|^(?:\d+[.)] ?)?t\d+ ?(?:[:(–—-]|` + near + model + `)` +
		`|(?:\b` + some + `|\bthese|\bthe following|^) ?(?:\w+ ){0,3}(?:threads|agents)\b[^.?!]*:$` +
		`|^(?:(?:the |my )?(?:plan|proposal|split)\b.{0,20} )?(?:(?:the|proposed|planned|` + some + `) )?(?:threads|agents)$` +
		`|^threads?(?: (?:title|task|model|agent|provider|goal|files?|status))+$`)
	// It knows that nothing runs.
	knows = regexp.MustCompile(`\b(?:start(?:ed|ing)?|launch(?:ed|ing)?) (?:nothing|no|none)\b|\bnothing (?:is|was|has been|has|gets|will be) (?:started|running)\b|\b(?:haven't|have not|didn't|did not|won't|will not) (?:start|launch)(?:ed)?\b|\b(?:plan only|(?:only|just) (?:a|the) plan)\b`)
	// It wrote the call down instead of making it.
	printed = regexp.MustCompile(`(?m)^[ \t>]*(?:[\w.` + "`" + `]*start_threads[` + "`" + `]?\s*[({]|\{\s*"threads"\s*:\s*\[)`)

	// The person has to do or say something first.
	first = regexp.MustCompile(`\b(?:if|once|when|whenever|after|unless|until|as soon as|from now on|next time|in future|in the future|always)\b`)
	since = regexp.MustCompile(`\b(?:if|once|when|whenever|after|unless|until|as soon as|from now on|next time|in future|in the future|later|always|but first)\b`)
	needs = regexp.MustCompile(`^(?:(?:please|just|first) )?(?:add|answer|choose|close|commit|confirm|give|keep|let me know|log|open|paste|pick|press|put|run|say|send|sign|tell|type|wait|write)\b`)
	// What comes after this is another thing that it will do.
	alsoDo = regexp.MustCompile(`(?:,|;| and| then)+ (?:then |will |i'll )*(?:report|tell|let|come|get back|update|summari[sz]e|send|review|check|compare|bring|share|wait|collect|merge|look|show)\b`)
	negate = regexp.MustCompile(`\b(?:no|not|none|nothing|never|neither|without|zero|before|if|once|when|until|unless)\b|n't\b`)

	// It asks if it may begin. Border-line does that itself, with a card.
	begins = regexp.MustCompile(`\bstart(?:\?| (?:now|them|it|this|these|those|both|all|the|an?|` + some + `|when|right away|immediately|on|work|working)\b)|\b(?:launch|begin|proceed|go ahead|kick (?:\w+ )?off|spin (?:\w+ )?up|hand (?:\w+ )?(?:out|over|off)|get (?:started|going))\b`)
	allow  = regexp.MustCompile(`\b(?:shall|should|may|can|could) (?:i|we)\b|\b(?:want|like|ready|ok|okay|good|happy|fine|when|now)\b`)
	choice = regexp.MustCompile(`\b(?:which|what|where|who|how|why)\b`)
	agrees = regexp.MustCompile(`^(?:so,? )?(?:(?:does|do|is|are) (?:this|that|these|it|the plan|everything|all)\b.*\b(?:look|sound|work|ok|okay|fine|good|right)\b.*|(?:sounds?|looks?|all) (?:good|ok|okay|right|fine).*|ok|okay|shall i|should i|ready|go|start|agreed|(?:do you )?agree|happy with (?:this|that|it).*)\?$`)
	word   = regexp.MustCompile(`\b(?:say (?:the word|go|yes|so|when)|(?:let me know|tell me) (?:when|if|once|whether)|give me (?:the|a|your) (?:go|green light|ok|yes)|(?:waiting|wait) for your (?:go|ok|yes|approval|word)|(?:once|if|when|as soon as) you(?:'re| are| have)? (?:confirm|approve|agree|say|ready|happy|give))`)
	// What it does doesn't wait for the answer to this.
	polite = regexp.MustCompile(`^(?:is there )?(?:anything|something) else\b|^(?:any|other) (?:questions|wishes|changes)\b`)

	fenced = regexp.MustCompile("(?ms)^[ \t]*(?:```|~~~).*?(?:^[ \t]*(?:```|~~~)[ \t]*$|\\z)")
	marks  = regexp.MustCompile("[*_`~|#>\\[\\]\"“”]+")
	lead   = regexp.MustCompile(`^(?:[-•‣+–—] )+`)
	spaces = regexp.MustCompile(`[ \t\r]+`)
	ends   = regexp.MustCompile(`[.?!…]+[)']*(?: |$)|\n+`)
)

// In tells what an answer announces. threads are the names of the threads that
// exist: what is said about those is news and not a promise. With plain, only
// what says in so many words that it starts threads counts. That is for when
// the orchestrator gets another turn anyway, or nobody would ask the person
// before a thread starts.
func In(answer string, threads []string, plain bool) Kind {
	if n := len(answer) - maxAnswer; n > 0 {
		answer = answer[n:] // what it does next stands at the end
	}
	if printed.MatchString(answer) {
		return Work
	}
	have := make([]string, len(threads))
	for i, t := range threads {
		have[i] = strings.TrimSpace(clean(t))
	}
	var work, plan, open, consent, none bool
	all := sentences(answer)
	for i, s := range all {
		none = none || knows.MatchString(s)
		if strings.HasSuffix(s, "?") {
			open = open || !polite.MatchString(s)
			consent = consent || agrees.MatchString(s) || begins.MatchString(s) && allow.MatchString(s) && !choice.MatchString(s)
			continue
		}
		if word.MatchString(s) {
			open, consent = true, true
		}
		if promised(starts, s) {
			work, plan = true, true
		}
		if plain {
			continue
		}
		if promised(hands, s) && !waits.MatchString(s) {
			work, plan = true, true
		}
		if slices.ContainsFunc(have, func(t string) bool { return names(s, t) }) {
			continue
		}
		if len(threads) == 0 && lists.MatchString(s) {
			plan = true
		}
		if at := begun.FindStringIndex(s); at != nil && !negate.MatchString(s[:at[1]]) && !over.MatchString(s) {
			return Work // whatever else it asks, this is not true
		}
		// "Let me explain." is no promise when the explanation follows.
		if left := len(all) - 1 - i; left == 0 || left == 1 && !leads.MatchString(s) {
			work = work || promised(goes, s) && !tells.MatchString(s)
		}
	}
	switch {
	case none && !work:
		return None
	case plan && consent:
		return Asks
	case !open && (plan || work):
		return Work
	}
	return None
}

// promised reports whether a sentence says that something happens, and not
// only under a condition.
func promised(what *regexp.Regexp, s string) bool {
	at := what.FindStringIndex(s)
	if at == nil || first.MatchString(s[:at[0]]) {
		return false
	}
	if before := strings.TrimRight(s[:at[0]], " "); strings.HasSuffix(before, " then") || needs.MatchString(before) {
		return false // "Put t1 into the project, then I'll go on."
	}
	rest := s[at[0]:]
	if cut := alsoDo.FindStringIndex(rest); cut != nil {
		rest = rest[:cut[0]]
	}
	return !since.MatchString(rest)
}

// clean puts a text into small letters, without its markdown.
func clean(s string) string {
	s = strings.NewReplacer("’", "'", "‘", "'").Replace(strings.ToLower(s))
	return spaces.ReplaceAllString(marks.ReplaceAllString(s, " "), " ")
}

// sentences are the sentences and lines of an answer, cleaned and without its
// code.
func sentences(answer string) []string {
	s := clean(fenced.ReplaceAllString(answer, "\n"))
	var out []string
	add := func(x string) {
		x = lead.ReplaceAllString(strings.TrimSpace(x), "")
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	from := 0
	for _, at := range ends.FindAllStringIndex(s, -1) {
		if number.MatchString(strings.TrimSpace(s[from:at[1]])) {
			continue // "1." begins a line of a list
		}
		add(s[from:at[1]])
		from = at[1]
	}
	add(s[from:])
	return out
}

var number = regexp.MustCompile(`^[-•+ ]*\d+\.$`)

// names reports whether a sentence is about a thread. Both are cleaned.
func names(s, thread string) bool {
	for from := 0; thread != ""; {
		i := strings.Index(s[from:], thread)
		if i < 0 {
			return false
		}
		i += from
		if !letter(s, i-1) && !letter(s, i+len(thread)) {
			return true
		}
		from = i + 1
	}
	return false
}

// letter reports whether there is a small letter or a digit at a place.
func letter(s string, i int) bool {
	return i >= 0 && i < len(s) && (s[i] >= 'a' && s[i] <= 'z' || s[i] >= '0' && s[i] <= '9' || s[i] >= 0x80)
}
