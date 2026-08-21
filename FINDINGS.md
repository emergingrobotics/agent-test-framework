# pibench findings — omp vs hax on local Ollama

Task: write `pi.py` that prints pi to 50 decimals. Measure: time to a successful
result (oracle-verified). Same model, same skill, same machine.

## Results — final clean run (5 trials, local qwen3-coder-next:latest @ 131072 ctx, loopback)

All harness bugs fixed; model cache cleared at start. No cloud taint, no phantom
failures.

| Agent | Pass | Median | Per-trial |
| --- | --- | --- | --- |
| **hax** | 5/5 | **40.5 s** | 17.1 / 21.0 / 40.5 / 142.8 / 300.0* s |
| **omp** | 5/5 | **86.0 s** | 67.7 / 70.7 / 86.0 / 88.7 / 92.3 s |

\* hax trial 3 hit the 300 s cap but had already written a valid `pi.py` (passes;
true time indeterminate / >=300 s).

Reading: once the environment is fixed, **both agents solve the task every time.**
hax is faster at its best (~17-21 s on 3/5 runs) but has bad tail latency (two
slow outliers, one hitting the cap). omp is ~2x slower on the median but far more
consistent (67-92 s). Earlier 3-trial numbers (hax 3/3 ~13.6 s, omp 2/3 ~110 s)
were skewed by the KV-cache phantom failure, now eliminated.

## What was actually equal (fairness controls)

- **Model**: both hit local `qwen3-coder-next:latest` on `127.0.0.1:11434`.
- **Context**: daemon `OLLAMA_CONTEXT_LENGTH=131072` binds both (harness refuses
  to run otherwise).
- **Skill**: identical `high-precision-arithmetic/SKILL.md` in each run's
  `./.agents/skills` (verified present in hax's model-facing context).
- **Task/prompt/oracle**: one prompt, one scriptable pass/fail check.

## Bugs found (all in the harness / environment, not the agents' logic)

1. **omp routed to the cloud, not local.** omp's default `helios` provider
   points at `http://helios.herlein.me:11434`, which is **down**; omp then
   silently fell back to `:cloud` models. Fixed by using omp's built-in `ollama`
   provider (`--model ollama/...`, loopback). NOTE: this affects normal omp use
   too — local work has been going to cloud.
2. **omp hung on startup.** `readPipedInput` blocks forever when stdin is not a
   TTY and not closed. Fixed with `</dev/null`.
3. **`timeout` didn't kill omp.** omp's PTY-based bash child outlived a plain
   `timeout` SIGTERM — one trial ran **2.5 hours**. Fixed with `--no-pty` and
   `timeout -k 15 -s KILL`.
4. **omp wrote to a phantom directory.** The model emitted a sticky absolute
   path (`/tmp/pibench.hax.nY1GzM`) instead of the `--cwd`, so files landed
   nowhere the oracle looked. Two mitigations: (a) the prompt now demands a
   relative path (`./pi.py`); (b) root cause was **Ollama KV/context-cache
   contamination** in a long warm session — unloading the model before warming
   clears it (harness now does this). It was intermittent, which is why 2 of 3
   trials passed.

## Not the problem (investigated and cleared)

- **omp's `/v1/responses` API path.** Ollama serves valid tool-calls for this
  model on both `/v1/responses` and `/v1/chat/completions`, streaming and not.
  The "HTTP SSE stream error" in omp's log was the brightsign **MCP** server
  flapping, unrelated to the model.
- Persistent memory (mnemopi/hindsight/omp DBs): hindsight service is down; the
  phantom path was in no store on disk.

## Residual asymmetries (documented, not fully controlled)

- omp additionally loads ambient skills/rules and the brightsign MCP (from
  `~/.claude.json`); hax loads only the shared skill. Inert for this task.
- Timing variance is high; treat single-digit-trial medians as rough.

## How to run

```sh
cd pibench
TRIALS=5 ./run_bench.sh     # refuses unless OLLAMA_CONTEXT_LENGTH is set
```
