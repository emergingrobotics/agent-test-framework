# Extending agentbench

How to add a case, a skill, a model, an agent, or a whole experiment. Each section lists every
file to touch and how to check the result before spending hours of model time.

```mermaid
flowchart LR
    M[matrix<br/>matrices/*.json] -->|models, contenders| R[agentbench run]
    C[case<br/>cases/id/] -->|prompt, seed, skills| R
    S[skills/name/SKILL.md] --> R
    R -->|one botbrig container per trial| T[runs/id/trials/...]
    T -->|oracle overlaid in a network-less container| SC[result.json]
    SC --> REP[report.md]
    REP -->|scripts/archive-runs.sh| RES[results/experiment/]
```

## Add a case

A case is a folder under `cases/<id>/`:

| Path | Purpose |
|---|---|
| `case.json` | Metadata and scoring, below |
| `prompt.md` | The instruction, given verbatim to every agent |
| `seed/` | The starting workspace: `go.mod` or `Cargo.toml`, plus any starting code |
| `oracle/` | Hidden tests, overlaid onto a copy of the agent's workspace at scoring time. Never mounted into the agent's container |
| `reference/` | A correct solution overlaid onto `seed/`. `selftest` uses it to prove the oracle accepts a right answer |

`case.json` fields:

| Field | Example | Meaning |
|---|---|---|
| `id` | `"rust-expr"` | Must match the folder name |
| `title` | `"Integer expression parser"` | Shown in reports |
| `lang` | `"rust"` | `go` or `rust` |
| `difficulty` | `"hard"` | `easy`, `medium` or `hard`; reports group by it |
| `timeout_sec` | `1500` | The agent's time limit, before `--timeout-scale` |
| `skills` | `["rust-std-only"]` | Folders under `skills/` mounted for this case, for every agent |
| `score_cmd` | `"cargo test --offline --test oracle 2>&1"` | Run in the scorer container after the oracle is overlaid |
| `parser` | `"cargo-test"` | `cargo-test`, or `go-test-json` for `go test -json` output |
| `score_timeout_sec` | `300` | Optional limit for the scoring command |
| `min_tests` | `14` | A score with fewer parsed tests counts as a failure. This catches an oracle that silently ran nothing |

Rules that keep a case fair and scoreable:

- **Offline.** It builds with the standard library only. The scorer has no network.
- **Explicit API.** The prompt spells out every name and signature the hidden tests call, and
  says "relative paths only".
- **Oracle names.** Go oracle tests are `TestOracle*` in `zz_oracle_test.go`. Rust oracle tests
  go in `tests/oracle.rs`.
- **No agent config in `seed/`.** Never ship `.claude/`, `.agents/`, `.itsy/` or `.pi/`: an
  agent would load them. `selftest` refuses them.
- **No hints in the prompt** that only one agent would understand.

Check it:

```sh
make selftest-local ARGS="--cases <id>"   # fast, scores on the host with go and cargo
make selftest ARGS="--cases <id>"         # the real scorer containers
```

Both must report the reference passing and the seed failing. Then run one trial of one agent
before adding the case to a matrix:

```sh
./bin/agentbench run -m matrices/smoke.json --cases <id> --trials 1 --id try-<id>
```

## Add a skill

Put it in `skills/<name>/SKILL.md`, with `name` and `description` frontmatter, and list it in a
case's `skills`. Every agent gets the same files, each at the place it reads skills from
(`skillsDest` in `internal/bench/agents.go`). The skill's hash goes into each run's manifest,
so a changed skill shows when comparing runs.

itsy contenders get each skill rewritten to `trigger: auto` unless the contender sets
`"skill_trigger": "as-is"` (see [FAIRNESS.md](FAIRNESS.md)). Upstream itsy injects auto
skills up to about 3,600 bytes in total, and the run refuses to start if a case's skills exceed
that.

## Add a model

Models live in a matrix's `models` map. Keep hostnames and keys out of the file:

```json
"qwen4": {
  "provider": "openai-compatible",
  "id": "qwen4-code:latest",
  "base_url": "${OLLAMA_URL}/v1",
  "context_window": 131072
}
```

- **`base_url`** expands `${VAR}` and `${VAR:-default}` from the environment. A run with an
  unset variable fails at once, naming the variable.
- **`hosts`**, the container's network allowlist, defaults to `base_url`'s host and port.
  Set it only for `anthropic` and `openai` models, which have no `base_url`.
- **`key_env`** names the variable holding the API key. It is omitted for a keyless local
  server. The key goes to the container in a 0600 file and never into the results.
- **`context_window`** should match what the server serves (Ollama's `num_ctx`). itsy would
  otherwise probe for the window and cap it small.

A local server must be reachable from the containers by a name they can resolve. `localhost`
inside a container is the container itself.

## Add an agent

An agent needs a CLI with a headless mode, installed in the botbrig image. Then the harness
needs a branch for it in each of these places, all in `internal/bench/`:

| Where | What to add |
|---|---|
| `matrix.go`, `validate` | Accept the agent name, and the providers and auth it supports |
| `agents.go`, `agentCommand` | The headless command line: model, provider, endpoint, skills, non-interactive flags |
| `agents.go`, `skillsDest` | Where the agent reads skills from inside the container |
| `agents.go`, `agentStateDirs` | Its state folders under `home/`, kept for transcripts and telemetry |
| `agents.go`, `prepareAgentHome` | Any config file it needs before start, such as an endpoint definition |
| `agents.go`, `keyEnvName` | The variable it reads the API key from, if not the default |
| `result.go`, `ReadUsage` | Parse its own record of tokens and turns, if it keeps one |
| `agents.go`, `runScript` | Add `<agent> --version` to the line that records versions |
| `bench_test.go` | A test of the command line, like the existing ones |

Use `./bin/agentbench run --dry-run` to print the generated `run.sh` and check the command.
Then run `matrices/smoke.json` with the new contender. Record anything the agent gets that the
others do not in [FAIRNESS.md](FAIRNESS.md).

## Run and publish an experiment

1. **Write the matrices.** Put them in `matrices/experiments/<yyyy-mm>-<topic>/`, one per run.
   Use `extra_args` and `label` to put several configurations of one agent side by side.
2. **Run them unattended.** `scripts/supervise-run.sh TAG` restarts a run until every trial
   is scored. Use `-j 1` against a single local server, so agents never compete for it.
3. **Archive what you will publish:**

   ```sh
   HIDE_HOSTS="gpu-box.lan" scripts/archive-runs.sh results/<yyyy-mm>-<topic> runs/<run>...
   ./bin/agentbench report results/<yyyy-mm>-<topic>/*/
   ```

   This keeps each run's results, report and a cleaned manifest, but not the trial folders.
4. **Write it up** in `docs/RESULTS-<topic>.md`: the question, the setup, the numbers with
   trial counts, what is and is not significant, and caveats. Link it from the README.

Treat a difference of one or two trials within a run as noise. With 20 trials a side, only a
large difference reaches statistical significance. Use more trials, or fewer cases, to
answer a narrow question.
