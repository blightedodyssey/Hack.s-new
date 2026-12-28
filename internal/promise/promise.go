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
	me = `\b(?:i'll|i will|i'm going to|i am going to|i'm about to|i am about to|we'll|we will|let me|let's|let us)` +
		`(?: (?:now|then|also|first|next|just|quickly|immediately|directly|right away|again|both|go ahead and|go and|proceed to|try to))* `
	did   = `\b(?:i've|i have|i|we've|we have|we)(?: (?:now|just|already|also|both))* `
	am    = `\b(?:i'm|i am|we're|we are)(?: (?:now|already|just|also|currently))* `
	eager = `^(?:(?:ok|okay|great|sure|alright|right|perfect|got it|understood|good|yes|done)[,.!:]? )?(?:now )?`

	agent = `(?:threads?|(?:sub-?)?agents?|workers?|reviewers?|claude|chatgpt|codex|sonnet|opus|haiku|fable|gpt\S*)\b`
	they  = `(?:` + agent + `|(?:it|this|that|them|these|those|both|all|one|two|three|four|five|six|\d+)\b)`
	near  = `\b[^.?!]{0,80}?\b`
	some  = `(?:\d+|a|one|two|three|four|five|six|these|the following)`
)

var (
	// It hands out work, or is about to.
	hands = regexp.MustCompile(me + `(?:start|launch|spin up|spawn|kick off|fire up|delegate|dispatch|hand (?:out|over|off))` + near + they +
		`|` + me + `(?:open|create|set up|hand|assign|send|give|have|get|ask|let|put|use|run|bring in|pass|split|distribute)` + near + agent +
		`|(?:` + eager + `|` + am + `)(?:starting|launching|spinning up|spawning|kicking off|firing up|delegating|dispatching|handing|assigning)` + near + they)
	// It goes on with something itself.
	goes = regexp.MustCompile(me + `(?:start|begin|look|take a (?:quick |closer )?look|have a (?:quick |closer )?look|check|read|review|run|fix|work|inspect|explore|investigate|examine|dig|split|plan|implement|write|create|prepare|compare|find|search|analy[sz]e|go through|map|draft|build|test|verify|proceed|continue|handle|tackle|take care|coordinate|orchestrate|get (?:started|going|to work|on it|it done|this done|that done)|do (?:it|that|this|so))\b` +
		`|^(?:on it|will do|right away|consider it done|working on it)\b`)
	// It says that others have begun.
	begun = regexp.MustCompile(did + `(?:started|launched|spun up|spawned|kicked off|fired up|delegated|dispatched|assigned|handed|set up)` + near + they +
		`|\b(?:threads?|(?:sub-?)?agents?|workers?|claude|chatgpt|codex|both|they|all (?:two|three|four|five|six))\b[^.?!]{0,40}? (?:are|is|have been|has been|were|was)(?: (?:now|both|all|already|currently|just|being))* (?:running|working|started|launched|underway|under way|at work|on it|in progress|kicked off|spun up|up and running)\b` +
		`|\bthreads? (?:started|launched|running|underway|under way)\b`)
	// It lists threads.
	lists = regexp.MustCompile(`^(?:\d+[.)] ?)?(?:thread|agent|worker)(?: ?(?:\d+|[a-h])\b| ?[:–—-] )` +
		`|^(?:\d+[.)] ?)?t\d+\b` +
		`|\b` + some + ` (?:\w+ ){0,3}(?:threads|agents)\b[^.?!]*:$`)

	// The person has to do or say something first.
	first = regexp.MustCompile(`\b(?:if|once|when|whenever|after|unless|until|as soon as|from now on|next time|in future|in the future|always)\b`)
	since = regexp.MustCompile(`\b(?:if|once|when|whenever|after|unless|until|as soon as|from now on|next time|in future|in the future|later|always)\b`)
	// What comes after this is another thing that it will do.
	alsoDo = regexp.MustCompile(`(?:,|;| and| then)+ (?:then |will |i'll )*(?:report|tell|let|come|get back|update|summari[sz]e|send|review|check|compare|bring|share|wait|collect|merge|look|show)\b`)
	negate = regexp.MustCompile(`\b(?:no|not|none|nothing|never|neither|without|zero|before|if|once|when|until|unless)\b|n't\b`)

	// It asks if it may begin. harness does that itself, with a card.
	begins = regexp.MustCompile(`\b(?:start|launch|begin|proceed|go ahead|kick (?:\w+ )?off|spin (?:\w+ )?up|hand (?:\w+ )?(?:out|over|off)|get (?:started|going))\b`)
	allow  = regexp.MustCompile(`\b(?:shall|should|may|can|could) (?:i|we)\b|\b(?:want|like|ready|ok|okay|good|happy|fine|when|now)\b`)
	choice = regexp.MustCompile(`\b(?:which|what|where|who|how|why)\b`)
	agrees = regexp.MustCompile(`^(?:so,? )?(?:(?:does|do|is|are) (?:this|that|these|it|the plan|everything|all)\b.*\b(?:look|sound|work|ok|okay|fine|good|right)\b.*|(?:sounds?|looks?|all) (?:good|ok|okay|right|fine).*|ok|okay|shall i|should i|ready|go|agreed|(?:do you )?agree|happy with (?:this|that|it).*)\?$`)
	word   = regexp.MustCompile(`\b(?:say (?:the word|go|yes|so|when)|(?:let me know|tell me) (?:when|if|once|whether)|give me (?:the|a|your) (?:go|green light|ok|yes)|(?:waiting|wait) for your (?:go|ok|yes|approval|word)|(?:once|if|when|as soon as) you(?:'re| are| have)? (?:confirm|approve|agree|say|ready|happy|give))`)

	fenced = regexp.MustCompile("(?ms)^[ \t]*(?:```|~~~).*?(?:^[ \t]*(?:```|~~~)[ \t]*$|\\z)")
	marks  = regexp.MustCompile("[*_`~|#>\\[\\]\"“”]+")
	lead   = regexp.MustCompile(`^(?:[-•‣+–—] )+`)
	spaces = regexp.MustCompile(`[ \t\r]+`)
	ends   = regexp.MustCompile(`[.?!…]+[)']*(?: |$)|\n+`)
)

