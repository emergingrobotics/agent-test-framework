package bench

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
)

// cell aggregates the trials of one (case, contender) pair.
type cell struct {
	n, pass, harnessErr int
	frac                []float64
	timePass            []float64 // agent seconds of passing trials
	cost, tokens        []float64
	usageKnown          int
}

// add counts a trial. A trial with a harness error (bad key, botbrig failure,
// agent missing from the image) says nothing about the agent: it is excluded from
// every rate and only counted, the way the old harness excluded cloud-tainted runs.
func (c *cell) add(r Result) {
	if r.Error != "" {
		c.harnessErr++
		return
	}
	c.n++
	if r.Score.Pass {
		c.pass++
		c.timePass = append(c.timePass, r.AgentSec)
	}
	c.frac = append(c.frac, r.Score.Fraction())
	if r.Usage.Known {
		c.usageKnown++
		c.cost = append(c.cost, r.Usage.CostUSD)
		c.tokens = append(c.tokens, float64(r.Usage.Input+r.Usage.Output+r.Usage.CacheRead+r.Usage.CacheWrite))
	}
}

func (c *cell) rate() float64 {
	if c.n == 0 {
		return 0
	}
	return float64(c.pass) / float64(c.n)
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	t := 0.0
	for _, x := range xs {
		t += x
	}
	return t / float64(len(xs))
}

func fmtFrac(xs []float64) string {
	if len(xs) == 0 {
		return "–"
	}
	return fmt.Sprintf("%.2f", mean(xs))
}

func fmtSec(x float64) string {
	if math.IsNaN(x) {
		return "–"
	}
	return fmt.Sprintf("%.0fs", x)
}

