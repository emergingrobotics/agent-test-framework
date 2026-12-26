package bench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGoTestJSONCountsTopLevelOnly(t *testing.T) {
	in := strings.Join([]string{
		`{"Action":"run","Package":"p","Test":"TestOracleA"}`,
		`{"Action":"pass","Package":"p","Test":"TestOracleA/sub"}`,
		`{"Action":"pass","Package":"p","Test":"TestOracleA"}`,
		`{"Action":"fail","Package":"p","Test":"TestOracleB"}`,
		`{"Action":"skip","Package":"p","Test":"TestOracleC"}`,
		`{"Action":"fail","Package":"p"}`,
	}, "\n")
	s := ParseScore("go-test-json", strings.NewReader(in), 1, 1)
	if s.Passed != 1 || s.Total != 2 || s.Pass || s.BuildError {
		t.Fatalf("got %+v", s)
	}
	if len(s.Failed) != 1 || s.Failed[0] != "TestOracleB" {
		t.Fatalf("failed = %v", s.Failed)
	}
}

func TestParseGoTestJSONBuildFail(t *testing.T) {
	in := `{"ImportPath":"p [p.test]","Action":"build-output","Output":"x.go:1: undefined: Foo\n"}
{"ImportPath":"p [p.test]","Action":"build-fail"}
FAIL	p [build failed]`
	s := ParseScore("go-test-json", strings.NewReader(in), 1, 1)
	if !s.BuildError || s.Pass || s.Total != 0 {
		t.Fatalf("got %+v", s)
	}
}

func TestParseCargo(t *testing.T) {
	in := `running 3 tests
test oracle_a ... ok
test oracle_b ... FAILED
test oracle_c ... ignored
error: test failed, to rerun pass ` + "`--test oracle`"
	s := ParseScore("cargo-test", strings.NewReader(in), 101, 1)
	if s.Passed != 1 || s.Total != 2 || s.BuildError || s.Pass {
		t.Fatalf("got %+v", s)
	}
	compile := "error[E0425]: cannot find function `parse`\nerror: could not compile `x`"
	if s := ParseScore("cargo-test", strings.NewReader(compile), 101, 1); !s.BuildError {
		t.Fatalf("compile error not detected: %+v", s)
	}
}

func TestPassNeedsMinTests(t *testing.T) {
	in := `{"Action":"pass","Package":"p","Test":"TestOracleA"}`
	if s := ParseScore("go-test-json", strings.NewReader(in), 0, 2); s.Pass || s.Note == "" {
		t.Fatalf("1 test < min 2 must not pass: %+v", s)
	}
	if s := ParseScore("go-test-json", strings.NewReader(in), 0, 1); !s.Pass {
		t.Fatalf("want pass: %+v", s)
	}
}

func TestPlanRotatesContenders(t *testing.T) {
	m := &Matrix{Trials: 3, Contenders: []*Contender{{Label: "a"}, {Label: "b"}, {Label: "c"}}}
	r := &Runner{Matrix: m, Cases: []*Case{{ID: "x"}}}
	p := r.plan()
	if len(p) != 9 {
		t.Fatalf("plan has %d trials", len(p))
	}
	first := []string{p[0].Contender.Label, p[3].Contender.Label, p[6].Contender.Label}
	if strings.Join(first, "") != "abc" {
		t.Fatalf("first contender per trial = %v; want rotation a,b,c", first)
	}
}

