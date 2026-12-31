package page

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Source is what a page was made from.
type Source struct {
	// Read returns a file of the project by its name from the top, with slashes.
	Read func(name string) ([]byte, error)
	// Text is what the agent was given besides that: notes, a conversation or a
	// change. A page calls it "notes".
	Text string
}

// Report is what a check has found.
type Report struct {
	// Broken is why it can't be shown at all.
	Broken []string
	// Wrong is what doesn't fit the source, or does nothing on the page. It can be
	// shown, and says so.
	Wrong []string
	// Keys are places with something that looks like a key or a password. What it
	// is stands nowhere.
	Keys []string
	// Files are those that the page names, with a sum of what was in them.
	Files map[string]string
}

// most is how many things of one sort a report names.
const most = 12

// What a check may take, so that no page can hold up the window or fill the memory:
// how much of the project it reads, and how much text it compares, in bytes.
const (
	mostRead     = 16 << 20
	mostCompared = 64 << 20
)

// notes and guess are what a part can come from besides a file.
const (
	fromNotes = "notes"
	fromGuess = "guess"
)

// Check looks at a page. What it says about each thing is for the person and the
// agent alike.
func Check(raw []byte, src Source) Report {
	r := Report{Files: map[string]string{}}
	text := string(raw)
	switch {
	case len(raw) > Largest:
		r.Broken = append(r.Broken, "It is larger than 5 MB.")
		return r
	case strings.TrimSpace(text) == "":
		r.Broken = append(r.Broken, "The file is empty.")
		return r
	case !utf8.Valid(raw) || !strings.Contains(strings.ToLower(text), "<body") && !strings.Contains(strings.ToLower(text), "<!doctype html"):
		r.Broken = append(r.Broken, "The file is no HTML page.")
		return r
	}
	doc, err := parse(raw)
	if err != nil {
		r.Broken = append(r.Broken, "The file is no HTML page.")
		return r
	}
	c := &checking{src: src, report: &r, files: map[string][]string{}, ids: map[string]bool{}, toRead: mostRead, toCompare: mostCompared, said: map[string]bool{}}
	each(doc, func(n *html.Node) {
		if id, ok := attr(n, "id"); ok {
			c.ids[id] = true
		}
	})
	said := false
	each(doc, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if n.Data == "body" && n.Namespace == "" {
			said = strings.TrimSpace(textOf(n)) != ""
		}
		c.loads(n)
		c.source(n)
	})
	if !said {
		r.Broken = append(r.Broken, "There is nothing to read on the page.")
	}
	if Title(raw) == "" {
		c.wrong("The page has no title.")
	}
	if c.cited == 0 {
		c.wrong("No part of the page says where it comes from.")
	}
	r.Keys = keysIn(text)
	r.Broken, r.Wrong, r.Keys = few(r.Broken), few(r.Wrong), few(r.Keys)
	return r
}

