// Package page has what Border-line does with a page that an agent wrote: it
// checks what the page says about its source, puts it behind a wall, and keeps it
// on a shelf that only the person can read. It knows no window and starts nothing.
//
// Such a page is text from an agent, so it can be hostile. Three things keep it
// from doing harm, and none of them looks for bad words in it:
//
//   - Wrap puts it in a frame with a sandbox: it can't open a window, send a form,
//     go to another address in the window, or read what other pages keep.
//   - The page around it has a content policy that names no address at all. The
//     frame inherits it, and can't get rid of it.
//   - No script of the agent's runs. The policy knows one script by its hash, which
//     is page.js, Border-line's own. What moves on a page is what that one can do,
//     and the agent asks for it with attributes. This is why: a script can't be
//     kept from naming an address, and Chromium looks up and calls an address
//     before it asks the policy. The name alone can carry a secret out.
//
// wall_test.go tries it in the browsers.
package page

import (
	"strings"

	"golang.org/x/net/html"
)

// File is what an agent has to call its page, at the top of its copy.
const File = "borderline-page.html"

// Largest is how big a page may be.
const Largest = 5 << 20

// Form is what a page can look like.
type Form struct {
	Key, Name string
	For       string // what it is good for, for the person
	Tell      string // what to make, for the agent
}

// Forms are all of them.
var Forms = []Form{
	{"map", "Map", "How the parts belong together. Click one to look inside.",
		"a map: the parts as boxes, with lines for what connects them, drawn with inline SVG. Each part has data-open, and its panel says what is inside it, what it does and what it needs."},
	{"walk", "Walk", "Step by step through what happens.",
		"a walk: one step after the other through what happens, with data-steps. Each step has one short sentence, the lines it is about, and what is different after it."},
	{"board", "Board", "A plan or notes, sorted, with ticks and filters.",
		"a board: the points sorted into a few columns, with data-board, ticks and tags."},
	{"beforeafter", "Before and after", "A change that you can flip.",
		"before and after: what was there and what is there now in the same place, with data-flip, and one short sentence about why for each part."},
	{"play", "Something to play with", "Move a value, see what happens.",
		"something to play with: a few sliders, and numbers and a drawing that change with them, with data-play. It starts with the values that the source has."},
}

// FormOf finds one by its key.
func FormOf(key string) (Form, bool) {
	for _, f := range Forms {
		if f.Key == key {
			return f, true
		}
	}
	return Form{}, false
}

// parse reads a page as a browser does. Whatever it is, there is a tree.
func parse(raw []byte) (*html.Node, error) {
	text := strings.ToValidUTF8(string(raw), "\uFFFD")
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\x00", "\uFFFD").Replace(text)
	return html.Parse(strings.NewReader(strings.TrimPrefix(text, "\uFEFF")))
}

// each runs f for every node, from the top. The next one is looked up first, so f
// may take its node out.
func each(n *html.Node, f func(n *html.Node)) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		each(c, f)
		c = next
	}
	f(n)
}

func attr(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key && a.Namespace == "" {
			return a.Val, true
		}
	}
	return "", false
}

// textOf is all that a node says, without scripts and styles.
func textOf(n *html.Node) string {
	var out strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			out.WriteString(n.Data)
		}
		if n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style") {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return out.String()
}

// Title is what a page calls itself, on one row, or "".
func Title(raw []byte) string {
	doc, err := parse(raw)
	if err != nil {
		return ""
	}
	title := ""
	each(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Namespace == "" && n.Data == "title" && title == "" {
			title = strings.Join(strings.Fields(textOf(n)), " ")
		}
	})
	return title
}
