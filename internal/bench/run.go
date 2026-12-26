package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Runner executes a matrix and writes everything into OutDir/RunID.
type Runner struct {
	Root    string // framework root: holds cases/ and skills/
	Matrix  *Matrix
	Cases   []*Case
	RunDir  string // the run's output folder (created; must not exist unless Resume)
	Botbrig string
	Jobs    int
	Resume  bool
	DryRun  bool
	// TimeoutScale multiplies every case's agent time limit (default 1). It applies
	// to every contender alike and is recorded in the manifest.
	TimeoutScale float64
	Log          io.Writer

	mu      sync.Mutex
	results *os.File
}

// Manifest pins everything a run depended on, for repeatability.
type Manifest struct {
	RunID       string            `json:"run_id"`
	Started     time.Time         `json:"started"`
	Finished    *time.Time        `json:"finished,omitempty"`
	Host        string            `json:"host"`
	GoArch      string            `json:"goarch"`
	Matrix      *Matrix           `json:"matrix"`
	ImageID     string            `json:"image_id"`
	Botbrig     string            `json:"botbrig"`
	CaseHashes  map[string]string `json:"case_hashes"`
	SkillHashes map[string]string `json:"skill_hashes"`
	Order       []string          `json:"order"`
	// TimeoutScale is the multiplier applied to every case's timeout_sec.
	TimeoutScale float64 `json:"timeout_scale"`
}

type trial struct {
	Case      *Case
	Contender *Contender
	N         int
}

func (t trial) key() string {
	return fmt.Sprintf("%s/%s/t%02d", t.Case.ID, t.Contender.Label, t.N)
}

// plan interleaves trials so drift (API load, thermal, cache) hits every
// contender equally: trial-major, then case, with the contender order rotated
// each trial so no contender always goes first.
func (r *Runner) plan() []trial {
	var out []trial
	cs := r.Matrix.Contenders
	for n := 1; n <= r.Matrix.Trials; n++ {
		for _, c := range r.Cases {
			for i := range cs {
				out = append(out, trial{c, cs[(i+n-1)%len(cs)], n})
			}
		}
	}
	return out
}

func (r *Runner) logf(format string, a ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintf(r.Log, format+"\n", a...)
}

// Run executes the plan. Trials already scored in RunDir are skipped when Resume.
func (r *Runner) Run(ctx context.Context) error {
	if err := r.preflight(); err != nil {
		return err
	}
	plan := r.plan()
	if r.DryRun {
		for _, t := range plan {
			r.logf("would run %s", t.key())
		}
		return r.dryRunOne(plan[0])
	}
	if _, err := os.Stat(r.RunDir); err == nil && !r.Resume {
		return fmt.Errorf("%s already exists: pick a new --id, or pass --resume to finish it", r.RunDir)
	}
	if r.Resume {
		if b, err := os.ReadFile(filepath.Join(r.RunDir, "manifest.json")); err == nil {
			var old Manifest
			if json.Unmarshal(b, &old) == nil {
				prev := old.TimeoutScale
				if prev == 0 {
					prev = 1 // manifests written before --timeout-scale existed
				}
				if prev != r.scale() {
					return fmt.Errorf("%s ran with --timeout-scale %g; resume with the same value, not %g", r.RunDir, prev, r.scale())
				}
			}
		}
	}
	if err := os.MkdirAll(r.RunDir, 0o755); err != nil {
		return err
	}
	if err := r.writeManifest(plan, nil); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(r.RunDir, "results.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	r.results = f
	defer f.Close()

	jobs := make(chan trial)
	var wg sync.WaitGroup
	for w := 0; w < max(1, r.Jobs); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range jobs {
				r.runTrial(ctx, t)
			}
		}()
	}
	for _, t := range plan {
		if r.Resume {
			if _, err := os.Stat(filepath.Join(r.trialDir(t), "result.json")); err == nil {
				r.logf("skip %s (already scored)", t.key())
				continue
			}
		}
		select {
		case jobs <- t:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
	}
	close(jobs)
	wg.Wait()
	now := time.Now()
	if err := r.writeManifest(plan, &now); err != nil {
		return err
	}
	return ctx.Err()
}

