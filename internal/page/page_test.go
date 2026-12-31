package page

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func source(files map[string]string, text string) Source {
	return Source{Text: text, Read: func(name string) ([]byte, error) {
		if s, ok := files[name]; ok {
			return []byte(s), nil
		}
		return nil, errors.New("no such file")
	}}
}

func with(body string) []byte {
	return []byte("<!DOCTYPE html><html><head><title>T</title></head><body>" + body + "</body></html>")
}

func TestCheck(t *testing.T) {
	src := source(map[string]string{"a/b.go": "package b\n\nfunc F() bool {\n\treturn 1 < 2\n}\n"}, "- one\n-old row\n+new row\n three\n")
	const ok = `<section data-from="a/b.go:3-5"><p>x</p></section>`
	for name, x := range map[string]struct{ body, broken, wrong string }{
		"good":                  {ok, "", ""},
		"a quote":               {`<pre data-quote="a/b.go:3-5">func F() bool {` + "\n" + `return 1 &lt; 2` + "\n}</pre>", "", ""},
		"a quote with tags":     {`<pre data-quote="a/b.go:3"><b>func</b> F() bool {</pre>`, "", ""},
		"several":               {`<section data-from="a/b.go; notes; guess">x</section>`, "", ""},
		"a wrong quote":         {`<pre data-quote="a/b.go:3">func G() bool {</pre>`, "", "The quote from a/b.go:3 is not what is there."},
		"part of a quote":       {`<pre data-quote="a/b.go:3-5">func F() bool {</pre>`, "", "The quote from a/b.go:3-5 is not"},
		"an empty quote":        {`<pre data-quote="a/b.go:3"> </pre>x`, "", "is empty"},
		"no such file":          {`<section data-from="a/c.go">x</section>`, "", "There is no file a/c.go."},
		"no such line":          {`<section data-from="a/b.go:4-9">x</section>`, "", "a/b.go has 5 lines, so there is no 4-9."},
		"lines backwards":       {`<section data-from="a/b.go:4-2">x</section>`, "", "there is no 4-2"},
		"notes":                 {`<pre data-quote="notes">one</pre>`, "", ""},
		"a change":              {`<pre data-quote="notes">new row` + "\n" + `three</pre>`, "", ""},
		"what was there":        {`<pre data-quote="notes">old row` + "\n" + `three</pre>`, "", ""},
		"both at once":          {`<pre data-quote="notes">old row` + "\n" + `new row</pre>`, "", "isn't in them"},
		"not in the notes":      {`<pre data-quote="notes">four</pre>`, "", `A quote from the notes isn't in them: "four".`},
		"no source":             {`<p>x</p>`, "", "No part of the page says where it comes from."},
		"a part without one":    {ok + `<section>Made up</section>`, "", `The part "Made up" doesn't say where it comes from.`},
		"nothing to read":       {`<section data-from="guess"> </section>`, "There is nothing to read on the page.", ""},
		"a picture outside":     {ok + `<img src="more.png">`, "The page loads more.png.", ""},
		"a picture inside":      {ok + `<img src="data:image/png;base64,AA" alt="x">`, "", ""},
		"a style outside":       {ok + `<link rel="stylesheet" href="https://x.example/a.css">`, "The page loads https://x.example/a.css.", ""},
		"a font outside":        {ok + `<style>@font-face{src:url("//x.example/f")}</style>`, "The page loads //x.example/f.", ""},
		"an import":             {ok + `<style>@import 'x.css';</style>`, "The page loads x.css.", ""},
		"a style on something":  {ok + `<p style="background:url(x.png)">x</p>`, "The page loads x.png.", ""},
		"a frame":               {ok + `<iframe srcdoc="x"></iframe>`, "The page has another page in it (iframe).", ""},
		"a script":              {ok + `<script>x()</script>`, "", "The page has a script of its own"},
		"a handler":             {ok + `<button onclick="x()">x</button>`, "", "onclick on <button> does nothing."},
		"a link is only text":   {ok + `<a href="https://x.example/">x</a>`, "", ""},
		"opens nothing":         {ok + `<button data-open="q">x</button>`, "", "data-open names q, and nothing on the page has that id."},
		"a reference inside":    {ok + `<svg><use href="#a"/></svg>`, "", ""},
		"a reference elsewhere": {ok + `<svg><use xlink:href="x.svg#a"/></svg>`, "The page loads x.svg#a.", ""},
	} {
		r := Check(with(x.body), src)
		for _, y := range []struct {
			what string
			list []string
			want string
		}{{"broken", r.Broken, x.broken}, {"wrong", r.Wrong, x.wrong}} {
			if got := strings.Join(y.list, " | "); y.want == "" && got != "" || !strings.Contains(got, y.want) {
				t.Errorf("%s: %s: %q, not %q", name, y.what, got, y.want)
			}
		}
	}
	if r := Check(with(ok), src); len(r.Files) != 1 || len(r.Files["a/b.go"]) != 64 {
		t.Error(r.Files)
	}
	for text, want := range map[string]string{"": "empty", " \n": "empty", "# Notes": "no HTML page", "<html><body>\xff": "no HTML page", strings.Repeat("x", Largest+1): "larger than 5 MB"} {
		if r := Check([]byte(text), src); len(r.Broken) != 1 || !strings.Contains(r.Broken[0], want) {
			t.Errorf("%.10q: %v", text, r.Broken)
		}
	}
	if r := Check([]byte("<!doctype html><body data-from=guess>x"), src); !strings.Contains(strings.Join(r.Wrong, ""), "no title") {
		t.Error(r.Wrong)
	}
}