// few leaves out what is there twice, and the end of a long list.
func few(list []string) []string {
	var out []string
	for _, s := range list {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if len(out) > most {
		out = append(out[:most:most], fmt.Sprintf("And %d more.", len(out)-most))
	}
	return out
}

type checking struct {
	src    Source
	report *Report
	files  map[string][]string // the lines of those that were read
	ids    map[string]bool
	cited  int
	said   map[string]bool // what is in the report already

	toRead, toCompare int  // what is left of mostRead and mostCompared
	over              bool // nothing is, so the sources are not looked at any more
}

func (c *checking) wrong(s string, v ...any)  { c.add(&c.report.Wrong, fmt.Sprintf(s, v...)) }
func (c *checking) broken(s string, v ...any) { c.add(&c.report.Broken, fmt.Sprintf(s, v...)) }

func (c *checking) add(list *[]string, s string) {
	if len(c.said) < 1000 && !c.said[s] {
		c.said[s] = true
		*list = append(*list, s)
	}
}

// spend takes n bytes off what a check may compare, and reports whether it may go on.
func (c *checking) spend(n int) bool {
	c.toCompare -= n
	return c.toCompare >= 0 || c.stop()
}

// stop ends the look at the sources. It says so on the page.
func (c *checking) stop() bool {
	if !c.over {
		c.over = true
		c.report.Wrong = append(c.report.Wrong, "")
		copy(c.report.Wrong[1:], c.report.Wrong)
		c.report.Wrong[0] = "The page names more than Border-line can check, so the rest of it is not checked."
	}
	return false
}

var (
	outside = regexp.MustCompile(`(?i)url\(\s*['"]?\s*([^'")\s]+)|@import\s+['"]([^'"]+)`)
	comment = regexp.MustCompile(`(?s)/\*.*?\*/`)
)

// loads finds what needs something that isn't in the file. The wall stops all of
// that anyway. This says it, so that the agent can put it into the file.
func (c *checking) loads(n *html.Node) {
	const only = "Everything has to be in the one file."
	switch n.Data {
	case "script":
		c.wrong("The page has a script of its own, which does not run. Use the attributes for what moves.")
	case "iframe", "frame", "object", "embed":
		c.broken("The page has another page in it (%s). %s", n.Data, only)
	case "link":
		if to, _ := attr(n, "href"); to != "" && !inside(to) {
			c.broken("The page loads %s. %s", cut(to), only)
		}
	case "style":
		c.styles(textOfStyle(n))
	}
	for _, a := range n.Attr {
		switch {
		case a.Key == "style":
			c.styles(a.Val)
		case strings.HasPrefix(a.Key, "on"):
			c.wrong("%s on <%s> does nothing. Use the attributes for what moves.", a.Key, n.Data)
		case n.Data == "a" || n.Data == "link" || n.Data == "script" || a.Key == "cite":
			// A link is shown as text.
		case slices.Contains(addresses, a.Key) && strings.TrimSpace(a.Val) != "" && !inside(a.Val) && n.Data != "form" && a.Key != "formaction":
			c.broken("The page loads %s. %s", cut(a.Val), only)
		}
	}
	for _, key := range []string{"data-open", "data-copy"} {
		if to, ok := attr(n, key); ok && !c.ids[strings.TrimPrefix(to, "#")] {
			c.wrong("%s names %s, and nothing on the page has that id.", key, cut(to))
		}
	}
}

func textOfStyle(n *html.Node) (s string) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		s += c.Data
	}
	return s
}

func (c *checking) styles(css string) {
	for _, m := range outside.FindAllStringSubmatch(comment.ReplaceAllString(css, ""), -1) {
		if to := m[1] + m[2]; !inside(to) {
			c.broken("The page loads %s. Everything has to be in the one file.", cut(to))
		}
	}
}

// source looks at what a part says about where it comes from.
func (c *checking) source(n *html.Node) {
	if c.over {
		return
	}
	from, has := attr(n, "data-from")
	quote, quotes := attr(n, "data-quote")
	if has {
		for one := range strings.SplitSeq(from, ";") {
			c.place(one)
		}
	}
	if quotes {
		if lines, ok := c.place(quote); ok {
			c.same(quote, textOf(n), lines)
		}
	}
	// A part of the page has to say it somewhere.
	if n.Data == "section" && n.Namespace == "" && !has && !quotes {
		found := false
		each(n, func(x *html.Node) {
			c.spend(16)
			_, a := attr(x, "data-from")
			_, b := attr(x, "data-quote")
			found = found || a || b
		})
		if !found {
			c.wrong("The part %q doesn't say where it comes from.", cut(strings.Join(strings.Fields(textOf(n)), " ")))
		}
	}
}

var place = regexp.MustCompile(`^(.+?)(?::(\d+)(?:-(\d+))?)?$`)

