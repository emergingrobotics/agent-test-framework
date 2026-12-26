// Command agentbench runs coding agents (Claude Code, pi, itsy) head to head on
// Go and Rust tasks inside botbrig containers, scores each result with a hidden
// oracle in a network-less container, and writes every trial and a comparison
// report into a fresh run folder.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/emergingrobotics/agent-test-framework/internal/bench"
)

const usage = `usage: agentbench <command> [flags]

commands:
  run       run a matrix of agents x models x cases; output to a new run folder
  report    write a comparison report from one or more run folders
  selftest  prove each case's oracle passes its reference and fails its seed
  list      list the cases

run 'agentbench <command> -h' for its flags.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(ctx, os.Args[2:])
	case "report":
		err = cmdReport(os.Args[2:])
	case "selftest":
		err = cmdSelftest(ctx, os.Args[2:])
	case "list":
		err = cmdList(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentbench:", err)
		os.Exit(1)
	}
}

// root is the framework folder holding cases/ and skills/: the working
// directory, or AGENTBENCH_ROOT.
func root() string {
	if r := os.Getenv("AGENTBENCH_ROOT"); r != "" {
		return r
	}
	wd, _ := os.Getwd()
	return wd
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func cmdRun(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	matrix := fs.String("m", "matrices/foundation.json", "matrix file")
	casesF := fs.String("cases", "", "comma-separated case ids (default: the matrix's list)")
	only := fs.String("contenders", "", "comma-separated contender labels to keep (default: all)")
	trials := fs.Int("trials", 0, "override the matrix's trial count")
	out := fs.String("out", "runs", "folder that holds run folders")
	id := fs.String("id", "", "run id: the run folder's name (default: <matrix>-<timestamp>)")
	jobs := fs.Int("j", 1, "trials to run at once")
	resume := fs.Bool("resume", false, "finish an existing run folder, skipping scored trials")
	dry := fs.Bool("dry-run", false, "print the plan and one trial's botbrig config; run nothing")
	brig := fs.String("botbrig", "botbrig", "botbrig launcher")
	tscale := fs.Float64("timeout-scale", 1, "multiply every case's agent time limit (same for all contenders)")
	fs.Parse(args)

	m, err := bench.LoadMatrix(*matrix)
	if err != nil {
		return err
	}
	if *trials > 0 {
		m.Trials = *trials
	}
	if keep := splitList(*only); len(keep) > 0 {
		want := map[string]bool{}
		for _, k := range keep {
			want[k] = true
		}
		var cs []*bench.Contender
		for _, c := range m.Contenders {
			if want[c.Label] {
				cs = append(cs, c)
			}
		}
		if len(cs) == 0 {
			return fmt.Errorf("no contender matches %s", *only)
		}
		m.Contenders = cs
	}
	ids := m.Cases
	if c := splitList(*casesF); len(c) > 0 {
		ids = c
	}
	cases, err := bench.LoadCases(filepath.Join(root(), "cases"), ids)
	if err != nil {
		return err
	}
	runID := *id
	if runID == "" {
		runID = m.Name + "-" + time.Now().Format("20060102-150405")
	}
	runDir, err := filepath.Abs(filepath.Join(*out, runID))
	if err != nil {
		return err
	}
	r := &bench.Runner{Root: root(), Matrix: m, Cases: cases, RunDir: runDir,
		Botbrig: *brig, Jobs: *jobs, Resume: *resume, DryRun: *dry, TimeoutScale: *tscale, Log: os.Stdout}
	fmt.Printf("run %s: %d case(s) x %d contender(s) x %d trial(s) -> %s\n",
		runID, len(cases), len(m.Contenders), m.Trials, runDir)
	runErr := r.Run(ctx)
	if *dry {
		return runErr
	}
	if rs, err := bench.LoadResults([]string{runDir}); err == nil && len(rs) > 0 {
		var buf bytes.Buffer
		bench.WriteReport(&buf, "agentbench: "+runID, rs)
		if err := os.WriteFile(filepath.Join(runDir, "report.md"), buf.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Printf("\n%s\nreport: %s\n", buf.String(), filepath.Join(runDir, "report.md"))
	}
	return runErr
}

func cmdReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	out := fs.String("o", "", "write the report here (default: stdout)")
	title := fs.String("title", "agentbench comparison", "report title")
	fs.Parse(args)
	if fs.NArg() == 0 {
		return fmt.Errorf("report: name one or more run folders")
	}
	rs, err := bench.LoadResults(fs.Args())
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	bench.WriteReport(&buf, *title, rs)
	if *out == "" {
		_, err = os.Stdout.Write(buf.Bytes())
		return err
	}
	return os.WriteFile(*out, buf.Bytes(), 0o644)
}

func cmdSelftest(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("selftest", flag.ExitOnError)
	casesF := fs.String("cases", "", "comma-separated case ids (default: all)")
	local := fs.Bool("local", false, "score on the host (go, cargo) instead of in a botbrig container")
	image := fs.String("image", "ghcr.io/gherlein/botbrig:latest", "botbrig image for the scorer")
	brig := fs.String("botbrig", "botbrig", "botbrig launcher")
	scratch := fs.String("scratch", "runs/_selftest", "scratch folder (replaced per case)")
	fs.Parse(args)
	cases, err := bench.LoadCases(filepath.Join(root(), "cases"), splitList(*casesF))
	if err != nil {
		return err
	}
	abs, err := filepath.Abs(*scratch)
	if err != nil {
		return err
	}
	return bench.SelfTest(ctx, cases, *image, *brig, abs, *local, os.Stdout)
}

func cmdList(args []string) error {
	cases, err := bench.LoadCases(filepath.Join(root(), "cases"), nil)
	if err != nil {
		return err
	}
	for _, c := range cases {
		fmt.Printf("%-22s %-5s %-7s skills=%s  %s\n", c.ID, c.Lang, c.Difficulty, strings.Join(c.Skills, ","), c.Title)
	}
	return nil
}
