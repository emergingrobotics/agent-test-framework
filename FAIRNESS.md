# pibench fairness model

Benchmark: **time to a successful result** on one small coding task (compute pi
to 50 decimals), for two agents (`omp` = oh-my-pi, `hax`) on the same machine.

## What is held equal

| Control | How | Status |
| --- | --- | --- |
| **Same model** | Both target the local `qwen3-coder-next:latest` GGUF via loopback `127.0.0.1:11434`. hax uses its built-in `ollama` provider; omp uses its built-in `ollama` provider (`--model ollama/...`), NOT the `helios` provider (which points at the external, currently-unreachable `helios.herlein.me` and silently falls back to cloud). | enforced |
| **Same context** | The Ollama daemon's `OLLAMA_CONTEXT_LENGTH` binds every client equally. The harness refuses to run if it is unset (which would leave omp at 131072 and hax at the 4096 default). Set to 131072 here. | enforced by preflight |
| **Same skill** | An identical `skills/high-precision-arithmetic/SKILL.md` is copied into each run's `./.agents/skills/`. Both agents discover `.agents/skills`. Verified: it appears in hax's model-facing transcript. | enforced |
| **Same machine** | Both run against localhost. omp's cloud fallback is audited out (below). | enforced + audited |
| **Same task/prompt** | One `task/PROMPT.txt`, fed verbatim to both. | enforced |
| **Same oracle** | `task/check.sh` runs the produced `pi.py` and compares to a 50-decimal reference (truncated or rounded accepted). Binary pass/fail; no human judgement. | enforced |

## Measurement

- Fresh isolated temp workdir per trial; ephemeral sessions (`--no-session`).
- Model warmed into memory once before timing (cold 51 GB load excluded).
- Trials interleave `hax, omp, hax, omp, ...` so drift hits both equally.
- Wall-clock per invocation; reported as **median over passing trials** plus
  the pass rate. `TRIALS=5` by default.

## Residual asymmetries (known, and how they are handled)

1. **omp cloud fallback (same-machine risk).** omp's shared config enables
   `retry.modelFallback` with chains pointing at `:cloud` models. It fires only
   on a local error. Disabling it via config overlay was found to break omp's
   provider connection, so instead **every omp trial's log is audited**; any
   trial that touched a `:cloud` model or logged a fallback is marked
   **TAINTED** and excluded from the results. In clean runs, no fallback occurs.

2. **omp ambient skills / MCP.** omp also loads user-level skills, rules, and
   MCP servers (e.g. the `brightsign` MCP imported from `~/.claude.json`); hax,
   with no `~/.config/hax`, loads only the shared skill. These extras are inert
   for computing pi (the *relevant* skill is identical for both) but do add to
   omp's context. This is a real but task-irrelevant difference; it favors
   neither agent's ability to produce `pi.py`.

## Files

- `run_bench.sh` -- the driver (all controls above).
- `task/PROMPT.txt`, `task/reference_pi.txt`, `task/check.sh` -- task + oracle.
- `skills/high-precision-arithmetic/SKILL.md` -- the shared skill.

## Run

```sh
TRIALS=5 ./run_bench.sh
```
