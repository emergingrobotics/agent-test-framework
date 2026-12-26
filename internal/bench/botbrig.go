package bench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

type mountPair struct {
	Src  string `json:"src"`
	Dest string `json:"dest"`
}

// brigConfig is the subset of botbrig's config schema the harness writes.
type brigConfig struct {
	Image     string         `json:"image"`
	Workspace map[string]any `json:"workspace"`
	Network   map[string]any `json:"network"`
	Mounts    map[string]any `json:"mounts"`
}

func writeBrigConfig(path string, c brigConfig) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// runBotbrig launches `botbrig -c cfg -- bash <script>` and waits, with a hard
// deadline. botbrig runs `podman run --rm` in the foreground, so the container
// lives exactly as long as this child. Output goes to logPath.
func runBotbrig(ctx context.Context, bin, cfg, script, logPath string, deadline time.Duration) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	logf, err := os.Create(logPath)
	if err != nil {
		return -1, err
	}
	defer logf.Close()
	cmd := exec.CommandContext(ctx, bin, "-c", cfg, "--", "bash", "-l", script)
	cmd.Dir = filepath.Dir(cfg)
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.Stdin = nil
	// botbrig traps signals to tear down its sidecars: send TERM first, KILL later.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 30 * time.Second
	err = cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return 0, nil
	case ctx.Err() == context.DeadlineExceeded:
		return -1, fmt.Errorf("botbrig exceeded %s and was stopped", deadline)
	case errors.As(err, &ee):
		return ee.ExitCode(), nil
	default:
		return -1, err
	}
}

// BotbrigVersion reports the launcher's git commit when it resolves into a checkout.
// It records the launcher's file name, not its path, so a manifest can be shared
// without exposing the machine's directory layout.
func BotbrigVersion(bin string) string {
	p, err := exec.LookPath(bin)
	if err != nil {
		return "not found"
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	out, err := exec.Command("git", "-C", filepath.Dir(p), "describe", "--always", "--dirty").Output()
	if err != nil {
		return filepath.Base(p)
	}
	return filepath.Base(p) + " @ " + string(trimNL(out))
}

// ImageID returns the local image id for ref, so a run pins the exact image.
func ImageID(ref string) string {
	out, err := exec.Command("podman", "image", "inspect", "--format", "{{.Id}}", ref).Output()
	if err != nil {
		return "unknown (podman image inspect failed)"
	}
	return string(trimNL(out))
}

func trimNL(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
