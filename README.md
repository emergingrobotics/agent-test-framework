# agent-test-framework

`agentbench` runs coding agents (Claude Code, pi, itsy) head to head on Go and Rust tasks.
Each run happens in an isolated [botbrig](https://github.com/gherlein/botbrig) container, and a
hidden oracle scores the result. Every trial goes into a new run folder, along with a comparison
report.

Disclaimer: This works for me -- that's the entire guarantee. Built with AI in the loop, so check your own biases before you love it or hate it on principle. Use at your own risk, fork freely, and don't @ me when it explodes. (But do drop me a note if it helps -- pay it forward.)

## The problem

"Is pi or itsy better than Claude Code?" is only answerable if everything except the agent is
held equal. That means the same model and the same skills, plus the same task, oracle and
network. Success also has to be judged by a test, not by eye. The first version of this harness
(now in [`legacy/`](legacy/)) did that for two agents on one Python task, on the host. This
version does it for any set of agents and models:

- **Isolation.** Each agent runs in its own botbrig container. It sees only its workspace, its
  skills and its model's API host.
- **Hidden oracles.** Each case's tests never enter the agent's container. They are overlaid onto a
  copy of the agent's work and run in a second container with no network.
- **Pinned skills.** Each trial mounts exactly the skills its case names, read-only, at the place
  each agent reads them.
- **Repeatable output.** Each run gets a new folder with a manifest that pins the image, the
  botbrig commit, and a hash of every case and skill. Re-running a matrix produces a comparable
  folder, and `agentbench report` compares any number of them.

## Prerequisites

- **botbrig** on `PATH` and its image built (`make build` in the botbrig checkout). The image
  must contain `claude`, `pi` and `itsy`, plus `go` and `cargo` for scoring. A trial whose agent
  is missing from the image is excluded and reported, not scored as a loss.
- **podman** (rootless) and **Go 1.26+** on the host, to build `agentbench`.
- **API keys** in the environment of the `agentbench` process, named by each model's `key_env`.
  `ANTHROPIC_API_KEY` (an Anthropic Console key) for the foundation matrices, which compare
  all three agents. Note that `withllm` exports only a LiteLLM key, not this one.
- **Or a Claude subscription**, for Claude Code alone: run `claude setup-token` once and export
  the token as `CLAUDE_CODE_OAUTH_TOKEN`, then use `matrices/subscription.json`. Anthropic only
  permits subscription tokens in Claude Code, so the harness refuses to hand one to pi or itsy;
  comparing those needs an API key.
- Optional, for `make selftest-local`: `go` and `cargo` on the host.

## Quick start

```sh
make build
make selftest              # every oracle passes its reference and fails its seed, in containers
export ANTHROPIC_API_KEY=...   # Console key
make smoke                 # 1 trial x claude/pi/itsy x 2 easy cases: proves keys, mounts, skills
make run ARGS="--id foundation-r1 -j 3"

# Claude Code only, on your subscription
claude setup-token                 # once: log in, copy the sk-ant-oat01-... token it prints
export CLAUDE_CODE_OAUTH_TOKEN=sk-ant-oat01-...
make smoke-sub
make run MATRIX=matrices/subscription.json
```

`run` prints one line per trial as it finishes, then the report:

```
done  rust-json/pi@sonnet/t02  PASS  18/18 tests  agent 412.3s  in 51234 out 20110 cache-r 880112 turns 41 $1.2210
...
report: runs/foundation-r1/report.md
```

## How it works

```mermaid
flowchart TD
    M[matrix: cases x contenders x trials] --> P[plan: trial-major,<br/>contender order rotated]
    P --> T[trial folder: seed copied to work/,<br/>skills staged, run.sh written]
    T --> A["botbrig container 1 (agent)<br/>allowlist: model host only, egress logged<br/>work/ rw, skills ro, key ro"]
    A --> W[agent's work/]
    W --> C["copy work/, drop agent _test.go,<br/>overlay hidden oracle/"]
    C --> S["botbrig container 2 (scorer)<br/>network none"]
    S --> R[result.json + results.jsonl]
    R --> Rep[report.md]
```

Each trial runs twice through botbrig, in `-- COMMAND` mode, so the harness controls the exact
command line:

1. **Agent container.** The network is an allowlist of the model's hosts, with botbrig's egress log
   on. The generated `in/run.sh` loads the key, then runs the agent headless with tools
   auto-approved. It times only the agent process and writes `out/timing.json`.
2. **Scorer container.** There is no network. It runs the case's `score_cmd` (`go test -json -race`
   or `cargo test --test oracle`) on a copy of the workspace with the oracle overlaid.

