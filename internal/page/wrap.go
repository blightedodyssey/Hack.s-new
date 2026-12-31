package page

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Look is the colors of a page. They are saved in it.
type Look struct {
	Bg, Raised, Edge, Text, Muted, Accent, Good, Warn color.Color
}

// About is what Border-line itself says about a page, above it.
type About struct {
	Title string
	Form  string
	From  string    // what it was made from
	Made  time.Time // and when
	Wrong []string  // what doesn't fit its source
	Look  Look
}

var (
	//go:embed base.css
	baseCSS string
	//go:embed around.css
	aroundCSS string
	//go:embed page.js
	pageJS string
)

// Wrap makes the file that the person opens: a page of Border-line's own, and in it
// the agent's, behind the wall.
func Wrap(raw []byte, about About) ([]byte, error) {
	was := raw
	for range 4 {
		doc, err := parse(was)
		if err != nil {
			return nil, err
		}
		clean(doc)
		now, err := render(doc)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(was, now) {
			was = now // what was taken out can leave something that reads in another way
			continue
		}
		head, body := find(doc, atom.Head), find(doc, atom.Body)
		if head == nil || body == nil {
			break
		}
		head.InsertBefore(holding(atom.Style, about.Look.css()+baseCSS), head.FirstChild)
		body.AppendChild(holding(atom.Script, pageJS))
		inner, err := render(doc)
		if err != nil {
			return nil, err
		}
		return around(string(inner), about), nil
	}
	return nil, errors.New("it can't be read as a page")
}

func render(doc *html.Node) ([]byte, error) {
	var out bytes.Buffer
	err := html.Render(&out, doc)
	return out.Bytes(), err
}

func holding(tag atom.Atom, text string) *html.Node {
	n := &html.Node{Type: html.ElementNode, Data: tag.String(), DataAtom: tag}
	n.AppendChild(&html.Node{Type: html.TextNode, Data: text})
	return n
}

func find(doc *html.Node, tag atom.Atom) (found *html.Node) {
	each(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Namespace == "" && n.DataAtom == tag && found == nil {
			found = n
		}
	})
	return found
}

// clean takes out what the wall would stop anyway. A page is nicer without, and a
// link that isn't there can't have its address looked up.
func clean(doc *html.Node) {
	each(doc, func(n *html.Node) {
		if n.Type == html.CommentNode {
			n.Parent.RemoveChild(n)
			return
		}
		if n.Type != html.ElementNode {
			return
		}
		if slices.Contains(dropped, n.Data) || leadsLater(n) {
			n.Parent.RemoveChild(n)
			return
		}
		if n.Data == "a" {
			asText(n)
		}
		n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool {
			return strings.HasPrefix(a.Key, "on") || slices.Contains(addresses, a.Key) && !inside(a.Val)
		})
	})
}

// around is the page of Border-line's own, which is the wall. It holds whatever
// inner is.
func around(inner string, about About) []byte {
	esc := html.EscapeString
	var out strings.Builder
	out.WriteString("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">\n")
	fmt.Fprintf(&out, "<meta http-equiv=\"Content-Security-Policy\" content=\"%s\">\n", inAttr(policy))
	out.WriteString("<meta http-equiv=\"x-dns-prefetch-control\" content=\"off\"><meta name=\"referrer\" content=\"no-referrer\">\n" +
		"<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&out, "<title>%s</title>\n<style>%s%s</style></head>\n<body><header>", esc(about.Title), about.Look.css(), aroundCSS)
	fmt.Fprintf(&out, "<b>%s</b> <span>%s, made from %s, %s</span>", esc(about.Title), esc(about.Form), esc(about.From), about.Made.Format("2 January 2006, 15:04"))
	if len(about.Wrong) > 0 {
		fmt.Fprintf(&out, "<details class=\"wrong\"><summary>Border-line checked it: %d that %s its source</summary><ul>", len(about.Wrong), map[bool]string{true: "doesn't fit", false: "don't fit"}[len(about.Wrong) == 1])
		for _, w := range about.Wrong {
			fmt.Fprintf(&out, "<li>%s</li>", esc(w))
		}
		out.WriteString("</ul></details>")
	}
	fmt.Fprintf(&out, "</header>\n<iframe title=\"%s\" sandbox=\"allow-scripts\" referrerpolicy=\"no-referrer\" srcdoc=\"%s\"></iframe>\n</body></html>\n", esc(about.Title), inAttr(inner))
	return []byte(out.String())
}

// inAttr is a text for an attribute in double quotes, as short as it can be: the
// person reads the file before it goes into their project.
func inAttr(s string) string { return strings.NewReplacer("&", "&amp;", `"`, "&quot;").Replace(s) }

// policy names no address, and one script. What isn't named falls back to 'none'.
// Frames are among that, so the page can't go anywhere else either.
var policy = func() string {
	sum := sha256.Sum256([]byte(pageJS))
	return "default-src 'none'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'" +
		"; style-src 'unsafe-inline'; img-src data:; font-src data:; media-src data:" +
		"; frame-src 'none'; connect-src 'none'; worker-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"
}()

// dropped are elements that could only run something, load something or lead away.
var dropped = []string{"script", "base", "link", "meta", "iframe", "frame", "frameset", "object", "embed", "applet", "portal", "fencedframe", "noscript"}

// addresses are attributes that can hold one.
var addresses = []string{"href", "src", "srcset", "imagesrcset", "poster", "data", "action", "formaction", "ping", "background", "cite", "longdesc", "manifest", "codebase", "archive", "profile", "usemap", "xlink:href"}

// inside reports whether an address stays in the page: a place in it, or something
// that it holds itself.
func inside(to string) bool {
	to = strings.ToLower(strings.TrimSpace(to))
	return strings.HasPrefix(to, "#") || strings.HasPrefix(to, "data:")
}

// leadsLater reports whether a part of a drawing gives a link its address later.
func leadsLater(n *html.Node) bool {
	return n.Namespace == "svg" && slices.ContainsFunc(n.Attr, func(a html.Attribute) bool {
		return strings.EqualFold(a.Key, "attributeName") && strings.Contains(strings.ToLower(a.Val), "href")
	})
}

// asText writes the address of a link that leads out of the page behind it, where
// it can be copied.
func asText(n *html.Node) {
	to, _ := attr(n, "href")
	if to = strings.TrimSpace(to); to == "" || strings.HasPrefix(to, "#") {
		return
	}
	n.Attr = slices.DeleteFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "href" })
	if n.Namespace == "" && !strings.Contains(textOf(n), to) {
		n.AppendChild(&html.Node{Type: html.TextNode, Data: " (" + to + ")"})
	}
}

// css has the colors as variables.
func (l Look) css() string {
	var out strings.Builder
	out.WriteString(":root{")
	for _, x := range []struct {
		name string
		c    color.Color
	}{{"bg", l.Bg}, {"raised", l.Raised}, {"edge", l.Edge}, {"text", l.Text}, {"muted", l.Muted}, {"accent", l.Accent}, {"good", l.Good}, {"warn", l.Warn}} {
		c := x.c
		if c == nil {
			c = color.Gray{0x80}
		}
		r, g, b, _ := c.RGBA()
		fmt.Fprintf(&out, "--%s:#%02x%02x%02x;", x.name, r>>8, g>>8, b>>8)
	}
	out.WriteString("}\n")
	return out.String()
}
