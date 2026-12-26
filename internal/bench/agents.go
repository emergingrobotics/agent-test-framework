package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Container paths shared by the agent run and the scorer. Everything the harness
// hands in or takes out goes through /bench, so the workspace (/work) holds only
// the task and what the agent made.
const (
	ctrWork    = "/work"
	ctrIn      = "/bench/in"
	ctrOut     = "/bench/out"
	ctrSecrets = "/bench/secrets"
	ctrHome    = "/home/developer"
)

// skillsDest is where each agent is pointed at the trial's skills. Each is a
// read-only bind mount of a per-trial staging folder holding exactly the case's
// skills, so the agent sees that set and nothing else, and cannot change it.
//
//   - claude: ~/.claude/skills is its user-level skills folder; the home is fresh,
//     so nothing else is there.
//   - pi:     mounted outside the home and passed with --no-skills --skill <dir>,
//     which disables discovery (no ~/.agents, no project folders) and loads only
//     what is named.
//   - itsy:   ~/.config/itsy/skills is its user skills folder; it also scans
//     ./.itsy, ./.agents and ./.claude under the workspace, so seeds must not ship
//     those folders (LoadCase does not check; `agentbench selftest` does).
func skillsDest(agent string) string {
	switch agent {
	case "claude":
		return ctrHome + "/.claude/skills"
	case "itsy":
		return ctrHome + "/.config/itsy/skills"
	default:
		return "/bench/skills"
	}
}

// agentStateDirs are the agent's state folders under the trial's home/ that are
// bound read-write into the container, so transcripts and telemetry survive the
// run for analysis. Claude's (.claude, .claude.json) come from botbrig's
// agent_folder; the others are explicit mounts, because botbrig's agent_folder
// only carries the one-shot agent's items and the harness runs in command mode.
func agentStateDirs(agent string) []string {
	switch agent {
	case "pi":
		return []string{".pi"}
	case "itsy":
		return []string{".config/itsy"}
	}
	return nil
}

// keyEnvName is the variable the agent reads the API key from inside the container.
func keyEnvName(md *Model) string {
	if md.Auth == "subscription" {
		return "CLAUDE_CODE_OAUTH_TOKEN"
	}
	if md.Provider == "anthropic" {
		return "ANTHROPIC_API_KEY"
	}
	return "OPENAI_API_KEY"
}

// prepareAgentHome seeds any per-agent config the model needs into home/.
func prepareAgentHome(agent string, md *Model, home string) error {
	for _, d := range agentStateDirs(agent) {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			return err
		}
	}
	if agent == "pi" && md.Provider == "openai-compatible" {
		// pi resolves apiKey as an environment variable name.
		model := map[string]any{"id": md.ID, "name": md.ID}
		if md.ContextWindow > 0 {
			model["contextWindow"] = md.ContextWindow
		}
		cfg := map[string]any{"providers": map[string]any{"bench": map[string]any{
			"baseUrl": md.BaseURL,
			"api":     "openai-completions",
			"apiKey":  "OPENAI_API_KEY",
			"models":  []map[string]any{model},
		}}}
		b, _ := json.MarshalIndent(cfg, "", "  ")
		dir := filepath.Join(home, ".pi", "agent")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "models.json"), b, 0o644)
	}
	return nil
}

// agentCommand returns the shell command (run inside /work, prompt in $PROMPT)
// that runs one agent headless on one model, auto-approving tools.
func agentCommand(agent string, md *Model, skills []string, extra []string) string {
	q := shellQuote
	var a []string
	switch agent {
	case "claude":
		a = []string{"claude", "--dangerously-skip-permissions",
			"--model", q(md.ID),
			"--output-format", "stream-json", "--verbose",
			"-p", `"$PROMPT"`}
	case "pi":
		provider, model := md.Provider, md.ID
		if provider == "openai-compatible" {
			provider = "bench"
		}
		a = []string{"pi", "-p", "--mode", "json",
			"--provider", q(provider), "--model", q(model),
			"--session-dir", ctrOut + "/pi-session",
			"--no-extensions", "--no-prompt-templates", "--no-themes", "--offline",
			"--no-skills"}
		for _, s := range skills {
			a = append(a, "--skill", q(skillsDest("pi")+"/"+s))
		}
		if md.Thinking != "" {
			a = append(a, "--thinking", q(md.Thinking))
		}
	case "itsy":
		provider := md.Provider
		a = []string{"itsy", "--auto-approve"}
		if provider == "openai-compatible" {
			a = append(a, "--provider", "custom", "--endpoint", q(md.BaseURL))
		} else {
			a = append(a, "--provider", q(provider))
		}
		a = append(a, "--model", q(md.ID),
			"--set", "updates.check=false",
			"--set", "telemetry.enabled=true")
		if md.ContextWindow > 0 {
			a = append(a, "--set", q(fmt.Sprintf("detected_window=%d", md.ContextWindow)))
		}
	}
	for _, e := range extra {
		a = append(a, q(e))
	}
	if agent == "itsy" {
		a = append(a, "-p", `"$PROMPT"`)
	}
	if agent == "pi" {
		// Positional, not after "--": older pi builds reject "--". Prompts never start with "-".
		a = append(a, `"$PROMPT"`)
	}
	return strings.Join(a, " ")
}