func TestMatrixValidation(t *testing.T) {
	good := `{"name":"m","models":{"s":{"provider":"anthropic","id":"x","key_env":"K","hosts":["h"]}},
	  "contenders":[{"agent":"claude","model":"s"},{"agent":"pi","model":"s"}]}`
	bad := map[string]string{
		"claude on openai": `{"name":"m","models":{"o":{"provider":"openai","id":"x","key_env":"K","hosts":["h"]}},"contenders":[{"agent":"claude","model":"o"}]}`,
		"unknown key":      `{"name":"m","modles":{},"contenders":[]}`,
		"unknown model":    `{"name":"m","models":{},"contenders":[{"agent":"pi","model":"nope"}]}`,
		"compat no url":    `{"name":"m","models":{"q":{"provider":"openai-compatible","id":"x","key_env":"K","hosts":["h"]}},"contenders":[{"agent":"pi","model":"q"}]}`,
		"sub on pi":        `{"name":"m","models":{"s":{"provider":"anthropic","auth":"subscription","id":"x","key_env":"K","hosts":["h"]}},"contenders":[{"agent":"pi","model":"s"}]}`,
		"sub on openai":    `{"name":"m","models":{"s":{"provider":"openai","auth":"subscription","id":"x","key_env":"K","hosts":["h"]}},"contenders":[]}`,
		"bad auth":         `{"name":"m","models":{"s":{"provider":"anthropic","auth":"cookie","id":"x","key_env":"K","hosts":["h"]}},"contenders":[{"agent":"claude","model":"s"}]}`,
		"trigger on pi":    `{"name":"m","models":{"s":{"provider":"anthropic","id":"x","key_env":"K","hosts":["h"]}},"contenders":[{"agent":"pi","model":"s","skill_trigger":"auto"}]}`,
		"bad trigger":      `{"name":"m","models":{"s":{"provider":"anthropic","id":"x","key_env":"K","hosts":["h"]}},"contenders":[{"agent":"itsy","model":"s","skill_trigger":"manual"}]}`,
		"dup label":        `{"name":"m","models":{"s":{"provider":"anthropic","id":"x","key_env":"K","hosts":["h"]}},"contenders":[{"agent":"pi","model":"s"},{"agent":"pi","model":"s"}]}`,
	}
	dir := t.TempDir()
	write := func(s string) string {
		p := filepath.Join(dir, "m.json")
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	m, err := LoadMatrix(write(good))
	if err != nil {
		t.Fatal(err)
	}
	if m.Contenders[1].Label != "pi@s" || m.Trials != 1 || m.Image == "" {
		t.Fatalf("defaults not applied: %+v", m)
	}
	sub, err := LoadMatrix(write(`{"name":"m","models":{"s":{"provider":"anthropic","auth":"subscription","id":"x","key_env":"K","hosts":["h"]}},"contenders":[{"agent":"claude","model":"s"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := keyEnvName(sub.Models["s"]); got != "CLAUDE_CODE_OAUTH_TOKEN" {
		t.Errorf("subscription key env = %s", got)
	}
	if got := keyEnvName(m.Models["s"]); got != "ANTHROPIC_API_KEY" {
		t.Errorf("api-key env = %s", got)
	}
	trig, err := LoadMatrix(write(`{"name":"m","models":{"s":{"provider":"anthropic","id":"x","key_env":"K","hosts":["h"]}},
	  "contenders":[{"agent":"itsy","model":"s"},{"agent":"itsy","model":"s","label":"itsy-native","skill_trigger":"as-is"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if trig.Contenders[0].SkillTrigger != "auto" || trig.Contenders[1].SkillTrigger != "as-is" {
		t.Errorf("skill_trigger default/override: %q %q", trig.Contenders[0].SkillTrigger, trig.Contenders[1].SkillTrigger)
	}
	for name, s := range bad {
		if _, err := LoadMatrix(write(s)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestAgentCommands(t *testing.T) {
	md := &Model{Provider: "anthropic", ID: "claude-x", Thinking: "high", ContextWindow: 200000}
	pi := agentCommand("pi", md, []string{"go-testing"}, nil)
	for _, want := range []string{"--no-skills", "--skill /bench/skills/go-testing", "--thinking high", "--provider anthropic", `"$PROMPT"`} {
		if !strings.Contains(pi, want) {
			t.Errorf("pi command lacks %q: %s", want, pi)
		}
	}
	if strings.Contains(pi, " -- ") {
		t.Errorf("pi command uses --, which older pi rejects: %s", pi)
	}
	itsy := agentCommand("itsy", &Model{Provider: "openai-compatible", ID: "q", BaseURL: "http://h:1/v1"}, nil, nil)
	if !strings.Contains(itsy, "--provider custom --endpoint http://h:1/v1") || !strings.HasSuffix(itsy, `-p "$PROMPT"`) {
		t.Errorf("itsy command: %s", itsy)
	}
	if c := agentCommand("claude", md, nil, []string{"--max-turns", "it's"}); !strings.Contains(c, `'it'\''s'`) {
		t.Errorf("extra args not quoted: %s", c)
	}
}

func TestUsageParsers(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "out"), 0o755)
	os.WriteFile(filepath.Join(dir, "out", "agent.stdout"), []byte(
		`{"type":"system","subtype":"init","skills":["build-stamp","simplify"]}
{"type":"result","num_turns":4,"total_cost_usd":0.25,"usage":{"input_tokens":10,"output_tokens":20,"cache_read_input_tokens":30,"cache_creation_input_tokens":40}}
`), 0o644)
	u := ReadUsage("claude", dir)
	if !u.Known || u.Turns != 4 || u.Input != 10 || u.CacheWrite != 40 || u.CostUSD != 0.25 {
		t.Fatalf("claude usage %+v", u)
	}
	if s := SkillsSeen("claude", dir); len(s) != 2 || s[0] != "build-stamp" {
		t.Fatalf("skills seen %v", s)
	}
	os.WriteFile(filepath.Join(dir, "out", "agent.stdout"), []byte(
		`{"type":"message_end","message":{"role":"assistant","usage":{"input":5,"output":6,"cacheRead":7,"cacheWrite":1,"cost":{"total":0.5}}}}
{"type":"message_end","message":{"role":"user"}}
{"type":"message_end","message":{"role":"assistant","usage":{"input":1,"output":1,"cacheRead":0,"cacheWrite":0,"cost":{"total":0.25}}}}
`), 0o644)
	u = ReadUsage("pi", dir)
	if !u.Known || u.Turns != 2 || u.Input != 6 || u.CostUSD != 0.75 {
		t.Fatalf("pi usage %+v", u)
	}
	tel := filepath.Join(dir, "home", ".config", "itsy", "telemetry")
	os.MkdirAll(tel, 0o755)
	os.WriteFile(filepath.Join(tel, "metrics-20261222.jsonl"), []byte(
		`{"prompt_tokens":100,"cached_tokens":60,"completion_tokens":7}
{"event":"other"}
`), 0o644)
	u = ReadUsage("itsy", dir)
	if !u.Known || u.Input != 40 || u.CacheRead != 60 || u.Output != 7 || u.Turns != 1 {
		t.Fatalf("itsy usage %+v", u)
	}
}

func TestEgress(t *testing.T) {
	p := filepath.Join(t.TempDir(), "egress.log")
	os.WriteFile(p, []byte("t\tALLOW\tCONNECT\tapi.anthropic.com:443\t\nt\tDENY\tDNS\tstatsig.example\t\nt\tDENY\tDNS\tstatsig.example\t\n"), 0o644)
	e := ReadEgress(p)
	if e.Allowed != 1 || e.Denied != 2 || len(e.Hosts) != 1 || !e.Logged {
		t.Fatalf("%+v", e)
	}
}

func TestReportHeadToHead(t *testing.T) {
	rs := []Result{
		{RunID: "r", Case: "c1", Difficulty: "easy", Contender: "a", Trial: 1, Score: Score{Pass: true, Passed: 1, Total: 1}, AgentSec: 10},
		{RunID: "r", Case: "c1", Difficulty: "easy", Contender: "b", Trial: 1, Score: Score{Passed: 0, Total: 1}, AgentSec: 5},
		{RunID: "r", Case: "c2", Difficulty: "hard", Contender: "a", Trial: 1, Score: Score{Pass: true, Passed: 2, Total: 2}, AgentSec: 100},
		{RunID: "r", Case: "c2", Difficulty: "hard", Contender: "b", Trial: 1, Score: Score{Pass: true, Passed: 2, Total: 2}, AgentSec: 50},
	}
	var b bytes.Buffer
	WriteReport(&b, "t", rs)
	out := b.String()
	if !strings.Contains(out, "| a vs b | 1 | 1 | 0 |") {
		t.Fatalf("head to head wrong:\n%s", out)
	}
	if !strings.Contains(out, "| a | 2/2 (100%)") {
		t.Fatalf("overall wrong:\n%s", out)
	}
}

func TestCopyWorkForScoringDropsAgentGoTests(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(src, "a.go"), []byte("package a"), 0o644)
	os.WriteFile(filepath.Join(src, "a_test.go"), []byte("package a"), 0o644)
	os.MkdirAll(filepath.Join(src, "target", "debug"), 0o755)
	os.WriteFile(filepath.Join(src, "target", "debug", "big"), []byte("x"), 0o644)
	if err := copyWorkForScoring(&Case{Lang: "go"}, src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "a.go")); err != nil {
		t.Fatal("a.go not copied")
	}
	for _, p := range []string{"a_test.go", "target"} {
		if _, err := os.Stat(filepath.Join(dst, p)); err == nil {
			t.Errorf("%s copied", p)
		}
	}
}

func TestTimeoutScale(t *testing.T) {
	c := &Case{TimeoutSec: 600}
	if got := (&Runner{}).agentTimeout(c); got != 600 {
		t.Errorf("default scale: %d", got)
	}
	if got := (&Runner{TimeoutScale: 2}).agentTimeout(c); got != 1200 {
		t.Errorf("scale 2: %d", got)
	}
	if got := (&Runner{TimeoutScale: 2}).agentTimeout(&Case{}); got != 1800 {
		t.Errorf("scale 2 on default 900: %d", got)
	}
}

func TestWithAutoTrigger(t *testing.T) {
	in := "---\nname: x\ndescription: d\n---\nbody\n---\nmore\n"
	got, err := withAutoTrigger(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nname: x\ndescription: d\ntrigger: auto\n---\nbody\n---\nmore\n"
	if got != want {
		t.Errorf("got %q", got)
	}
	got, _ = withAutoTrigger("---\nname: x\ntrigger: manual\n---\nb\n")
	if strings.Count(got, "trigger:") != 1 || !strings.Contains(got, "trigger: auto") {
		t.Errorf("existing trigger not replaced: %q", got)
	}
	if _, err := withAutoTrigger("no frontmatter"); err == nil {
		t.Error("accepted a skill without frontmatter")
	}
}

func TestMatrixBaseURLEnv(t *testing.T) {
	const tmpl = `{"name":"m","models":{"q":{"provider":"openai-compatible","id":"x","base_url":%q}},"contenders":[{"agent":"pi","model":"q"}]}`
	load := func(base string) (*Matrix, error) {
		var m Matrix
		if err := json.Unmarshal([]byte(fmt.Sprintf(tmpl, base)), &m); err != nil {
			t.Fatal(err)
		}
		return &m, m.validate()
	}

	t.Setenv("BENCH_TEST_URL", "http://gpu-box.lan:11434")
	m, err := load("${BENCH_TEST_URL}/v1")
	if err != nil {
		t.Fatal(err)
	}
	if md := m.Models["q"]; md.BaseURL != "http://gpu-box.lan:11434/v1" || len(md.Hosts) != 1 || md.Hosts[0] != "gpu-box.lan:11434" {
		t.Errorf("expanded to %q, hosts %v", md.BaseURL, md.Hosts)
	}

	m, err = load("${BENCH_TEST_UNSET:-https://models.example.com}/v1")
	if err != nil {
		t.Fatal(err)
	}
	if md := m.Models["q"]; md.BaseURL != "https://models.example.com/v1" || md.Hosts[0] != "models.example.com" {
		t.Errorf("default: %q, hosts %v", md.BaseURL, md.Hosts)
	}

	if _, err := load("${BENCH_TEST_UNSET}/v1"); err == nil || !strings.Contains(err.Error(), "BENCH_TEST_UNSET") {
		t.Errorf("unset variable: got %v, want an error naming it", err)
	}
	if _, err := load("not a url"); err == nil {
		t.Error("accepted a base_url with no host")
	}
}
