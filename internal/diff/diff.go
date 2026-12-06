// Package diff computes a simple line diff (LCS). Config files are small, so
// O(n*m) is plenty.
package diff

import "strings"

type Op byte

const (
	Same Op = ' '
	Add  Op = '+'
	Del  Op = '-'
)

type Line struct {
	Op   Op
	Text string
}

func split(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func Lines(a, b string) []Line {
	x, y := split(a), split(b)
	n, m := len(x), len(y)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	out := make([]Line, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case x[i] == y[j]:
			out = append(out, Line{Same, x[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			out = append(out, Line{Del, x[i]})
			i++
		default:
			out = append(out, Line{Add, y[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, Line{Del, x[i]})
	}
	for ; j < m; j++ {
		out = append(out, Line{Add, y[j]})
	}
	return out
}

func Count(lines []Line) (add, del int) {
	for _, l := range lines {
		switch l.Op {
		case Add:
			add++
		case Del:
			del++
		}
	}
	return
}

// Unified returns only the changed lines plus context, as plain text.
func Unified(lines []Line, context int) string {
	keep := make([]bool, len(lines))
	for i, l := range lines {
		if l.Op != Same {
			for k := max(0, i-context); k <= min(len(lines)-1, i+context); k++ {
				keep[k] = true
			}
		}
	}
	var b strings.Builder
	skipped := false
	for i, l := range lines {
		if !keep[i] {
			skipped = true
			continue
		}
		if skipped {
			b.WriteString("  …\n")
			skipped = false
		}
		b.WriteByte(byte(l.Op))
		b.WriteByte(' ')
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	return b.String()
}
