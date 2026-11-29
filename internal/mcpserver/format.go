package mcpserver

import (
	"bytes"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
)

// usd formats a non-negative amount: $1,234.56.
func usd(x float64) string {
	neg := x < 0
	s := commas(strconv.FormatFloat(math.Abs(x), 'f', 2, 64))
	if neg {
		return "-$" + s
	}
	return "$" + s
}

// usdSigned always shows the sign: +$71.82, -$8.65.
func usdSigned(x float64) string {
	if x < 0 {
		return usd(x)
	}
	return "+" + usd(x)
}

func commas(s string) string {
	intPart, frac, _ := strings.Cut(s, ".")
	if len(intPart) <= 3 {
		return s
	}
	var b strings.Builder
	pre := len(intPart) % 3
	if pre > 0 {
		b.WriteString(intPart[:pre])
	}
	for i := pre; i < len(intPart); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(intPart[i : i+3])
	}
	if frac != "" {
		b.WriteString("." + frac)
	}
	return b.String()
}

func pct(x float64) string { return fmt.Sprintf("%.0f%%", x*100) }

// num formats a config value compactly: integers stay integers, small
// fractions keep four significant digits, others keep four decimals.
func num(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	if math.Abs(f) < 1 {
		return strconv.FormatFloat(f, 'g', 4, 64)
	}
	return strconv.FormatFloat(math.Round(f*1e4)/1e4, 'f', -1, 64)
}

// val renders any JSON value for a one-line display.
func val(v any) string {
	switch x := v.(type) {
	case nil:
		return "none"
	case float64:
		return num(x)
	case float32:
		return num(float64(x))
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = val(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []string:
		return "[" + strings.Join(x, ", ") + "]"
	case map[string]any:
		keys := sortedKeys(x)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + "=" + val(x[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

var sparkRunes = []rune("▁▂▃▄▅▆▇█")

// sparkline draws values as a one-line bar chart.
func sparkline(xs []float64) string {
	if len(xs) == 0 {
		return ""
	}
	lo, hi := xs[0], xs[0]
	for _, x := range xs {
		lo, hi = math.Min(lo, x), math.Max(hi, x)
	}
	out := make([]rune, len(xs))
	for i, x := range xs {
		idx := 3
		if hi > lo {
			idx = int(math.Round((x - lo) / (hi - lo) * float64(len(sparkRunes)-1)))
		}
		out[i] = sparkRunes[idx]
	}
	return string(out)
}

// equityLine summarizes an equity curve: sparkline plus endpoints.
func equityLine(pts []EquityPoint) string {
	if len(pts) == 0 {
		return "no equity history"
	}
	xs := make([]float64, len(pts))
	for i, p := range pts {
		xs[i] = p.EquityUSD
	}
	first, last := pts[0], pts[len(pts)-1]
	return fmt.Sprintf("%s  %s (e%d) to %s (e%d)", sparkline(xs), usd(first.EquityUSD), first.Epoch, usd(last.EquityUSD), last.Epoch)
}

// table renders rows with aligned columns.
func table(header []string, rows [][]string) string {
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(header, "\t"))
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
	// tabwriter pads the last column too; trim trailing spaces per line.
	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-3])) + "..."
}

// humanize turns snake_case codes into words: consecutive losing epochs.
func humanize(s string) string { return strings.ReplaceAll(s, "_", " ") }

// shortModel maps claude-sonnet-5-5 to sonnet.
func shortModel(m string) string {
	parts := strings.Split(m, "-")
	if len(parts) >= 2 && parts[0] == "claude" {
		return parts[1]
	}
	return m
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// clock pulls HH:MM out of an ISO timestamp.
func clock(at string) string {
	if i := strings.IndexByte(at, 'T'); i >= 0 && len(at) >= i+6 {
		return at[i+1 : i+6]
	}
	return at
}

func day(at string) string {
	if len(at) >= 10 {
		return at[:10]
	}
	return at
}

// lineWriter accumulates text output.
type lineWriter struct{ b strings.Builder }

func (w *lineWriter) f(format string, args ...any) {
	fmt.Fprintf(&w.b, format, args...)
	w.b.WriteByte('\n')
}

func (w *lineWriter) blank() {
	if w.b.Len() > 0 && !strings.HasSuffix(w.b.String(), "\n\n") {
		w.b.WriteByte('\n')
	}
}

func (w *lineWriter) raw(s string) {
	w.b.WriteString(s)
	if !strings.HasSuffix(s, "\n") {
		w.b.WriteByte('\n')
	}
}

func (w *lineWriter) String() string { return strings.TrimRight(w.b.String(), "\n") }