func (r *Runner) preflight() error {
	if err := r.checkItsySkillBudget(); err != nil {
		return err
	}
	need := map[string]bool{}
	for _, c := range r.Matrix.Contenders {
		if k := r.Matrix.Models[c.Model].KeyEnv; k != "" {
			need[k] = true
		}
	}
	var missing []string
	for k := range need {
		if os.Getenv(k) == "" {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 && !r.DryRun {
		return fmt.Errorf("missing credential env: %s (export it, or run under your secrets wrapper; for a Claude subscription run `claude setup-token` and export the token)", strings.Join(missing, ", "))
	}
	for _, c := range r.Cases {
		for _, s := range c.Skills {
			if _, err := os.Stat(filepath.Join(r.Root, "skills", s, "SKILL.md")); err != nil {
				return fmt.Errorf("case %s: skill %q: %w", c.ID, s, err)
			}
		}
	}
	return nil
}

func (r *Runner) writeManifest(plan []trial, finished *time.Time) error {
	host, _ := os.Hostname()
	m := Manifest{
		RunID: filepath.Base(r.RunDir), Started: time.Now(), Finished: finished,
		Host: host, GoArch: runtime.GOARCH, Matrix: r.Matrix,
		ImageID: ImageID(r.Matrix.Image), Botbrig: BotbrigVersion(r.Botbrig),
		CaseHashes: map[string]string{}, SkillHashes: map[string]string{},
		TimeoutScale: r.scale(),
	}
	path := filepath.Join(r.RunDir, "manifest.json")
	if old, err := os.ReadFile(path); err == nil {
		var prev Manifest
		if json.Unmarshal(old, &prev) == nil && !prev.Started.IsZero() {
			m.Started = prev.Started
		}
	}
	for _, c := range r.Cases {
		h, err := HashTree(c.Dir)
		if err != nil {
			return err
		}
		m.CaseHashes[c.ID] = h
		for _, s := range c.Skills {
			if m.SkillHashes[s], err = HashTree(filepath.Join(r.Root, "skills", s)); err != nil {
				return err
			}
		}
	}
	for _, t := range plan {
		m.Order = append(m.Order, t.key())
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func (r *Runner) trialDir(t trial) string {
	return filepath.Join(r.RunDir, "trials", t.Case.ID, t.Contender.Label, fmt.Sprintf("t%02d", t.N))
}

// Trial folder layout:
//
//	in/          prompt.md, run.sh, score.sh        (read-only in the container)
//	work/        the workspace: seed, then whatever the agent left
//	home/        agent home: transcripts, telemetry, botbrig-egress.log
//	out/         agent.stdout, agent.stderr, timing.json, versions.txt
//	skills/      the exact skills this trial mounted (read-only in the container)
//	score/work/  copy of work/ with the hidden oracle overlaid
//	score/out/   score.log, score.exit
//	agent.json, score.json   the botbrig configs used
//	agent.log, scorer.log    botbrig's own output
//	result.json  the verdict (also appended to ../results.jsonl)
func (r *Runner) prepareTrial(t trial, dir string) (*Model, error) {
	c, ct := t.Case, t.Contender
	md := r.Matrix.Models[ct.Model]
	if err := os.RemoveAll(dir); err != nil {
		return nil, err
	}
	for _, d := range []string{"in", "work", "home", "out", "skills", "score/work", "score/out", "score/in", "score/home"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return nil, err
		}
	}
	if _, err := os.Stat(c.SeedDir()); err == nil {
		if err := copyTree(c.SeedDir(), filepath.Join(dir, "work")); err != nil {
			return nil, err
		}
	}
	for _, s := range c.Skills {
		if err := copyTree(filepath.Join(r.Root, "skills", s), filepath.Join(dir, "skills", s)); err != nil {
			return nil, err
		}
		if t.Contender.Agent == "itsy" && t.Contender.SkillTrigger == "auto" {
			if err := itsyAutoTrigger(filepath.Join(dir, "skills", s, "SKILL.md")); err != nil {
				return nil, err
			}
		}
	}
	if err := copyFile(c.PromptPath(), filepath.Join(dir, "in", "prompt.md")); err != nil {
		return nil, err
	}
	cmd := agentCommand(ct.Agent, md, c.Skills, ct.ExtraArgs)
	if err := os.WriteFile(filepath.Join(dir, "in", "run.sh"), []byte(runScript(cmd, r.agentTimeout(c))), 0o755); err != nil {
		return nil, err
	}
	if err := prepareAgentHome(ct.Agent, md, filepath.Join(dir, "home")); err != nil {
		return nil, err
	}
	return md, nil
}

func (r *Runner) agentConfig(t trial, dir, secrets string, md *Model) brigConfig {
	allow := append(append([]string{}, md.Hosts...), r.Matrix.ExtraAllow...)
	ro := []mountPair{
		{filepath.Join(dir, "in"), ctrIn},
		{secrets, ctrSecrets},
		{filepath.Join(dir, "skills"), skillsDest(t.Contender.Agent)},
	}
	rw := []mountPair{{filepath.Join(dir, "out"), ctrOut}}
	for _, d := range agentStateDirs(t.Contender.Agent) {
		rw = append(rw, mountPair{filepath.Join(dir, "home", d), ctrHome + "/" + d})
	}
	return brigConfig{
		Image:     r.Matrix.Image,
		Workspace: map[string]any{"source": filepath.Join(dir, "work"), "mount": "work", "mode": "rw"},
		Network:   map[string]any{"mode": "allowlist", "allow": allow, "log": true},
		Mounts: map[string]any{
			"agent_folder": filepath.Join(dir, "home"),
			"read_only":    ro,
			"read_write":   rw,
		},
	}
}

func (r *Runner) scorerConfig(dir string) brigConfig {
	return brigConfig{
		Image:     r.Matrix.Image,
		Workspace: map[string]any{"source": filepath.Join(dir, "score", "work"), "mount": "work", "mode": "rw"},
		Network:   map[string]any{"mode": "none"},
		Mounts: map[string]any{
			"read_only":  []mountPair{{filepath.Join(dir, "score", "in"), ctrIn}},
			"read_write": []mountPair{{filepath.Join(dir, "score", "out"), ctrOut}},
		},
	}
}

func (r *Runner) dryRunOne(t trial) error {
	dir, err := os.MkdirTemp("", "agentbench-dry.")
	if err != nil {
		return err
	}
	md, err := r.prepareTrial(t, dir)
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(r.agentConfig(t, dir, "/path/to/secrets", md), "", "  ")
	script, _ := os.ReadFile(filepath.Join(dir, "in", "run.sh"))
	r.logf("\n--- example trial %s (staged in %s) ---\nbotbrig config:\n%s\n\nin/run.sh:\n%s", t.key(), dir, b, script)
	return nil
}

func (r *Runner) runTrial(ctx context.Context, t trial) {
	dir := r.trialDir(t)
	res := Result{
		RunID: filepath.Base(r.RunDir), Case: t.Case.ID, Lang: t.Case.Lang, Difficulty: t.Case.Difficulty,
		Contender: t.Contender.Label, Agent: t.Contender.Agent, Model: t.Contender.Model,
		ModelID: r.Matrix.Models[t.Contender.Model].ID, Trial: t.N, Dir: rel(r.RunDir, dir),
	}
	defer func() { r.record(dir, res) }()
	r.logf("start %s", t.key())

	md, err := r.prepareTrial(t, dir)
	if err != nil {
		res.Error = "prepare: " + err.Error()
		return
	}
	secrets, cleanup, err := writeSecrets(md)
	if err != nil {
		res.Error = "secrets: " + err.Error()
		return
	}
	defer cleanup()

	cfgPath := filepath.Join(dir, "agent.json")
	if err := writeBrigConfig(cfgPath, r.agentConfig(t, dir, secrets, md)); err != nil {
		res.Error = err.Error()
		return
	}
	t0 := time.Now()
	deadline := time.Duration(r.agentTimeout(t.Case)+180) * time.Second
	code, err := runBotbrig(ctx, r.Botbrig, cfgPath, ctrIn+"/run.sh", filepath.Join(dir, "agent.log"), deadline)
	res.WallSec = time.Since(t0).Seconds()
	cleanup() // the key is not needed past the agent run
	if err != nil {
		res.Error = "agent botbrig: " + err.Error()
	} else if code != 0 {
		res.Error = fmt.Sprintf("agent botbrig exited %d (see agent.log)", code)
	}
	r.readTiming(dir, &res)
	if res.AgentExit == 127 {
		res.Error = joinErr(res.Error, t.Contender.Agent+" is not installed in the image (exit 127); rebuild botbrig's image")
	}
	res.SkillsSeen = SkillsSeen(t.Contender.Agent, dir)
	if authFailed(dir) {
		// A bad key or endpoint is the harness's problem, not the agent's: flag it so
		// it is reported as a harness error rather than scored as a loss. (itsy, for
		// one, exits 0 after an API error.)
		res.Error = joinErr(res.Error, "model API refused authentication (401/403): check the key")
	}
	res.Usage = ReadUsage(t.Contender.Agent, dir)
	res.Egress = ReadEgress(filepath.Join(dir, "home", "botbrig-egress.log"))

	// Score: a copy of the workspace with the hidden oracle overlaid, in a
	// network-less container, so nothing the agent left can phone out or see the oracle
	// in advance.
	if err := copyWorkForScoring(t.Case, filepath.Join(dir, "work"), filepath.Join(dir, "score", "work")); err != nil {
		res.Error = joinErr(res.Error, "score copy: "+err.Error())
		return
	}
	if err := copyTree(t.Case.OracleDir(), filepath.Join(dir, "score", "work")); err != nil {
		res.Error = joinErr(res.Error, "oracle overlay: "+err.Error())
		return
	}
	res.Score, err = r.score(ctx, t.Case, dir)
	if err != nil {
		res.Error = joinErr(res.Error, "score: "+err.Error())
	}
}

func (r *Runner) score(ctx context.Context, c *Case, dir string) (Score, error) {
	if err := os.WriteFile(filepath.Join(dir, "score", "in", "score.sh"), []byte(scoreScript(c.ScoreCmd, c.scoreTimeoutSec())), 0o755); err != nil {
		return Score{}, err
	}
	cfg := filepath.Join(dir, "score.json")
	if err := writeBrigConfig(cfg, r.scorerConfig(dir)); err != nil {
		return Score{}, err
	}
	deadline := time.Duration(c.scoreTimeoutSec()+120) * time.Second
	if _, err := runBotbrig(ctx, r.Botbrig, cfg, ctrIn+"/score.sh", filepath.Join(dir, "scorer.log"), deadline); err != nil {
		return Score{}, err
	}
	return readScore(c, filepath.Join(dir, "score", "out"))
}

func readScore(c *Case, out string) (Score, error) {
	exitB, err := os.ReadFile(filepath.Join(out, "score.exit"))
	if err != nil {
		return Score{}, fmt.Errorf("scorer left no score.exit (see scorer.log)")
	}
	var exit int
	fmt.Sscan(string(exitB), &exit)
	f, err := os.Open(filepath.Join(out, "score.log"))
	if err != nil {
		return Score{}, err
	}
	defer f.Close()
	return ParseScore(c.Parser, f, exit, c.MinTests), nil
}

func (r *Runner) readTiming(dir string, res *Result) {
	b, err := os.ReadFile(filepath.Join(dir, "out", "timing.json"))
	if err != nil {
		res.Error = joinErr(res.Error, "no timing.json: the run script did not finish")
		return
	}
	var tm struct {
		StartNS, EndNS int64
		ExitCode       int  `json:"exit_code"`
		TimedOut       bool `json:"timed_out"`
	}
	if err := json.Unmarshal(b, &tm); err != nil {
		res.Error = joinErr(res.Error, "timing.json: "+err.Error())
		return
	}
	var raw map[string]int64
	_ = json.Unmarshal(b, &raw)
	res.AgentSec = float64(raw["end_ns"]-raw["start_ns"]) / 1e9
	res.AgentExit, res.TimedOut = tm.ExitCode, tm.TimedOut
}

func (r *Runner) record(dir string, res Result) {
	b, _ := json.Marshal(res)
	_ = os.WriteFile(filepath.Join(dir, "result.json"), append(b, '\n'), 0o644)
	r.mu.Lock()
	if r.results != nil {
		r.results.Write(append(b, '\n'))
	}
	r.mu.Unlock()
	verdict := "FAIL"
	if res.Score.Pass {
		verdict = "PASS"
	}
	if res.Error != "" {
		verdict += " (" + res.Error + ")"
	}
	r.logf("done  %s/%s/t%02d  %s  %d/%d tests  agent %.1fs  %s",
		res.Case, res.Contender, res.Trial, verdict, res.Score.Passed, res.Score.Total, res.AgentSec, res.Usage.Summary())
}

// writeSecrets puts the model's key in a 0600 file under a private temp folder
// outside the run folder (XDG_RUNTIME_DIR is tmpfs on most systems), named as the
// agent expects it, and returns that folder.
func writeSecrets(md *Model) (string, func(), error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	d, err := os.MkdirTemp(base, "agentbench-secrets.")
	if err != nil {
		return "", func() {}, err
	}
	var once sync.Once
	cleanup := func() { once.Do(func() { os.RemoveAll(d) }) }
	key := "none" // keyless local endpoint; the agents still want a non-empty value
	if md.KeyEnv != "" {
		key = os.Getenv(md.KeyEnv)
	}
	body := fmt.Sprintf("%s=%s\n", keyEnvName(md), shellQuote(key))
	if err := os.WriteFile(filepath.Join(d, "env"), []byte(body), 0o600); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return d, cleanup, nil
}

// copyWorkForScoring copies the agent's workspace for the scorer, leaving out
// build output and VCS data, and (for Go) the agent's own _test.go files: only the
// oracle's tests may count, and a broken agent test file must not fail the build of
// the oracle's tests in the same package. Rust oracles run as their own integration
// test target (cargo test --test oracle), so agent unit tests are not run.
func copyWorkForScoring(c *Case, src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relp, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, relp)
		if d.IsDir() {
			switch d.Name() {
			case "target", ".git", "node_modules":
				if relp != "." {
					return filepath.SkipDir
				}
			}
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if c.Lang == "go" && strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		return copyFile(p, target)
	})
}

var authMarkers = []string{"authentication_error", "Invalid Anthropic API Key", "invalid x-api-key", "Incorrect API key", "API error 401", `"401 `, "401 Unauthorized", "permission_error"}

// authFailed reports whether the agent's output shows the model API rejected the
// key. It reads only the first 64 KiB of each stream: auth fails at the first call.
func authFailed(dir string) bool {
	for _, f := range []string{"agent.stdout", "agent.stderr"} {
		fh, err := os.Open(filepath.Join(dir, "out", f))
		if err != nil {
			continue
		}
		buf := make([]byte, 64<<10)
		n, _ := io.ReadFull(fh, buf)
		fh.Close()
		head := string(buf[:n])
		for _, m := range authMarkers {
			if strings.Contains(head, m) {
				return true
			}
		}
	}
	return false
}

func joinErr(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

func rel(base, p string) string {
	if r, err := filepath.Rel(base, p); err == nil {
		return r
	}
	return p
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relp, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, relp)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			// Never follow links out of a workspace the agent controlled.
			return nil
		case d.Type().IsRegular():
			return copyFile(p, target)
		}
		return nil
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, st.Mode().Perm()|0o200)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (r *Runner) scale() float64 {
	if r.TimeoutScale <= 0 {
		return 1
	}
	return r.TimeoutScale
}

