package bench

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Result is one trial's record: one line of results.jsonl.
type Result struct {
	RunID      string  `json:"run_id"`
	Case       string  `json:"case"`
	Lang       string  `json:"lang"`
	Difficulty string  `json:"difficulty"`
	Contender  string  `json:"contender"`
	Agent      string  `json:"agent"`
	Model      string  `json:"model"`
	ModelID    string  `json:"model_id"`
	Trial      int     `json:"trial"`
	Score      Score   `json:"score"`
	AgentSec   float64 `json:"agent_sec"` // the agent process alone, timed in the container
	WallSec    float64 `json:"wall_sec"`  // including container and sidecar start-up
	AgentExit  int     `json:"agent_exit"`
	TimedOut   bool    `json:"timed_out"`
	Usage      Usage   `json:"usage"`
	Egress     Egress  `json:"egress"`
	// SkillsSeen is the skill list the agent itself reported loading, where it
	// reports one (Claude Code's init event). Empty means not observable.
	SkillsSeen []string `json:"skills_seen,omitempty"`
	Error      string   `json:"error,omitempty"` // a harness problem, not the agent's
	Dir        string   `json:"dir"`
}

// Usage is what the agent reported about its own model use. Known is false when
// the agent's output carried none (a field of -1 would be noisier in reports).
type Usage struct {
	Known      bool    `json:"known"`
	Input      int64   `json:"input_tokens"`
	Output     int64   `json:"output_tokens"`
	CacheRead  int64   `json:"cache_read_tokens"`
	CacheWrite int64   `json:"cache_write_tokens"`
	CostUSD    float64 `json:"cost_usd"`
	Turns      int     `json:"turns"`
	Source     string  `json:"source,omitempty"`
}

func (u Usage) Summary() string {
	if !u.Known {
		return "usage n/a"
	}
	return fmt.Sprintf("in %d out %d cache-r %d turns %d $%.4f", u.Input, u.Output, u.CacheRead, u.Turns, u.CostUSD)
}

// ReadUsage extracts token use from each agent's own record of the run.
func ReadUsage(agent, dir string) Usage {
	switch agent {
	case "claude":
		return claudeUsage(filepath.Join(dir, "out", "agent.stdout"))
	case "pi":
		return piUsage(filepath.Join(dir, "out", "agent.stdout"))
	case "itsy":
		return itsyUsage(filepath.Join(dir, "home", ".config", "itsy", "telemetry"))
	}
	return Usage{}
}

func eachJSONLine(path string, fn func(map[string]any)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var m map[string]any
		if json.Unmarshal(sc.Bytes(), &m) == nil {
			fn(m)
		}
	}
}

func num(m map[string]any, keys ...string) float64 {
	var cur any = m
	for _, k := range keys {
		mm, ok := cur.(map[string]any)
		if !ok {
			return 0
		}
		cur = mm[k]
	}
	f, _ := cur.(float64)
	return f
}

// claudeUsage reads the final "result" event of --output-format stream-json.
func claudeUsage(path string) Usage {
	var u Usage
	eachJSONLine(path, func(m map[string]any) {
		if m["type"] != "result" {
			return
		}
		u = Usage{Known: true, Source: "claude stream-json result",
			Input:      int64(num(m, "usage", "input_tokens")),
			Output:     int64(num(m, "usage", "output_tokens")),
			CacheRead:  int64(num(m, "usage", "cache_read_input_tokens")),
			CacheWrite: int64(num(m, "usage", "cache_creation_input_tokens")),
			CostUSD:    num(m, "total_cost_usd"),
			Turns:      int(num(m, "num_turns")),
		}
	})
	return u
}

