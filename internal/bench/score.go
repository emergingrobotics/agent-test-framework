package bench

import (
	"bufio"
	"encoding/json"
	"io"
	"regexp"
	"sort"
	"strings"
)

// Score is the oracle's verdict on one workspace.
type Score struct {
	Pass       bool     `json:"pass"`        // every test passed, and at least MinTests ran
	Passed     int      `json:"passed"`      // top-level tests that passed
	Total      int      `json:"total"`       // top-level tests that ran
	Failed     []string `json:"failed"`      // names of failing tests (capped)
	BuildError bool     `json:"build_error"` // the code did not compile
	ExitCode   int      `json:"exit_code"`   // score command exit code
	Note       string   `json:"note,omitempty"`
}

// Fraction is partial credit in [0,1].
func (s Score) Fraction() float64 {
	if s.Total == 0 {
		return 0
	}
	return float64(s.Passed) / float64(s.Total)
}

// ParseScore turns the score command's output into a Score.
func ParseScore(parser string, r io.Reader, exitCode, minTests int) Score {
	var s Score
	switch parser {
	case "go-test-json":
		s = parseGoTestJSON(r)
	case "cargo-test":
		s = parseCargoTest(r)
	}
	s.ExitCode = exitCode
	// No test ran and the command failed: it never got as far as running tests
	// (a compile or vet error, or a step before the tests).
	if exitCode != 0 && s.Total == 0 {
		s.BuildError = true
	}
	s.Pass = exitCode == 0 && !s.BuildError && s.Total > 0 && s.Passed == s.Total && s.Total >= minTests
	if exitCode == 0 && s.Total < minTests {
		s.Note = "fewer tests ran than the case's min_tests: the oracle did not run fully"
	}
	if len(s.Failed) > 20 {
		s.Failed = append(s.Failed[:20], "...")
	}
	return s
}

// parseGoTestJSON counts top-level tests (subtests roll up into their parent).
func parseGoTestJSON(r io.Reader) Score {
	type ev struct {
		Action, Package, Test, Output string
	}
	result := map[string]string{}
	var s Score
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := sc.Bytes()
		var e ev
		if json.Unmarshal(line, &e) != nil {
			// Non-JSON lines are compiler output when the build fails.
			if strings.Contains(string(line), "build failed") || strings.Contains(string(line), "setup failed") {
				s.BuildError = true
			}
			continue
		}
		if e.Action == "build-fail" || (e.Action == "output" && strings.Contains(e.Output, "[build failed]")) {
			s.BuildError = true
		}
		if e.Test == "" || strings.Contains(e.Test, "/") {
			continue
		}
		switch e.Action {
		case "pass", "fail", "skip":
			result[e.Package+"."+e.Test] = e.Action
		}
	}
	names := make([]string, 0, len(result))
	for n := range result {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		switch result[n] {
		case "pass":
			s.Passed++
			s.Total++
		case "fail":
			s.Total++
			s.Failed = append(s.Failed, n[strings.LastIndex(n, ".")+1:])
		}
	}
	return s
}

var (
	cargoTestRE  = regexp.MustCompile(`^test (\S+) \.\.\. (ok|FAILED|ignored)`)
	cargoBuildRE = regexp.MustCompile(`^error(\[E\d+\])?: |could not compile`)
)

func parseCargoTest(r io.Reader) Score {
	var s Score
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		line := sc.Text()
		if cargoBuildRE.MatchString(line) && !strings.HasPrefix(line, "error: test failed") {
			s.BuildError = true
		}
		m := cargoTestRE.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		switch m[2] {
		case "ok":
			s.Passed++
			s.Total++
		case "FAILED":
			s.Total++
			s.Failed = append(s.Failed, m[1])
		}
	}
	return s
}
