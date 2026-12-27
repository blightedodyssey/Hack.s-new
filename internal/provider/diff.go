package provider

import "strings"

// Diff compares two pieces of text line by line and returns lines starting
// with "-", "+" or " ". Long unchanged runs are cut to three lines.
func Diff(old, new string) string {
	a, b := split(old), split(new)
	// Without this, nothing would be shown when only the last line end changes.
	if old != "" && new != "" && strings.HasSuffix(old, "\n") != strings.HasSuffix(new, "\n") {
		const none = "\\ No line end here"
		if strings.HasSuffix(old, "\n") {
			b = append(b, none)
		} else {
			a = append(a, none)
		}
	}
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var out []string
	keep := func(ls []string) {
		for _, l := range ls {
			out = append(out, " "+l)
		}
	}
	keep(a[max(0, pre-3):pre])
	out = append(out, middle(a[pre:len(a)-suf], b[pre:len(b)-suf])...)
	keep(a[len(a)-suf : min(len(a), len(a)-suf+3)])
	return strings.Join(out, "\n")
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// middle finds the shortest change for small inputs. For big ones it lists
// all old lines, then all new ones, which is still correct.
func middle(a, b []string) []string {
	var out []string
	if len(a)*len(b) > 250_000 {
		for _, l := range a {
			out = append(out, "-"+l)
		}
		for _, l := range b {
			out = append(out, "+"+l)
		}
		return out
	}
	n, m := len(a), len(b)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			out = append(out, " "+a[i])
			i++
			j++
		case j == m || (i < n && lcs[i+1][j] >= lcs[i][j+1]):
			out = append(out, "-"+a[i])
			i++
		default:
			out = append(out, "+"+b[j])
			j++
		}
	}
	return out
}
