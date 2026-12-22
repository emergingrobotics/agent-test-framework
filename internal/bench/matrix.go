package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Matrix is one benchmark plan: which cases, which (agent, model) contenders,
// how many trials, and which botbrig image. It is a JSON file under matrices/.
type Matrix struct {
	Name    string            `json:"name"`
	Comment string            `json:"//,omitempty"`
	Image   string            `json:"image"`
	Trials  int               `json:"trials"`
	Cases   []string          `json:"cases"`
	Models  map[string]*Model `json:"models"`
	// Contenders are the columns of the comparison: each runs every case.
	Contenders []*Contender `json:"contenders"`
	// ExtraAllow is added to every agent run's network allowlist (rarely needed).
	ExtraAllow []string `json:"extra_allow"`
}

// Model names one model on one endpoint, in terms every agent can be driven with.
type Model struct {
	// Provider: "anthropic" (native Anthropic API, every agent), "openai" (native
	// OpenAI API; pi and itsy), or "openai-compatible" (BaseURL required; pi and itsy).
	Provider string `json:"provider"`
	ID       string `json:"id"`
	BaseURL  string `json:"base_url"`
	// KeyEnv is the host environment variable holding the API key. It is read from
	// the harness's own environment and handed to the container in a 0600 file
	// outside the run folder; it is never written into the results.
	KeyEnv string `json:"key_env"`
	// Auth is "api-key" (default) or "subscription": key_env then holds a Claude
	// subscription token from `claude setup-token`, handed to the container as
	// CLAUDE_CODE_OAUTH_TOKEN. Subscription tokens are for Claude Code only, so
	// such a model may only be used by claude contenders.
	Auth string `json:"auth"`
	// Hosts is the network allowlist for this model (fully qualified, host or host:port).
	Hosts []string `json:"hosts"`
	// Thinking, when set, is passed to agents that take an explicit reasoning level
	// (pi --thinking). Recorded in the manifest either way.
	Thinking string `json:"thinking"`
	// ContextWindow, when set, is pinned in agents that would otherwise guess it
	// (itsy probes and caps small; see docs/FAIRNESS.md).
	ContextWindow int `json:"context_window"`
}

// Contender is one column: an agent driving a model.
type Contender struct {
	Agent string `json:"agent"` // claude | pi | itsy
	Model string `json:"model"` // key into Matrix.Models
	// Label defaults to "<agent>@<model>".
	Label string `json:"label"`
	// ExtraArgs are appended to the agent's command line verbatim (use sparingly:
	// anything here is an asymmetry and is recorded in the manifest).
	ExtraArgs []string `json:"extra_args"`
}

var labelRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]*$`)

func LoadMatrix(path string) (*Matrix, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Matrix
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &m, m.validate()
}

func (m *Matrix) validate() error {
	if m.Name == "" {
		return fmt.Errorf("matrix: name is required")
	}
	if m.Image == "" {
		m.Image = "ghcr.io/gherlein/botbrig:latest"
	}
	if m.Trials <= 0 {
		m.Trials = 1
	}
	if len(m.Contenders) == 0 {
		return fmt.Errorf("matrix %s: no contenders", m.Name)
	}
	for name, md := range m.Models {
		switch md.Provider {
		case "anthropic", "openai":
		case "openai-compatible":
			if md.BaseURL == "" {
				return fmt.Errorf("model %s: openai-compatible needs base_url", name)
			}
		default:
			return fmt.Errorf("model %s: provider must be anthropic, openai or openai-compatible", name)
		}
		switch md.Auth {
		case "", "api-key":
			md.Auth = "api-key"
		case "subscription":
			if md.Provider != "anthropic" {
				return fmt.Errorf("model %s: subscription auth needs provider anthropic", name)
			}
		default:
			return fmt.Errorf("model %s: auth must be api-key or subscription", name)
		}
		if md.ID == "" || md.KeyEnv == "" || len(md.Hosts) == 0 {
			return fmt.Errorf("model %s: id, key_env and hosts are required", name)
		}
	}
	seen := map[string]bool{}
	for _, c := range m.Contenders {
		md, ok := m.Models[c.Model]
		if !ok {
			return fmt.Errorf("contender %s: unknown model %q", c.Agent, c.Model)
		}
		switch c.Agent {
		case "claude":
			if md.Provider != "anthropic" {
				return fmt.Errorf("contender claude@%s: Claude Code only speaks the Anthropic API", c.Model)
			}
		case "pi", "itsy":
			if md.Auth == "subscription" {
				return fmt.Errorf("contender %s@%s: a Claude subscription token may only be used by Claude Code; give %s an API-key model", c.Agent, c.Model, c.Agent)
			}
		default:
			return fmt.Errorf("contender %q: agent must be claude, pi or itsy", c.Agent)
		}
		if c.Label == "" {
			c.Label = c.Agent + "@" + c.Model
		}
		if !labelRE.MatchString(c.Label) {
			return fmt.Errorf("contender label %q: use letters, digits, . _ @ -", c.Label)
		}
		if seen[c.Label] {
			return fmt.Errorf("duplicate contender label %q", c.Label)
		}
		seen[c.Label] = true
	}
	return nil
}