// WriteReport renders a Markdown comparison of every contender across every case.
func WriteReport(w io.Writer, title string, rs []Result) {
	cases, conts := []string{}, []string{}
	seenC, seenK := map[string]bool{}, map[string]bool{}
	diff := map[string]string{}
	cells := map[[2]string]*cell{}
	totals := map[string]*cell{}
	runs := map[string]bool{}
	for _, r := range rs {
		runs[r.RunID] = true
		if !seenC[r.Case] {
			seenC[r.Case] = true
			cases = append(cases, r.Case)
			diff[r.Case] = r.Difficulty
		}
		if !seenK[r.Contender] {
			seenK[r.Contender] = true
			conts = append(conts, r.Contender)
			totals[r.Contender] = &cell{}
		}
		k := [2]string{r.Case, r.Contender}
		if cells[k] == nil {
			cells[k] = &cell{}
		}
		cells[k].add(r)
		totals[r.Contender].add(r)
	}
	rank := map[string]int{"easy": 0, "medium": 1, "hard": 2}
	sort.SliceStable(cases, func(i, j int) bool {
		if rank[diff[cases[i]]] != rank[diff[cases[j]]] {
			return rank[diff[cases[i]]] < rank[diff[cases[j]]]
		}
		return cases[i] < cases[j]
	})
	sort.Strings(conts)
	runList := make([]string, 0, len(runs))
	for r := range runs {
		runList = append(runList, r)
	}
	sort.Strings(runList)

	fmt.Fprintf(w, "# %s\n\n", title)
	fmt.Fprintf(w, "Runs: %s · %d trials\n\n", strings.Join(runList, ", "), len(rs))

	fmt.Fprintf(w, "## Overall\n\n")
	fmt.Fprintf(w, "| Contender | Pass | Mean partial credit | Median time to pass | Median tokens | Median cost | Excluded (harness errors) |\n")
	fmt.Fprintf(w, "|---|---|---|---|---|---|---|\n")
	for _, k := range conts {
		c := totals[k]
		cost := "–"
		if len(c.cost) > 0 && median(c.cost) > 0 {
			cost = fmt.Sprintf("$%.3f", median(c.cost))
		}
		tok := "–"
		if len(c.tokens) > 0 {
			tok = fmt.Sprintf("%.0fk", median(c.tokens)/1000)
		}
		fmt.Fprintf(w, "| %s | %d/%d (%.0f%%) | %s | %s | %s | %s | %d |\n",
			k, c.pass, c.n, 100*c.rate(), fmtFrac(c.frac), fmtSec(median(c.timePass)), tok, cost, c.harnessErr)
	}

	fmt.Fprintf(w, "\n## Pass rate by case\n\nEach cell: passes/trials, median agent time of the passing trials.\n\n")
	fmt.Fprintf(w, "| Case | Difficulty | %s |\n", strings.Join(conts, " | "))
	fmt.Fprintf(w, "|---|---|%s\n", strings.Repeat("---|", len(conts)))
	for _, cs := range cases {
		row := []string{}
		for _, k := range conts {
			c := cells[[2]string{cs, k}]
			if c == nil {
				row = append(row, "–")
				continue
			}
			row = append(row, fmt.Sprintf("%d/%d · %s", c.pass, c.n, fmtSec(median(c.timePass))))
		}
		fmt.Fprintf(w, "| %s | %s | %s |\n", cs, diff[cs], strings.Join(row, " | "))
	}

	fmt.Fprintf(w, "\n## Partial credit by case\n\nMean fraction of hidden tests passed.\n\n")
	fmt.Fprintf(w, "| Case | %s |\n|---|%s\n", strings.Join(conts, " | "), strings.Repeat("---|", len(conts)))
	for _, cs := range cases {
		row := []string{}
		for _, k := range conts {
			if c := cells[[2]string{cs, k}]; c != nil {
				row = append(row, fmtFrac(c.frac))
			} else {
				row = append(row, "–")
			}
		}
		fmt.Fprintf(w, "| %s | %s |\n", cs, strings.Join(row, " | "))
	}

	if len(conts) > 1 {
		fmt.Fprintf(w, "\n## Head to head\n\nPer case, the contender with the higher pass rate wins; a tie on pass rate goes to the lower median time to pass (within 10%% is a draw).\n\n")
		fmt.Fprintf(w, "| A vs B | A wins | B wins | Draws |\n|---|---|---|---|\n")
		for i := 0; i < len(conts); i++ {
			for j := i + 1; j < len(conts); j++ {
				a, b, d := 0, 0, 0
				for _, cs := range cases {
					ca, cb := cells[[2]string{cs, conts[i]}], cells[[2]string{cs, conts[j]}]
					if ca == nil || cb == nil {
						continue
					}
					switch headToHead(ca, cb) {
					case 1:
						a++
					case -1:
						b++
					default:
						d++
					}
				}
				fmt.Fprintf(w, "| %s vs %s | %d | %d | %d |\n", conts[i], conts[j], a, b, d)
			}
		}
	}

	fmt.Fprintf(w, "\n## Notes\n\n")
	fmt.Fprintf(w, "- Time is the agent process alone, timed inside the container; container start-up is excluded.\n")
	fmt.Fprintf(w, "- Tokens and cost are what each agent reported; itsy reports tokens but no cost. A dash means the agent's output carried none.\n")
	fmt.Fprintf(w, "- Excluded trials failed for a reason outside the agent (bad key, botbrig failure, agent missing from the image). They are left out of every rate; the reason is in the trial's `result.json`.\n")
	fmt.Fprintf(w, "- With few trials, treat differences under one trial's worth of pass rate as noise.\n")
}

func headToHead(a, b *cell) int {
	if a.rate() != b.rate() {
		if a.rate() > b.rate() {
			return 1
		}
		return -1
	}
	ta, tb := median(a.timePass), median(b.timePass)
	if math.IsNaN(ta) || math.IsNaN(tb) || math.Abs(ta-tb) <= 0.1*math.Max(ta, tb) {
		return 0
	}
	if ta < tb {
		return 1
	}
	return -1
}