// In tells what an answer announces. threads are the names of the threads that
// exist: what is said about those is news and not a promise. With busy, some
// of them are at work, and the orchestrator gets another turn when they
// report. Then only a plain "I'll start a thread" counts.
func In(answer string, threads []string, busy bool) Kind {
	if n := len(answer) - maxAnswer; n > 0 {
		answer = answer[n:] // what it does next stands at the end
	}
	var work, plan, open, consent bool
	for _, s := range sentences(answer) {
		if strings.HasSuffix(s, "?") {
			open = true
			consent = consent || agrees.MatchString(s) || begins.MatchString(s) && allow.MatchString(s) && !choice.MatchString(s)
			continue
		}
		if word.MatchString(s) {
			open, consent = true, true
		}
		if promised(hands, s) {
			work, plan = true, true
		}
		if busy || slices.ContainsFunc(threads, func(t string) bool { return names(s, t) }) {
			continue
		}
		if lists.MatchString(s) {
			plan = true
		}
		if at := begun.FindStringIndex(s); at != nil && !negate.MatchString(s[:at[1]]) {
			return Work // whatever else it asks, this is not true
		}
		// "I'll sum it up:" only leads to what follows.
		work = work || !strings.HasSuffix(s, ":") && promised(goes, s)
	}
	switch {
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
	if before := strings.TrimRight(s[:at[0]], " "); strings.HasSuffix(before, " then") {
		return false // "Put t1 into the project, then I'll go on."
	}
	rest := s[at[0]:]
	if cut := alsoDo.FindStringIndex(rest); cut != nil {
		rest = rest[:cut[0]]
	}
	return !since.MatchString(rest)
}

// sentences are the sentences and lines of an answer, in small letters and
// without its markdown and code.
func sentences(answer string) []string {
	s := strings.NewReplacer("’", "'", "‘", "'").Replace(strings.ToLower(answer))
	s = marks.ReplaceAllString(fenced.ReplaceAllString(s, "\n"), " ")
	s = spaces.ReplaceAllString(s, " ")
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

// names reports whether a sentence is about a thread.
func names(s, thread string) bool {
	t := strings.ToLower(thread)
	for from := 0; t != ""; {
		i := strings.Index(s[from:], t)
		if i < 0 {
			return false
		}
		i += from
		if !letter(s, i-1) && !letter(s, i+len(t)) {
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
