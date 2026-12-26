# Fairness model

What `agentbench` holds equal between contenders, how it enforces each control, and the
differences it cannot remove. Read this before drawing a conclusion from a report.

Date: 2026-12-22.

## Held equal

| Control | How | Enforced by |
|---|---|---|
| Model | Every contender in a comparison names the same `models` entry: same provider, model id and endpoint | matrix |
| Network | Each agent container is limited to its model's `hosts`. botbrig's egress log records every allowed and refused attempt, and the per-trial counts go into `result.json` | botbrig allowlist + sink |
| Task | One `prompt.md`, passed verbatim as the agent's prompt | harness |
| Starting state | A fresh copy of `seed/`, and a fresh agent home with no user config, memory or history | harness |
| Skills | Each trial mounts exactly the case's skills, read-only, from a per-trial copy whose hash is in the manifest | harness + botbrig ro mounts |
| Oracle | Hidden tests, overlaid after the run and run offline in a separate container. The agent never sees them, and its own Go tests are dropped before scoring so they cannot count | harness |
| Time limit | `timeout_sec` per case, enforced with `timeout -k` inside the container, plus a host-side deadline on botbrig | run.sh + harness |
| Order effects | Trials are trial-major, and the contender order rotates each trial, so no agent always goes first | plan |
| Environment drift | The manifest pins the image id, the botbrig commit, and case and skill hashes. `out/versions.txt` records each tool's version in the container | manifest |

## Proving the skills load

`skills-canary` asks for a build stamp whose value exists only in the `build-stamp` skill. An
agent that passes read the mounted skill. One that fails either never saw it or ignored it. Run
`make smoke` after any image or botbrig change. For Claude Code, `result.json` also lists the
skills it reported loading (`skills_seen`).

## Known asymmetries

1. **Claude Code's built-in skills and plugins.** Claude Code loads its bundled skills
   (`simplify`, `code-review`, `debug` and others) and built-in plugins alongside the mounted
   ones. A fresh home does not remove them, and `--disable-slash-commands` would also remove the
   case's skill. They are recorded in `skills_seen`. pi runs with skill discovery off, and itsy's
   skills folder holds only the mounted set.
2. **System prompts and tools differ.** That is what is being compared. Each agent keeps its
   own system prompt, tool set and loop. The harness only removes extras the agent would load
   from the user's machine.
3. **Reasoning effort.** pi takes `--thinking` when the model sets `thinking`. Claude Code and
   itsy use their defaults, and there is no common scale across the three. Leave `thinking`
   unset for a defaults-vs-defaults comparison, and record it when you set it.
4. **Context window.** Claude Code and pi take the model's real window from the provider. itsy
   probes and can cap small, so `context_window` is pinned for itsy with `--set
   detected_window=...`.
5. **Model catalogs.** An agent whose built-in catalog predates the model (pi 0.73.1 does not
   know `claude-sonnet-5-5`) falls back to a custom model id. That can mean default output limits
   and no pricing, so its cost shows as 0. Check `agent.stderr` for "not found ... custom model
   id".
6. **Cost reporting.** Claude Code and pi report cost. itsy reports tokens only. Compare tokens
   across all three, and cost only between the agents that report it.
7. **How each agent gets its skills.** Claude Code and pi list each skill's name and
   description in the prompt, and the model reads the file when it decides to. itsy has no such
   list. It injects a skill's whole text only when the frontmatter says `trigger: auto` (or
   `match` with a keyword hit). A standard `SKILL.md` has no trigger, so itsy treats it as manual
   and never shows it in a headless run. The harness therefore adds `trigger: auto` to the
   *staged copy* of each skill for itsy trials (the originals are unchanged). itsy then always
   gets the full text of the case's skills, which is a little more direct than the other agents
   get. The run also refuses to start if a case's skills exceed itsy's injection cap (about
   4000 characters), which would cut them off for itsy alone. Runs made before 2026-12-22
   gave itsy no skills at all.
   An itsy contender with `"skill_trigger": "as-is"` gets the original files instead. An itsy
   that lists standard `SKILL.md` skills by name and description (the `listed` default) then
   gets the same treatment as claude and pi, and the injection cap check is skipped for it.
8. **Exit codes.** itsy exits 0 after an API error. The harness does not trust exit codes. It
   scores the workspace, and it excludes trials whose output shows the API refused the key.

9. **Subscription runs.** A model with `"auth": "subscription"` runs Claude Code on a Claude
  plan instead of a Console key. The model is the same, but the plan's rate limits can slow or
  stall long runs, and the cost column is Claude Code's list-price estimate, not a charge. Don't
  compare its timings with API-key runs of pi and itsy without saying so.

## Excluded trials

A trial is excluded from every rate, and counted in the report's "Excluded" column, when the
cause is outside the agent:

- the model API refused the key (401/403 in the agent's output);
- the agent binary is missing from the image (exit 127);
- botbrig failed to launch, or overran its host-side deadline;
- the run script left no `timing.json`.

A timeout, a crash, or a wrong answer is the agent's result and is scored.

## Measurement

- **Time** is the agent process alone, from `date +%s%N` around it inside the container.
  Container and sidecar start-up are excluded, and so is scoring.
- **Pass** means every hidden test passed and at least `min_tests` ran. **Partial credit** is the
  fraction of hidden tests passed. A build failure scores 0.
- With 3 trials per cell, a one-trial difference in pass rate is noise. For a claim, run the
  matrix again into a new run folder and report both with `agentbench report runA runB`.