// What looks like a key is named by its place, and never shown.
func TestKeys(t *testing.T) {
	for _, key := range []string{"gh" + "p_" + strings.Repeat("aB3", 12), "AK" + "IA" + "ABCDEFGHIJKLMNOP", "-----BEGIN " + "RSA PRIVATE KEY-----", "sk" + "-" + strings.Repeat("a1", 12),
		`password: "` + `hunter2hunter2"`, "https://me:" + "secret99@x.example/", "API_KEY=" + "0123456789ab"} {
		r := Check(with("\n<p data-from=guess>"+strings.ReplaceAll(key, `"`, "&quot;")+"</p>"), Source{})
		if len(r.Keys) != 1 || !strings.HasPrefix(r.Keys[0], "Row 2 of the page has what looks like ") || strings.Contains(r.Keys[0], key) {
			t.Errorf("%q: %v", key, r.Keys)
		}
	}
	if r := Check(with("<p>password := strings.TrimSpace(text)</p><p>the secret: nobody knows</p>"), Source{}); len(r.Keys) != 0 {
		t.Error(r.Keys)
	}
}

// Wrap leaves nothing of the agent's that runs or names an address, also when the
// page is written so that it reads differently the second time.
func TestWrapTakesOut(t *testing.T) {
	for _, x := range []string{
		`<script>hostile</script>`, `<svg><script>hostile</script></svg>`, `<img src=x onerror=hostile>`, `<svg><a xlink:href="https://hostile/"><text>x</text></a></svg>`,
		`<svg><a><set attributeName="href" to="https://hostile/"/></a></svg>`, `<meta http-equiv=refresh content="0;url=https://hostile/">`, `<base href="https://hostile/">`,
		`<link rel=preconnect href="https://hostile/">`, `<iframe srcdoc="hostile"></iframe>`, `<form action="https://hostile/"><button formaction="https://hostile/">x</button></form>`,
		`<template><link rel=preconnect href="https://hostile/"></template>`, `<noscript><p title="</noscript><link rel=preconnect href=https://hostile/>"></noscript>`,
		`<math><mtext><table><mglyph><style><!--</style><link rel=preconnect href="https://hostile/">`, `<!-- hostile -->`,
		`<p>"></iframe><script>x</script>`,
	} {
		out, err := Wrap(with("<h1>Hello</h1>"+x), About{Title: `"><b>T`})
		if err != nil {
			t.Errorf("%s: %v", x, err)
			continue
		}
		s := string(out)
		if strings.Contains(s, "hostile") && !strings.Contains(x, "<style><!--") || strings.Count(s, "<script") != 1 || strings.Count(s, "</iframe") > 2 || strings.Contains(s, `"><b>T`) {
			t.Errorf("%s:\n%s", x, s[strings.Index(s, "<iframe"):])
		}
	}
	out, err := Wrap(with(`<a href="https://x.example/a?b=1&c=2">there</a> <a href="#p">here</a><p id=p>`), About{Wrong: []string{"<i>one</i>"}, From: "a & b"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"there (https://x.example/a?b=1&amp;amp;c=2)", `<a href=&quot;#p&quot;>here`, "1 that doesn't fit its source", "<li>&lt;i&gt;one&lt;/i&gt;</li>", "a &amp; b"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestShelf(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	p := New(now)
	p.Title, p.Dir = "T", dir
	for i := range 7 {
		if err := p.Add([]byte{byte('a' + i)}, []byte("w"), Version{Made: now, Files: map[string]string{"a": sum([]byte("1"))}}); err != nil {
			t.Fatal(err)
		}
	}
	all := List()
	if len(all) != 1 || len(all[0].Versions) != 5 || all[0].Now != 7 || all[0].Versions[0].N != 3 {
		t.Fatalf("%+v", all)
	}
	if _, err := os.Stat(p.Path(2)); err == nil {
		t.Error("an old version is still there")
	}
	if b, err := all[0].Raw(3); err != nil || string(b) != "c" {
		t.Errorf("%q %v", b, err)
	}
	if old := p.Stale(); len(old) != 0 {
		t.Error(old)
	}
	_ = os.WriteFile(filepath.Join(dir, "a"), []byte("2"), 0o600)
	if old := p.Stale(); len(old) != 1 || old[0] != "a" {
		t.Error(old)
	}
	for _, id := range []string{"", "..", "../sessions", p.ID + "/..", "x"} {
		if _, err := Load(id); err == nil {
			t.Errorf("%q was read", id)
		}
		if (&Page{ID: id}).Drop() == nil {
			t.Errorf("%q was thrown away", id)
		}
	}
	if err := p.Drop(); err != nil || len(List()) != 0 {
		t.Error(err)
	}
}

// Nothing outside of the project is read, and nothing that isn't a file.
func TestReader(t *testing.T) {
	dir, other := t.TempDir(), t.TempDir()
	for _, f := range []string{filepath.Join(other, "secret"), filepath.Join(dir, "a")} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(other, "secret"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	read, done := Reader(dir)
	defer done()
	for _, name := range []string{"link", "../" + filepath.Base(other) + "/secret", filepath.Join(other, "secret"), "/etc/passwd", "none"} {
		if b, err := read(name); err == nil {
			t.Errorf("%s: %q", name, b)
		}
	}
	if b, err := read("./"); err != nil || string(b) != "a\nlink" {
		t.Errorf("%q %v", b, err)
	}
}

// No page holds up the window for long, or fills the memory with one file.
func TestCheckHasAnEnd(t *testing.T) {
	big, reads := []byte(strings.Repeat("x\n", 1<<20)), 0
	src := Source{Read: func(string) ([]byte, error) { reads++; return big, nil }, Text: string(big)}
	for name, part := range map[string]string{
		"one file under many names": `<i data-from="%[2]sbig">x</i>`,
		"many quotes":               `<pre data-quote="big">y%[1]d</pre>`,
		"quotes that nearly fit":    `<pre data-quote="notes">` + strings.Repeat("x\n", 2000) + `%[1]d</pre>`,
	} {
		reads = 0
		var all strings.Builder
		for i := range 500 {
			fmt.Fprintf(&all, part, i, strings.Repeat("./", i))
		}
		begun := time.Now()
		r := Check([]byte("<!DOCTYPE html><title>t</title><body>"+all.String()), src)
		if took := time.Since(begun); took > 20*time.Second || reads > 1 {
			t.Errorf("%s: it took %v, and read the file %d times", name, took, reads)
		}
		if many := name != "one file under many names"; many != strings.Contains(strings.Join(r.Wrong, " "), "more than Border-line can check") {
			t.Errorf("%s: %q", name, r.Wrong)
		}
	}
	// Many large files are too much as well.
	var all strings.Builder
	for i := range 50 {
		fmt.Fprintf(&all, `<i data-from="big%d">x</i>`, i)
	}
	reads = 0
	if r := Check([]byte("<!DOCTYPE html><title>t</title><body>"+all.String()), src); reads > 9 || !strings.Contains(r.Wrong[0], "more than Border-line can check") {
		t.Errorf("%d files were read: %q", reads, r.Wrong)
	}
}

// Another window can't throw away a page that somebody is working on.
func TestAPageThatIsHeld(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	p := New(time.Now())
	if err := p.Add([]byte("x"), []byte("y"), Version{}); err != nil {
		t.Fatal(err)
	}
	let, err := p.Hold()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Drop(); err != ErrInUse || len(List()) != 1 {
		t.Error("it is gone", err)
	}
	let()
	if err := p.Drop(); err != nil || len(List()) != 0 {
		t.Error("it is still there", err)
	}
}