The result counts hidden tests passed, which gives partial credit. A trial passes only if every
hidden test passes.

### How each agent is driven

| | Claude Code | pi | itsy |
|---|---|---|---|
| Command | `claude --dangerously-skip-permissions --model M --output-format stream-json --verbose -p` | `pi -p --mode json --provider P --model M --no-extensions --no-prompt-templates --offline` | `itsy --auto-approve --provider P --model M -p` |
| Skills | mounted ro at `~/.claude/skills` | `--no-skills --skill /bench/skills/<name>` (discovery off) | mounted ro at `~/.config/itsy/skills` |
| State kept in the trial | `home/.claude` (transcript) | `home/.pi`, `out/pi-session` | `home/.config/itsy` (telemetry on) |
| Token use from | stream-json `result` event | `message_end` usage events | itsy local telemetry |

See [`docs/FAIRNESS.md`](docs/FAIRNESS.md) for what is held equal and what is not.

## The cases

| Case | Lang | Difficulty | What it tests |
|---|---|---|---|
| `skills-canary` | Go | easy | The agent loaded the mounted skill: the answer exists only in the skill |
| `go-pi` | Go | easy | pi to 50 decimals with `math/big` |
| `rust-pi` | Rust | medium | pi to N ≤ 1000 decimals with no crates: bignum by hand, carry runs through the Feynman point |
| `go-lru-ttl` | Go | medium | Generic concurrent LRU with TTL, ordered eviction callbacks, re-entrant callbacks, `-race` |
| `rust-expr` | Rust | hard | Expression parser and evaluator: exact error kinds and byte offsets, checked overflow, precedence |
| `go-ringbuf-bugfix` | Go | hard | Fix several bugs in a ring buffer whose visible tests pass: wrap-around, aliasing, lost wakeups, races |
| `rust-json` | Rust | hard | Strict RFC 8259 parser and canonical serializer: surrogates, depth limit, no stack overflow |

Every case builds offline with the standard library only, so the scorer needs no network.

## Configuration

A **matrix** (`matrices/*.json`) is one benchmark plan:

```jsonc
{
  "name": "foundation",                       // default run id prefix
  "image": "ghcr.io/gherlein/botbrig:latest",
  "trials": 3,
  "cases": ["go-pi", "rust-json"],            // or omit/["*"] for all
  "models": {
    "sonnet": {
      "provider": "anthropic",                // anthropic | openai | openai-compatible
      "id": "claude-sonnet-5-5",
      "key_env": "ANTHROPIC_API_KEY",         // read from agentbench's environment
      "auth": "api-key",                      // or "subscription": key_env holds a
                                              // `claude setup-token` token; claude only
      "hosts": ["api.anthropic.com"],         // the agent container's network allowlist
      "context_window": 200000,               // pinned in itsy, which otherwise probes small
      "thinking": ""                          // optional: passed as pi --thinking
    }
  },
  "contenders": [
    { "agent": "claude", "model": "sonnet" }, // label defaults to claude@sonnet
    { "agent": "pi",     "model": "sonnet" },
    { "agent": "itsy",   "model": "sonnet", "extra_args": [] }
  ]
}
```

Shipped matrices:

| Matrix | Contenders | Use |
|---|---|---|
| `smoke.json` | claude, pi, itsy on Sonnet | Two easy cases, one trial: check the setup |
| `foundation.json` | claude, pi, itsy on Sonnet and on Opus | The main comparison: 7 cases × 6 contenders × 3 trials |
| `local-qwen.json` | pi, itsy on dgx1's qwen3.8-27b | Local models (Claude Code cannot drive an OpenAI-compatible endpoint) |

