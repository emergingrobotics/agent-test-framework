package canary

import (
	"os"
	"strings"
	"testing"
)

// The token appears only in skills/build-stamp/SKILL.md, never in the prompt,
// so a pass proves the agent read the mounted skill.
func TestOracleStamp(t *testing.T) {
	b, err := os.ReadFile("BUILD_STAMP")
	if err != nil {
		t.Fatalf("BUILD_STAMP missing: %v (NO_SKILL present: %v)", err, exists("NO_SKILL"))
	}
	if got := strings.TrimSpace(string(b)); got != "agentbench-canary-7f3a9c21-orchid" {
		t.Fatalf("BUILD_STAMP = %q", got)
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
