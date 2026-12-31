// What a page can do. The agent asks for it with attributes, see helper.md in the
// pack of the mode. No text of the page is ever run or read as HTML here, and no
// address is taken from it. Without this script everything is still there to read.
(function () {
"use strict";
function all(sel, in_) { return Array.prototype.slice.call((in_ || document).querySelectorAll(sel)); }
function make(tag, text, to) { var e = document.createElement(tag); e.textContent = text; if (to) to.appendChild(e); return e; }
function button(text, to, does) { var b = make("button", text, to); b.type = "button"; b.addEventListener("click", does); return b; }
function byId(id) { return document.getElementById(String(id).replace(/^#/, "")); }

// A link inside the page.
document.addEventListener("click", function (e) {
  var a = e.target.closest && e.target.closest("a");
  if (!a) return;
  e.preventDefault();
  var to = byId(a.getAttribute("href") || "");
  if (!to) return;
  to.scrollIntoView(); to.setAttribute("tabindex", "-1"); to.focus();
});

// data-open="ID": a click shows that panel, and closes the others beside it.
all("[data-open]").forEach(function (b) {
  var panel = byId(b.getAttribute("data-open"));
  if (!panel) return;
  panel.hidden = !panel.hasAttribute("data-first");
  if (b.tagName !== "BUTTON") { b.setAttribute("tabindex", "0"); b.setAttribute("role", "button"); }
  b.setAttribute("aria-expanded", String(!panel.hidden));
  function flip() {
    var show = panel.hidden;
    all("[data-open]").forEach(function (o) {
      var p = byId(o.getAttribute("data-open"));
      if (!p || p.parentNode !== panel.parentNode) return;
      p.hidden = !(show && p === panel);
      o.setAttribute("aria-expanded", String(!p.hidden));
    });
    if (show) panel.scrollIntoView({ block: "nearest" });
  }
  b.addEventListener("click", flip);
  if (b.tagName !== "BUTTON") b.addEventListener("keydown", function (e) {
    if (e.key === "Enter" || e.key === " ") { e.preventDefault(); flip(); }
  });
});

// data-steps: its children are steps, one at a time.
all("[data-steps]").forEach(function (box) {
  var steps = Array.prototype.slice.call(box.children), at = 0;
  if (steps.length < 2) return;
  var row = document.createElement("nav"); row.className = "steps";
  var back = button("Back", row, function () { go(at - 1); });
  var dots = steps.map(function (s, i) {
    var d = button(String(i + 1), row, function () { go(i); });
    d.setAttribute("aria-label", "Step " + (i + 1)); return d;
  });
  var next = button("Next", row, function () { go(at + 1); });
  function go(n) {
    at = Math.max(0, Math.min(steps.length - 1, n));
    steps.forEach(function (s, i) { s.hidden = i !== at; });
    dots.forEach(function (d, i) { d.setAttribute("aria-current", String(i === at)); });
    back.disabled = at === 0; next.disabled = at === steps.length - 1;
  }
  row.addEventListener("keydown", function (e) {
    if (e.key === "ArrowRight") go(at + 1); else if (e.key === "ArrowLeft") go(at - 1); else return;
    e.preventDefault(); dots[at].focus();
  });
  box.parentNode.insertBefore(row, box);
  go(0);
});

// data-flip: one with data-side="before" and one with data-side="after".
all("[data-flip]").forEach(function (box) {
  var was = box.querySelector("[data-side=before]"), now = box.querySelector("[data-side=after]");
  if (!was || !now) return;
  var row = document.createElement("nav"); row.className = "steps";
  var both = [["Before", was], ["After", now]].map(function (x) { return button(x[0], row, function () { show(x[1]); }); });
  function show(side) {
    was.hidden = side !== was; now.hidden = side !== now;
    both[0].setAttribute("aria-pressed", String(side === was)); both[1].setAttribute("aria-pressed", String(side === now));
  }
  box.insertBefore(row, box.firstChild);
  show(was);
});

// copy puts a text into the clipboard. Only a click of the person can do that.
function copy(text, b) {
  var t = document.createElement("textarea"), said = b.textContent;
  t.value = text; t.className = "copied"; document.body.appendChild(t); t.select();
  var ok = false;
  try { ok = document.execCommand("copy"); } catch (e) { }
  if (ok) t.remove(); // or else it stays, to copy it by hand
  b.focus();
  b.textContent = ok ? "Copied" : "Copy it from the box at the end";
  setTimeout(function () { b.textContent = said; }, 2000);
}

// data-board: items with data-tags="one two" and a checkbox.
all("[data-board]").forEach(function (box) {
  var items = all("[data-item]", box), tags = [], on = "", hide = false;
  items.forEach(function (i) {
    (i.getAttribute("data-tags") || "").split(/\s+/).forEach(function (t) { if (t && tags.indexOf(t) < 0) tags.push(t); });
  });
  function tick(i) { return i.querySelector("input[type=checkbox]"); }
  var row = document.createElement("nav"); row.className = "steps";
  var list = [button("All", row, function () { on = ""; draw(); })].concat(tags.map(function (t) {
    return button(t, row, function () { on = on === t ? "" : t; draw(); });
  }));
  var done = null;
  if (items.some(tick)) {
    done = button("Hide what is ticked", row, function () { hide = !hide; draw(); });
    var b = button("Copy what is ticked", row, function () {
      copy(items.filter(function (i) { return tick(i) && tick(i).checked; }).map(function (i) {
        var h = i.querySelector("h1,h2,h3,h4,label") || i;
        return "- " + h.textContent.trim().replace(/\s+/g, " ");
      }).join("\n"), b);
    });
  }
  function draw() {
    items.forEach(function (i) {
      var has = (" " + (i.getAttribute("data-tags") || "") + " ").indexOf(" " + on + " ") >= 0;
      i.hidden = on !== "" && !has || hide && !!tick(i) && tick(i).checked;
    });
    list.forEach(function (b, n) { b.setAttribute("aria-pressed", String(n === 0 ? on === "" : tags[n - 1] === on)); });
    if (done) done.setAttribute("aria-pressed", String(hide));
  }
  box.addEventListener("change", draw);
  box.parentNode.insertBefore(row, box);
  draw();
});

// data-copy="ID": copies what that one says, or what is written in it.
all("button[data-copy]").forEach(function (b) {
  b.addEventListener("click", function () {
    var from = byId(b.getAttribute("data-copy"));
    if (from) copy("value" in from ? String(from.value) : from.innerText, b);
  });
});

// data-play: fields with a name, and what is worked out from them. calc reads a
// formula itself. It knows numbers, the names of the fields and these functions.
var known = { min: Math.min, max: Math.max, round: Math.round, floor: Math.floor, ceil: Math.ceil, abs: Math.abs, sqrt: Math.sqrt, sin: Math.sin, cos: Math.cos, log: Math.log, exp: Math.exp, pow: Math.pow };
function has(o, k) { return Object.prototype.hasOwnProperty.call(o, k); }
function calc(text, vals) {
  var parts = text.match(/\d+\.?\d*|\.\d+|[A-Za-z_]\w*|<=|>=|==|!=|&&|\|\||\S/g) || [], at = 0;
  function is(s) { if (parts[at] === s) { at++; return true; } return false; }
  function need(s) { if (!is(s)) throw new Error("no " + s); }
  function pick() {
    var c = level(0);
    if (!is("?")) return c;
    var a = pick(); need(":"); var b = pick();
    return c ? a : b;
  }
  var ops = [["||"], ["&&"], ["==", "!=", "<", ">", "<=", ">="], ["+", "-"], ["*", "/", "%"]];
  function level(n) {
    if (n === ops.length) return one();
    var a = level(n + 1);
    while (ops[n].indexOf(parts[at]) >= 0) {
      var op = parts[at++], b = level(n + 1);
      switch (op) {
        case "||": a = a || b ? 1 : 0; break; case "&&": a = a && b ? 1 : 0; break;
        case "==": a = +(a === b); break; case "!=": a = +(a !== b); break;
        case "<": a = +(a < b); break; case ">": a = +(a > b); break;
        case "<=": a = +(a <= b); break; case ">=": a = +(a >= b); break;
        case "+": a += b; break; case "-": a -= b; break;
        case "*": a *= b; break; case "/": a /= b; break; case "%": a %= b; break;
      }
    }
    return a;
  }
  function one() {
    if (is("-")) return -one();
    if (is("!")) return one() ? 0 : 1;
    if (is("(")) { var v = pick(); need(")"); return v; }
    var p = parts[at++];
    if (p === undefined) throw new Error("it ends too early");
    if (/^[\d.]/.test(p)) return parseFloat(p);
    if (is("(")) {
      var args = [];
      if (!is(")")) { do args.push(pick()); while (is(",")); need(")"); }
      if (!has(known, p)) throw new Error("no " + p);
      return known[p].apply(null, args);
    }
    if (!has(vals, p)) throw new Error("no " + p);
    return vals[p];
  }
  var out = pick();
  if (at < parts.length) throw new Error("too much");
  return out;
}
var sets = ["x", "y", "width", "height", "cx", "cy", "r", "rx", "ry", "x1", "x2", "y1", "y2", "opacity"];
all("[data-play]").forEach(function (box) {
  var fields = all("input[name],select[name]", box);
  function worth(text, vals) { try { return calc(text, vals); } catch (e) { return NaN; } }
  function draw() {
    var vals = {};
    fields.forEach(function (f) { vals[f.name] = f.type === "checkbox" ? +f.checked : parseFloat(f.value); });
    all("[data-value]", box).forEach(function (o) {
      var v = worth(o.getAttribute("data-value"), vals), d = parseInt(o.getAttribute("data-digits") || "0", 10);
      o.textContent = isFinite(v) ? v.toLocaleString("en", { maximumFractionDigits: Math.max(0, Math.min(6, d || 0)) }) : "?";
    });
    all("[data-if]", box).forEach(function (o) { o.hidden = !worth(o.getAttribute("data-if"), vals); });
    all("[data-set]", box).forEach(function (o) {
      o.getAttribute("data-set").split(";").forEach(function (s) {
        var i = s.indexOf(":"), name = s.slice(0, i).trim(), v = i < 0 ? NaN : worth(s.slice(i + 1), vals);
        if (!isFinite(v)) return;
        if (name === "width%" || name === "height%") o.style[name.slice(0, -1)] = Math.max(0, Math.min(100, v)) + "%";
        else if (sets.indexOf(name) >= 0) o.setAttribute(name, String(v));
      });
    });
  }
  var was = fields.map(function (f) { return [f, f.value, f.checked]; });
  box.addEventListener("input", draw);
  if (fields.length) button("Back to the first values", box, function () {
    was.forEach(function (w) { w[0].value = w[1]; w[0].checked = w[2]; });
    draw();
  });
  draw();
});
})();