// agentTimeout is the case's agent time limit in seconds, after --timeout-scale.
func (r *Runner) agentTimeout(c *Case) int {
	return int(float64(c.timeoutSec())*r.scale() + 0.5)
}

// checkItsySkillBudget refuses a run in which itsy would get a case's skills
// truncated, which would quietly hand it less guidance than the other agents.
func (r *Runner) checkItsySkillBudget() error {
	hasItsy := false
	for _, c := range r.Matrix.Contenders {
		// Only injected skills are subject to itsy's cap; "as-is" skills are
		// listed by name and read from the file.
		hasItsy = hasItsy || (c.Agent == "itsy" && c.SkillTrigger == "auto")
	}
	if !hasItsy {
		return nil
	}
	for _, c := range r.Cases {
		total := 0
		for _, s := range c.Skills {
			fi, err := os.Stat(filepath.Join(r.Root, "skills", s, "SKILL.md"))
			if err != nil {
				return fmt.Errorf("case %s: skill %s: %w", c.ID, s, err)
			}
			total += int(fi.Size())
		}
		if total > itsySkillBudget {
			return fmt.Errorf("case %s: its skills total %d bytes; itsy truncates injected skills at about %d, so it would see less than the other agents", c.ID, total, itsySkillBudget)
		}
	}
	return nil
}