// place finds what a part names. The lines are those of the file or the notes, and
// nil when it is a guess.
func (c *checking) place(name string) (lines []string, ok bool) {
	name = strings.TrimSpace(name)
	if c.over || !c.spend(200) {
		return nil, false
	}
	switch name {
	case "":
		c.wrong("A part has an empty source.")
		return nil, false
	case fromGuess:
		c.cited++
		return nil, false
	case fromNotes:
		if c.src.Text == "" {
			c.wrong("A part says that it comes from notes, and there were none.")
			return nil, false
		}
		c.cited++
		return strings.Split(c.src.Text, "\n"), true
	}
	m := place.FindStringSubmatch(name)
	if m == nil {
		c.wrong("%s is no file and no line of one.", cut(name))
		return nil, false
	}
	file := path.Clean(m[1])
	all, there := c.files[file]
	if !there {
		text, err := c.src.Read(file)
		if c.toRead -= len(text); c.toRead < 0 {
			return nil, c.stop()
		}
		if err == nil {
			all = strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n"), "\n")
			c.report.Files[file] = sum(text)
		}
		c.files[file] = all
	}
	if all == nil {
		c.wrong("There is no file %s.", cut(m[1]))
		return nil, false
	}
	c.cited++
	if m[2] == "" {
		return all, true
	}
	first, err := strconv.Atoi(m[2])
	last := first
	if m[3] != "" && err == nil {
		last, err = strconv.Atoi(m[3])
	}
	if err != nil || first < 1 || last < first || last > len(all) {
		c.wrong("%s has %d lines, so there is no %s.", cut(m[1]), len(all), cut(strings.TrimPrefix(name, m[1]+":")))
		return nil, false
	}
	return all[first-1 : last], true
}

// same compares a quote with its source. Of the notes and of a whole file it may
// be a part. How far everything is moved in doesn't count, and neither do empty
// rows.
func (c *checking) same(name, quote string, lines []string) {
	n := len(quote)
	for _, l := range lines {
		n += len(l) + 1
	}
	if !c.spend(3 * n) {
		return
	}
	want := rows(strings.Split(quote, "\n"), "")
	switch {
	case len(want) == 0:
		c.wrong("The quote from %s is empty.", cut(name))
	case strings.TrimSpace(name) == fromNotes:
		// Of a change it can also be what was there before, or what is there after.
		if !c.within(want, rows(lines, "")) && !c.within(want, rows(lines, "+")) && !c.within(want, rows(lines, "-")) {
			c.wrong("A quote from the notes isn't in them: %q.", cut(want[0]))
		}
	case !c.within(want, rows(lines, "")), strings.Contains(name, ":") && len(want) != len(rows(lines, "")):
		c.wrong("The quote from %s is not what is there.", cut(name))
	}
}

// rows are those that say something. Of a change it takes one side, without the
// sign before each row, and leaves out those that begin with not.
func rows(lines []string, not string) (out []string) {
	for _, l := range lines {
		if not != "" {
			if strings.HasPrefix(l, not) {
				continue
			}
			l = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(l, "+"), "-"), " ")
		}
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// within reports whether all rows stand together somewhere.
func (c *checking) within(want, all []string) bool {
	for i := 0; i+len(want) <= len(all); i++ {
		n := 0
		for n < len(want) && want[n] == all[i+n] {
			n++
		}
		if n == len(want) {
			return true
		}
		if n > 0 && !c.spend(16*n) {
			return true // it isn't known
		}
	}
	return false
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// cut makes a text of the page short enough for a sentence.
func cut(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return s
}

// secrets are what keys and passwords look like.
var secrets = []struct {
	what string
	like *regexp.Regexp
}{
	{"a private key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY`)},
	{"a key for GitHub", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,})`)},
	{"a key for AWS", regexp.MustCompile(`\b(AKIA|ASIA)[A-Z0-9]{16}\b`)},
	{"a key for Google", regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{35}`)},
	{"a key for Slack", regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9-]{10,}`)},
	{"a key for a model", regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}`)},
	{"a signed token", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.`)},
	{"an address with a password", regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^\s/:@"'<>]+:[^\s/@"'<>]{3,}@`)},
	{"a password or key", regexp.MustCompile(`(?i)(password|passwd|secret|api[_-]?key|access[_-]?key|auth[_-]?token)["']?\s*[:=]\s*["']?[^\s"'<>&;,(){}$]{8,}`)},
}

// keysIn names the rows of a page with something that looks like a key.
func keysIn(text string) (out []string) {
	i := 0
	for row := range strings.Lines(text) {
		i++
		row = html.UnescapeString(row)
		for _, s := range secrets {
			// Code that only names a password has no number in it.
			if m := s.like.FindString(row); m != "" && (s.what != "a password or key" || strings.ContainsAny(m, "0123456789")) {
				out = append(out, fmt.Sprintf("Row %d of the page has what looks like %s.", i, s.what))
				break
			}
		}
	}
	return out
}