// runScript is the in-container driver for one agent trial. It loads the key,
// times only the agent process (not container start-up), enforces the case
// timeout with a hard kill, and writes timing.json for the harness.
func runScript(agentCmd string, timeoutSec int) string {
	return fmt.Sprintf(`#!/usr/bin/env bash
# generated by agentbench; runs inside the botbrig container
set -u
set -a; . %[1]s/env; set +a
export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_AUTOUPDATER=1 PI_OFFLINE=1
cd %[2]s
PROMPT="$(cat %[3]s/prompt.md)"
{ claude --version; pi --version; itsy --version; go version; cargo --version; } > %[5]s/versions.txt 2>&1
start=$(date +%%s%%N)
timeout -k 15 -s TERM %[6]d %[7]s > %[5]s/agent.stdout 2> %[5]s/agent.stderr < /dev/null
rc=$?
end=$(date +%%s%%N)
to=false; { [ $rc -eq 124 ] || [ $rc -eq 137 ]; } && to=true
printf '{"start_ns":%%s,"end_ns":%%s,"exit_code":%%d,"timed_out":%%s}\n' "$start" "$end" "$rc" "$to" > %[5]s/timing.json
exit 0
`, ctrSecrets, ctrWork, ctrIn, "", ctrOut, timeoutSec, agentCmd)
}

// scoreScript runs the case's score command in the network-less scorer container.
func scoreScript(cmd string, timeoutSec int) string {
	return fmt.Sprintf(`#!/usr/bin/env bash
# generated by agentbench; runs inside the network-less botbrig scorer
set -u
cd %[1]s
export GOFLAGS=-mod=mod GOTOOLCHAIN=local CARGO_NET_OFFLINE=true
timeout -k 10 -s TERM %[2]d bash -c %[3]s > %[4]s/score.log 2>&1
echo $? > %[4]s/score.exit
exit 0
`, ctrWork, timeoutSec, shellQuote(cmd), ctrOut)
}

func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@,+", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// itsyAutoTrigger rewrites a staged SKILL.md so itsy injects it. itsy treats a
// skill without a "trigger:" key as manual, and injects manual skills only on an
// interactive "/skill use", which a headless run never sends; so a standard
// SKILL.md would be mounted but never shown to the model. A trial mounts only its
// own case's skills, so "auto" (always inject) means "these are this task's
// skills", which matches what claude and pi are told.
func itsyAutoTrigger(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := withAutoTrigger(string(b))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return os.WriteFile(path, []byte(out), 0o644)
}

func withAutoTrigger(src string) (string, error) {
	src = strings.TrimPrefix(src, "\ufeff")
	if !strings.HasPrefix(src, "---\n") && !strings.HasPrefix(src, "---\r\n") {
		return "", fmt.Errorf("no YAML frontmatter")
	}
	nl := strings.Index(src, "\n") + 1
	end := strings.Index(src[nl:], "\n---")
	if end < 0 {
		return "", fmt.Errorf("unterminated YAML frontmatter")
	}
	front := src[nl : nl+end]
	var kept []string
	for _, line := range strings.Split(front, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "trigger:") {
			continue
		}
		kept = append(kept, line)
	}
	kept = append(kept, "trigger: auto")
	return src[:nl] + strings.Join(kept, "\n") + src[nl+end:], nil
}

// itsySkillBudget is itsy's cap on injected skill text (prompts.rs truncates the
// formatted skills at 4000 chars); leave room for its headers.
const itsySkillBudget = 3600
