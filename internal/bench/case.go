package bench

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Case is one benchmark task. On disk it is a folder under cases/:
//
//	case.json   this struct
//	prompt.md   the instruction given verbatim to every agent
//	seed/       the starting workspace (optional; empty if absent)
//	oracle/     hidden tests, overlaid onto a copy of the agent's workspace at scoring
//	            time; never mounted into the agent's container
//	reference/  a known-good solution overlaid onto seed/, used by `agentbench selftest`
//	            to prove the oracle accepts a correct answer
type Case struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Lang            string   `json:"lang"`       // go | rust
	Difficulty      string   `json:"difficulty"` // easy | medium | hard
	TimeoutSec      int      `json:"timeout_sec"`
	Skills          []string `json:"skills"`
	ScoreCmd        string   `json:"score_cmd"`
	Parser          string   `json:"parser"` // go-test-json | cargo-test
	ScoreTimeoutSec int      `json:"score_timeout_sec"`
	// MinTests guards against an oracle that silently runs nothing: a score with
	// fewer parsed tests than this is a failure.
	MinTests int `json:"min_tests"`

	Dir string `json:"-"`
}

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func (c *Case) PromptPath() string   { return filepath.Join(c.Dir, "prompt.md") }
func (c *Case) SeedDir() string      { return filepath.Join(c.Dir, "seed") }
func (c *Case) OracleDir() string    { return filepath.Join(c.Dir, "oracle") }
func (c *Case) ReferenceDir() string { return filepath.Join(c.Dir, "reference") }
func (c *Case) timeoutSec() int      { return defInt(c.TimeoutSec, 900) }
func (c *Case) scoreTimeoutSec() int { return defInt(c.ScoreTimeoutSec, 300) }
func defInt(v, d int) int {
	if v > 0 {
		return v
	}
	return d
}

// LoadCase reads and validates cases/<id>/case.json.
func LoadCase(dir string) (*Case, error) {
	b, err := os.ReadFile(filepath.Join(dir, "case.json"))
	if err != nil {
		return nil, err
	}
	var c Case
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s/case.json: %w", dir, err)
	}
	c.Dir = dir
	if c.ID != filepath.Base(dir) || !idRE.MatchString(c.ID) {
		return nil, fmt.Errorf("%s: id %q must match its folder name and %s", dir, c.ID, idRE)
	}
	switch c.Lang {
	case "go", "rust":
	default:
		return nil, fmt.Errorf("case %s: lang must be go or rust, got %q", c.ID, c.Lang)
	}
	switch c.Parser {
	case "go-test-json", "cargo-test":
	default:
		return nil, fmt.Errorf("case %s: parser must be go-test-json or cargo-test, got %q", c.ID, c.Parser)
	}
	if c.ScoreCmd == "" {
		return nil, fmt.Errorf("case %s: score_cmd is required", c.ID)
	}
	if _, err := os.Stat(c.PromptPath()); err != nil {
		return nil, fmt.Errorf("case %s: %w", c.ID, err)
	}
	if st, err := os.Stat(c.OracleDir()); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("case %s: oracle/ folder is required", c.ID)
	}
	return &c, nil
}

// LoadCases loads every case under root, sorted by id. If ids is non-empty
// (and not just "*"), only those cases are returned, in the order given.
func LoadCases(root string, ids []string) ([]*Case, error) {
	all := map[string]*Case{}
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		c, err := LoadCase(filepath.Join(root, e.Name()))
		if err != nil {
			return nil, err
		}
		all[c.ID] = c
		names = append(names, c.ID)
	}
	sort.Strings(names)
	if len(ids) == 0 || (len(ids) == 1 && ids[0] == "*") {
		ids = names
	}
	out := make([]*Case, 0, len(ids))
	for _, id := range ids {
		c, ok := all[id]
		if !ok {
			return nil, fmt.Errorf("unknown case %q (have: %s)", id, strings.Join(names, ", "))
		}
		out = append(out, c)
	}
	return out, nil
}

// HashTree returns a sha256 over every regular file under dir (path + content),
// so a run's manifest pins exactly which case and skill bytes it used.
func HashTree(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		fmt.Fprintf(h, "%s\x00", filepath.ToSlash(rel))
		_, err = io.Copy(h, f)
		return err
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}