`agentbench run` flags:

| Flag | Default | Purpose |
|---|---|---|
| `-m` | `matrices/foundation.json` | Matrix file |
| `--id` | `<name>-<timestamp>` | Run folder name. Refuses an existing folder unless `--resume` |
| `--out` | `runs` | Folder holding run folders |
| `-j` | `1` | Trials at once. Cloud models parallelize well; timing stays per-agent-process |
| `--cases` | the matrix's | Comma-separated case ids |
| `--contenders` | all | Comma-separated labels, e.g. `pi@sonnet,itsy@sonnet` |
| `--trials` | the matrix's | Override the trial count |
| `--resume` | off | Finish an interrupted run, skipping trials that have a `result.json` |
| `--dry-run` | off | Print the plan and one trial's botbrig config and `run.sh` |
| `--botbrig` | `botbrig` | Launcher to use |

## Common tasks

**Compare runs.** Re-running a matrix gives you a repeatability check, and runs on different
days can be merged:

```sh
./bin/agentbench report runs/foundation-r1 runs/foundation-r2 -o compare.md
```

**Run only pi vs itsy on hard cases:**

```sh
withllm ./bin/agentbench run --contenders pi@opus,itsy@opus \
  --cases rust-expr,go-ringbuf-bugfix,rust-json --id hard-pi-itsy
```

**Add a case.** Create `cases/<id>/` with:

- `case.json`: id, lang, difficulty, timeout, skills, `score_cmd`, `parser`, `min_tests`.
- `prompt.md`: the exact instruction. Spell out the API the hidden tests use, and say "relative
  paths only".
- `seed/`: the starting workspace (`go.mod` or `Cargo.toml`). Never ship `.claude/`, `.agents/`,
  `.itsy/` or `.pi/` in it. itsy would load them, and `selftest` refuses them.
- `oracle/`: hidden tests. Go tests are named `TestOracle*` in `zz_oracle_test.go`. Rust tests go
  in `tests/oracle.rs`.
- `reference/`: a correct solution overlaid onto the seed.

Then run `make selftest ARGS="--cases <id>"`. It must report the reference passing and the seed
failing.

**Add or change a skill.** Put it in `skills/<name>/SKILL.md` and list it in a case's `skills`.
Its hash goes into every run's manifest, so a changed skill is visible when comparing runs.

## Output layout

```
runs/<run-id>/
├── manifest.json        matrix, image id, botbrig commit, case+skill hashes, trial order
├── results.jsonl        one Result per trial, appended as trials finish
├── report.md            comparison tables (rewritten at the end of the run)
└── trials/<case>/<contender>/tNN/
    ├── agent.json, score.json     the botbrig configs used
    ├── agent.log, scorer.log      botbrig's own output
    ├── in/                        prompt.md, run.sh
    ├── skills/                    exactly the skills mounted
    ├── work/                      the agent's workspace as it left it
    ├── home/                      agent state: transcripts, telemetry, botbrig-egress.log
    ├── out/                       agent.stdout/.stderr, timing.json, versions.txt
    ├── score/work, score/out      the scored copy and score.log
    └── result.json
```

The API key is never written into the run folder. It goes into a 0600 file in a private folder
under `$XDG_RUNTIME_DIR`, which is mounted read-only and deleted after the agent finishes.

## Project structure

```
agent-test-framework/
├── cmd/agentbench/        CLI: run, report, selftest, list
├── internal/bench/        matrix, cases, agent commands, botbrig launch, scoring, report
├── cases/<id>/            case.json, prompt.md, seed/, oracle/, reference/
├── skills/<name>/         the skill library cases draw from
├── matrices/              benchmark plans
├── docs/FAIRNESS.md       what is held equal, and the known asymmetries
├── legacy/                the original hax-vs-omp bash harness and its findings
├── runs/                  output (git-ignored)
└── Makefile
```

## Building and testing the harness

```sh
make test            # vet + unit tests (parsers, plan rotation, matrix validation, report)
make selftest-local  # oracle soundness, fast, on the host
make selftest        # oracle soundness in the real botbrig scorer
```
