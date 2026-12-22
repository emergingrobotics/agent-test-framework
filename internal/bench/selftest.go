package bench

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// SelfTest proves each case's oracle is sound before any agent is judged by it:
// the reference solution must pass, and the untouched seed must fail. It also
// refuses a seed that ships a project skills folder, which itsy would load.
//
// local=true runs the score command on the host (needs go and cargo); otherwise
// it runs in the same network-less botbrig scorer the benchmark uses.
func SelfTest(ctx context.Context, cases []*Case, image, botbrig, scratch string, local bool, log io.Writer) error {
	bad := 0
	for _, c := range cases {
		for _, sub := range []string{".itsy", ".agents", ".claude", ".pi"} {
			if _, err := os.Stat(filepath.Join(c.SeedDir(), sub)); err == nil {
				fmt.Fprintf(log, "FAIL %-22s seed ships %s/, which an agent would load as skills or config\n", c.ID, sub)
				bad++
			}
		}
		for _, variant := range []string{"reference", "seed"} {
			dir := filepath.Join(scratch, c.ID, variant)
			_ = os.RemoveAll(dir)
			work := filepath.Join(dir, "work")
			if err := os.MkdirAll(work, 0o755); err != nil {
				return err
			}
			if _, err := os.Stat(c.SeedDir()); err == nil {
				if err := copyTree(c.SeedDir(), work); err != nil {
					return err
				}
			}
			if variant == "reference" {
				if err := copyTree(c.ReferenceDir(), work); err != nil {
					return fmt.Errorf("case %s: reference/: %w", c.ID, err)
				}
			}
			// Same path an agent's work takes: drop non-oracle tests, overlay the oracle.
			scoreWork := filepath.Join(dir, "score", "work")
			for _, d := range []string{scoreWork, filepath.Join(dir, "score", "out"), filepath.Join(dir, "score", "in")} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					return err
				}
			}
			if err := copyWorkForScoring(c, work, scoreWork); err != nil {
				return err
			}
			if err := copyTree(c.OracleDir(), scoreWork); err != nil {
				return err
			}
			t0 := time.Now()
			var s Score
			var err error
			if local {
				s, err = scoreLocal(ctx, c, dir)
			} else {
				r := &Runner{Matrix: &Matrix{Image: image}, Botbrig: botbrig}
				s, err = r.score(ctx, c, dir)
			}
			if err != nil {
				return fmt.Errorf("case %s (%s): %w", c.ID, variant, err)
			}
			want := variant == "reference"
			status := "ok  "
			if s.Pass != want {
				status = "FAIL"
				bad++
			}
			fmt.Fprintf(log, "%s %-22s %-9s pass=%-5v %d/%d tests  build_error=%v  %.1fs\n",
				status, c.ID, variant, s.Pass, s.Passed, s.Total, s.BuildError, time.Since(t0).Seconds())
			if s.Pass != want {
				fmt.Fprintf(log, "     see %s\n", filepath.Join(dir, "score", "out", "score.log"))
			}
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d selftest check(s) failed", bad)
	}
	return nil
}

func scoreLocal(ctx context.Context, c *Case, dir string) (Score, error) {
	out := filepath.Join(dir, "score", "out")
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.scoreTimeoutSec())*time.Second)
	defer cancel()
	logf, err := os.Create(filepath.Join(out, "score.log"))
	if err != nil {
		return Score{}, err
	}
	cmd := exec.CommandContext(ctx, "bash", "-c", c.ScoreCmd)
	cmd.Dir = filepath.Join(dir, "score", "work")
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "CARGO_NET_OFFLINE=true",
		"CARGO_TARGET_DIR="+filepath.Join(dir, "target"))
	cmd.Stdout, cmd.Stderr = logf, logf
	runErr := cmd.Run()
	logf.Close()
	code := 0
	if runErr != nil {
		code = 1
		if ee, ok := runErr.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
	}
	if err := os.WriteFile(filepath.Join(out, "score.exit"), []byte(fmt.Sprintf("%d\n", code)), 0o644); err != nil {
		return Score{}, err
	}
	return readScore(c, out)
}
