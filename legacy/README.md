# agent-test-framework

> Archived: the original hax-vs-omp bash harness. Paths below are relative to this folder. The current harness is `agentbench`; see ../README.md.

A small, hermetic harness for comparing terminal coding agents head-to-head on
the **same task, model, skills, and machine** — measuring *time to a successful,
verified result*.

## The problem

"Which agent is faster/better on my box?" is easy to ask and hard to answer
fairly. Two agents can appear to differ when the real difference is the model
they reached, the context window they got, the skills they loaded, or whether
one quietly fell back to a cloud endpoint. A fair comparison has to pin all of
that down and judge success objectively — not by eyeballing output.

This harness does that for two agents at a time (currently **hax** and **omp**),
runs each one-shot on an identical task in a throwaway directory, times it, and
decides pass/fail with a script — no human judgement in the loop. It also audits
each run and **excludes any trial that leaked to a cloud model**, so a "same
machine" claim is actually enforced rather than assumed.

The current task: *write `pi.py` that prints pi to 50 decimal places*, checked
against a reference. Swap the task to benchmark anything else (see
[Common tasks](#common-tasks)).

## Prerequisites

- **Ollama** running locally, serving the model both agents will use.
  - The daemon **must** have a fixed context window, or the harness refuses to
    run (it would otherwise compare agents at different context sizes):
    ```sh
    sudo systemctl edit ollama       # add: Environment=OLLAMA_CONTEXT_LENGTH=131072
    sudo systemctl restart ollama
    ```
  - The model pulled locally: `ollama pull qwen3-coder-next:latest`.
- **hax** built at `~/src/tools/hax/build/hax` (or point `HAX_BIN` elsewhere).
- **omp** (oh-my-pi) installed at `~/.bun/bin/omp` (or point `OMP_BIN` elsewhere).
- Standard tools: `bash`, `python3`, `curl`, `systemctl`, `jq`-free (uses python).

## Quick start

```sh
cd ~/src/tools/agent-test-framework
TRIALS=5 ./run_bench.sh
```

Output ends with per-agent pass rate and median time-to-success:

```
==================== RESULTS (5 trials each) ====================
hax : 5/5 passed, median time-to-success 40.46s
omp : 5/5 passed, median time-to-success 85.97s
```

Failing trials keep their working directory for inspection; passing ones are
cleaned up.

## How it works

Each trial runs one agent, one-shot, in a fresh temp directory seeded with an
identical skill, then the oracle decides success. Trials interleave
(`hax, omp, hax, omp, …`) so any thermal or memory drift hits both equally.

```mermaid
flowchart LR
    A[fresh temp workdir] --> B[copy shared skill<br/>into .agents/skills]
    B --> C[run agent one-shot<br/>-p, no session, auto-approve]
    C --> D[time the invocation]
    D --> E{oracle:<br/>task/check.sh}
    E -->|pass| F[record time]
    E -->|fail| G[keep workdir]
    C --> H{omp only:<br/>audit log for :cloud}
    H -->|cloud used| I[mark TAINTED,<br/>exclude trial]
```

The fairness controls it enforces:

| Control | How |
| --- | --- |
| Same model | Both target the same local Ollama tag on `127.0.0.1:11434`. |
| Same context | Refuses to run unless the daemon pins `OLLAMA_CONTEXT_LENGTH`. |
| Same skill | Identical `SKILL.md` copied into each run's `./.agents/skills`. |
| Same task | One `task/PROMPT.txt`, fed verbatim to both agents. |
| Same oracle | `task/check.sh` — scriptable, binary pass/fail. |
| Same machine | Any omp trial that used a `:cloud` model is flagged and excluded. |

Full rationale and the residual asymmetries are in
[`FAIRNESS.md`](FAIRNESS.md). Results from the first real run, plus the
environment bugs found along the way (cloud fallback, stdin hang, runaway
timeouts, KV-cache path bleed), are in [`FINDINGS.md`](FINDINGS.md).

## Configuration

All knobs are environment variables read at the top of `run_bench.sh`:

| Variable | Default | Purpose |
| --- | --- | --- |
| `TRIALS` | `5` | Trials per agent. More trials → a more stable median. |
| `PER_RUN_TIMEOUT` | `300` | Seconds before a single run is force-killed. |
| `HAX_BIN` | `$HOME/src/tools/hax/build/hax` | hax binary. |
| `OMP_BIN` | `$HOME/.bun/bin/omp` | omp binary. |
| `OMP_CONFIG` | `$HOME/.omp/agent/config.local.yml` | omp config overlay to load. |
| `OMP_LOG_DIR` | `$HOME/.omp/logs` | Where omp logs live (used by the cloud audit). |
| `OLLAMA_CONTEXT_LENGTH_OK` | unset | Set to `1` to bypass the context-length preflight (acknowledges a deliberate mismatch). |

The model tag is set by the `MODEL=` line near the top of the script.

## Common tasks

**Benchmark a different task.** Edit three files under `task/`:

- `task/PROMPT.txt` — the instruction sent to both agents. Keep it explicit
  about writing to a *relative* path in the current directory (some agents
  otherwise emit absolute paths that land outside the trial workdir).
- `task/check.sh` — the oracle. Takes the workdir as `$1`, exits `0` for
  success. Keep it deterministic and side-effect free.
- Optional reference data (e.g. `task/reference_pi.txt`).

**Change the shared skill.** Replace or add directories under
`skills/<name>/SKILL.md`. Everything in `skills/` is copied into each run's
`.agents/skills/`, which both agents discover.

**Change the model.** Edit `MODEL=` in `run_bench.sh`, and make sure the tag is
pulled in Ollama.

**Run under a sanitizer/other hax build.** `HAX_BIN=~/src/tools/hax/build-asan/hax ./run_bench.sh`.

## Project structure

```
agent-test-framework/
├── run_bench.sh                         # the driver: preflight, warm, trials, results
├── README.md
├── FAIRNESS.md                          # what is held equal, and the residual gaps
├── FINDINGS.md                          # results + environment bugs found
├── task/
│   ├── PROMPT.txt                       # the instruction given to both agents
│   ├── reference_pi.txt                 # expected answer (task-specific)
│   └── check.sh                         # oracle: pass/fail for a workdir
├── skills/
│   └── high-precision-arithmetic/
│       └── SKILL.md                     # the identical skill both agents load
├── bench_final.log                      # captured 5-trial run
└── bench_run.log                        # captured earlier 3-trial run
```

## Gotchas worth knowing

These bit during development and are documented in `FINDINGS.md`; the harness now
guards against them:

- **omp cloud fallback.** If omp's configured provider is unreachable, it can
  silently fall back to an Ollama `:cloud` model. The harness audits every omp
  trial and excludes any that did. (Also worth fixing in your omp config so
  everyday local work doesn't leak to cloud.)
- **omp stdin hang.** omp blocks on startup if stdin is not a closed pipe; the
  harness runs it with `</dev/null` and `--no-pty`.
- **KV-cache path bleed.** A long-lived warm Ollama session can bleed a stale
  working directory into generations. The harness unloads and reloads the model
  before each run to start from a clean cache.