// piUsage sums usage over assistant messages in pi's --mode json event stream.
func piUsage(path string) Usage {
	u := Usage{Source: "pi json message_end"}
	eachJSONLine(path, func(m map[string]any) {
		if m["type"] != "message_end" {
			return
		}
		msg, _ := m["message"].(map[string]any)
		if msg == nil || msg["role"] != "assistant" {
			return
		}
		if _, ok := msg["usage"].(map[string]any); !ok {
			return
		}
		u.Known = true
		u.Turns++
		u.Input += int64(num(msg, "usage", "input"))
		u.Output += int64(num(msg, "usage", "output"))
		u.CacheRead += int64(num(msg, "usage", "cacheRead"))
		u.CacheWrite += int64(num(msg, "usage", "cacheWrite"))
		u.CostUSD += num(msg, "usage", "cost", "total")
	})
	return u
}

// itsyUsage sums itsy's opt-in local telemetry (one line per model request).
// itsy reports no cost; the report prices nothing it was not told.
func itsyUsage(dir string) Usage {
	u := Usage{Source: "itsy telemetry"}
	files, _ := filepath.Glob(filepath.Join(dir, "metrics-*.jsonl"))
	for _, f := range files {
		eachJSONLine(f, func(m map[string]any) {
			if _, ok := m["prompt_tokens"]; !ok {
				return
			}
			u.Known = true
			u.Turns++
			// prompt_tokens includes the cached part in OpenAI-style accounting.
			cached := int64(num(m, "cached_tokens"))
			u.Input += int64(num(m, "prompt_tokens")) - cached
			u.CacheRead += cached
			u.Output += int64(num(m, "completion_tokens"))
		})
	}
	return u
}

// SkillsSeen returns the skills the agent reported loading, when it reports them.
// Claude Code lists them in its stream-json init event, including its built-in
// skills, which the harness cannot remove (see docs/FAIRNESS.md).
func SkillsSeen(agent, dir string) []string {
	if agent != "claude" {
		return nil
	}
	var out []string
	eachJSONLine(filepath.Join(dir, "out", "agent.stdout"), func(m map[string]any) {
		if m["type"] != "system" || m["subtype"] != "init" || out != nil {
			return
		}
		list, _ := m["skills"].([]any)
		for _, x := range list {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	})
	return out
}

// Egress summarizes botbrig's egress log: what the run reached and what it was
// refused. Model traffic is ALLOW to the model host; anything DENY is an attempt
// to go elsewhere (agent telemetry, update checks, or something the model asked for).
type Egress struct {
	Allowed int      `json:"allowed"`
	Denied  int      `json:"denied"`
	Hosts   []string `json:"denied_hosts,omitempty"`
	Logged  bool     `json:"logged"`
}

func ReadEgress(path string) Egress {
	var e Egress
	f, err := os.Open(path)
	if err != nil {
		return e
	}
	defer f.Close()
	e.Logged = true
	hosts := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Split(sc.Text(), "\t")
		if len(fs) < 4 {
			continue
		}
		switch fs[1] {
		case "ALLOW":
			e.Allowed++
		case "DENY":
			e.Denied++
			hosts[fs[2]+" "+fs[3]] = true
		}
	}
	for h := range hosts {
		e.Hosts = append(e.Hosts, h)
	}
	sort.Strings(e.Hosts)
	if len(e.Hosts) > 15 {
		e.Hosts = append(e.Hosts[:15], "...")
	}
	return e
}

// LoadResults reads results.jsonl from each run folder. A trial recorded more than
// once in a folder (a --resume after a crash) keeps its last record.
func LoadResults(runDirs []string) ([]Result, error) {
	var out []Result
	for _, d := range runDirs {
		byKey := map[string]Result{}
		var order []string
		f, err := os.Open(filepath.Join(d, "results.jsonl"))
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			var r Result
			if json.Unmarshal(sc.Bytes(), &r) != nil {
				continue
			}
			k := fmt.Sprintf("%s/%s/%d", r.Case, r.Contender, r.Trial)
			if _, ok := byKey[k]; !ok {
				order = append(order, k)
			}
			byKey[k] = r
		}
		f.Close()
		for _, k := range order {
			out = append(out, byKey[k])
		}
	}
	return out, nil
}
