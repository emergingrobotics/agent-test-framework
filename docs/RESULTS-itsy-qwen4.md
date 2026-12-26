# itsy vs pi on qwen4-code: results of runs r1–r6

Date: 2026-12-26. Data: [`results/2026-12-itsy-qwen4/`](../results/2026-12-itsy-qwen4/), one
folder per run with its `results.jsonl`, `report.md` and `manifest.json`. Matrices:
[`matrices/experiments/2026-12-itsy/`](../matrices/experiments/2026-12-itsy/). Regenerate any
table with `./bin/agentbench report results/2026-12-itsy-qwen4/r3 results/2026-12-itsy-qwen4/r4`.

## Conclusion

On a capable local thinking model, pi is the better agent, and itsy's design is the reason.

- **pi wins, and the gap is real.** Across r3–r6, pi passed 90 of 103 trials (87%), and every
  itsy variant together passed 98 of 143 (69%). Fisher's exact test gives p < 0.001. Against
  patched itsy alone in r3 and r4, pi passed 39/42 and itsy 28/42 (p = 0.005).
- **itsy does the same work at three to six times the cost.** In every run, itsy made 2.5–4×
  as many model calls as pi and read 3–6.5× as many input tokens. It wrote 1–1.8× as much
  output, and in five of six runs took 1.1–1.7× as long per trial. No fix or setting changed
  that.
- **The fixes helped at the edges, not the core.** Patched itsy went from 13/21 to 14/21
  trials passed, and from 80–84% to 90–93% of tests passed. Most failures became near misses.
  No single change except temperature on rust-pi produced a difference that 20 trials can
  distinguish from noise.
- **The scaffolding that helps small models gets in the way here.** itsy was built for
  7–14B models behind llama.cpp: low temperature, small write chunks, many tools, and loop
  guards and steering messages. qwen4-code does best when left alone. Each piece of
  scaffolding adds turns and context but no capability. The one clearly measured effect points
  the same way: raising itsy's temperature from 0.1 to the model's own default of 1.0 took
  rust-pi from 1/8 to 7/10 (p = 0.025).

For this model, use pi. The itsy changes worth keeping are the ones that remove interference
rather than add guidance. See [What to do with itsy](#what-to-do-with-itsy).

## Setup

- **Model:** `qwen4-code:latest` on one Ollama server on the LAN, the same for both agents. The Modelfile
  pins `num_ctx` 131072 and sets temperature 1, top_k 20, top_p 0.95.
- **Cases:** 7 Go and Rust tasks, scored by hidden tests in a container with no network (see
  the [README](../README.md#the-cases)). r5 and r6 used only the 4 hardest: rust-pi,
  rust-expr, go-lru-ttl and rust-json.
- **Runs:** sequential (`-j 1`), with every time limit doubled (`--timeout-scale 2`). No run
  had a harness error, and every trial was scored.
- **Reference:** Claude Code on Opus and on Sonnet passed 21/21 in r1, so every case is
  solvable.

| Run | itsy build | itsy contenders (besides plain itsy) | Cases × trials |
|---|---|---|---|
| r1, r2 | upstream 0.2.17 | | 7 × 3 |
| r3 | `testing/all-fixes` in the [gherlein/itsy](https://github.com/gherlein/itsy) fork: the first five fixes | | 7 × 3 |
| r4 | `testing/all-fixes-2`: plus classifier and thinking-cap fixes | itsy-listed: skills staged unchanged | 7 × 3 |
| r5 | same as r4 | itsy-t1: `temperature=1.0` | 4 × 5 |
| r6 | same as r4 | itsy-t1; itsy-open: temperature 1.0, `max_output_tokens=16384`, `thinking_budget=8000` | 4 × 5 |

## Results by run

| Run | Contender | Passed | Share of tests passed | Min/trial | Model calls/trial | Input tokens/trial | Output tokens/trial | Timeouts |
|---|---|---|---|---|---|---|---|---|
| r1 | pi | 16/21 | 97% | 4.0 | 15 | 202k | 11.1k | 0 |
| r1 | itsy | 13/21 | 84% | 5.9 | 38 | 932k | 15.0k | 0 |
| r2 | pi | 20/21 | 98% | 8.4 | 17 | 300k | 14.0k | 1 |
| r2 | itsy | 13/21 | 81% | 7.3 | 39 | 913k | 16.2k | 1 |
| r3 | pi | 20/21 | 100% | 5.7 | 18 | 278k | 13.7k | 0 |
| r3 | itsy (patched) | 14/21 | 90% | 6.6 | 43 | 914k | 14.0k | 1 |
| r4 | pi | 19/21 | 99% | 6.3 | 17 | 293k | 14.5k | 0 |
| r4 | itsy | 14/21 | 93% | 7.6 | 46 | 1006k | 16.3k | 1 |
| r4 | itsy-listed | 17/21 | 97% | 7.4 | 59 | 1491k | 17.8k | 0 |
| r5 | pi | 15/20 | 98% | 10.6 | 21 | 377k | 17.6k | 2 |
| r5 | itsy | 12/20 | 79% | 11.7 | 78 | 2456k | 27.8k | 2 |
| r5 | itsy-t1 | 13/20 | 87% | 12.8 | 76 | 2034k | 30.7k | 3 |
| r6 | pi | 17/20 | 99% | 7.0 | 22 | 373k | 17.8k | 0 |
| r6 | itsy-t1 | 16/20 | 97% | 11.6 | 71 | 1885k | 28.2k | 0 |
| r6 | itsy-open | 12/20 | 83% | 13.7 | 75 | 2196k | 32.6k | 2 |

"Share of tests passed" averages each trial's fraction of hidden tests passed; it credits near
misses. r5 and r6 hold only the hard cases, so their rows are not comparable with r1–r4.

### By case, pooled over every run it appears in

| Case | pi | itsy (plain) | itsy-t1 | itsy-listed | itsy-open |
|---|---|---|---|---|---|
| skills-canary | 12/12 | 12/12 | | 3/3 | |
| go-pi | 12/12 | 10/12 | | 3/3 | |
| go-ringbuf-bugfix | 12/12 | 7/12 | | 1/3 | |
| go-lru-ttl | 14/22 | 11/17 | 5/10 | 2/3 | 2/5 |
| rust-json | 21/22 | 14/17 | 8/10 | 2/3 | 3/5 |
| rust-expr | 18/22 | 9/17 | 9/10 | 3/3 | 4/5 |
| rust-pi | 18/22 | 3/17 | 7/10 | 3/3 | 3/5 |

The "itsy (plain)" column combines upstream and patched builds.

## What each experiment showed

The p-values are from Fisher's exact test on trials passed. With 20 trials per side, only a
large difference reaches p < 0.05. "Not significant" means the data cannot tell; it does not
mean there is no effect.

| Question | Comparison | Result | p |
|---|---|---|---|
| Does pi beat upstream itsy? | r1+r2: pi 36/42, itsy 26/42 | Yes | 0.024 |
| Does pi beat patched itsy? | r3+r4: pi 39/42, itsy 28/42 | Yes | 0.005 |
| Does the model's own temperature help itsy? | hard cases: itsy-t1 29/40 vs itsy 20/32 | Leans yes | 0.45 |
| … on rust-pi, where itsy looped? | itsy-t1 7/10 vs itsy 1/8 | Yes | 0.025 |
| Does listing skills beat injecting them? | r4: itsy-listed 17/21 vs itsy 14/21 | Leans yes | 0.48 |
| Do higher output and thinking caps help? | r6: itsy-open 12/20 vs itsy-t1 16/20 | Leans no | 0.30 |
| Does itsy at temperature 1.0 catch pi? | r5+r6: pi 32/40 vs itsy-t1 29/40 | Close, not proven | 0.60 |

### Why itsy costs more

itsy reaches the same output in many small steps, and rereads its growing context on each one.

- **Temperature.** itsy sends 0.1 for coding tasks, close to greedy decoding. That is known
  to cause repetition in thinking models, and it matches what we saw: on rust-pi, itsy
  patched broken bignum code for over 200 tool calls in one trial, and another ended when a
  loop guard stopped it. Its own recovery code raises the temperature to break loops. pi sends none, so
  the model runs at its Modelfile's 1.0.
- **Small writes.** `write_file` refuses to overwrite a file, and the tool description asks
  for 60-line chunks (only 8,000 characters is enforced). itsy writes a skeleton and then
  patches it. pi writes the whole file at once and fixes it with a few edits. In r3's go-pi,
  pi used 5–10 model calls per trial and itsy 10–72.
- **Failed edits.** In one rust-pi trial, 49 of 236 tool calls were patches that itsy
  refused or that errored.
- **Tools and steering.** itsy offers the model 14 tools and inserts `[SYSTEM]` steering
  messages; pi has 4 tools and a short prompt. Every intervention is another turn.

The caps are not the problem: raising them (itsy-open) made itsy slower and no better.

### What the fixes did

| Fix | Effect seen in the runs |
|---|---|
| Thinking-model detection | Length cutoffs fell from 15 (r1) to 1 (r3). The "retry with thinking disabled" path now works, but it fires more often. |
| Completion check | Fired on Go tasks in r3. It never fired on Rust tasks until the classifier fix in r4. |
| Rewrite-loop detection | Fired once. r1's 228-rewrite loop did not recur. |
| Headless exit status | Worked: exit 3 on a loop-guard stop, 124 on a timeout. |
| Skill index | Measured in r4 as itsy-listed, which did best of the itsy variants. |
| Task classifier (r4) | The completion check now fires on Rust tasks. Side effect: coding tasks now get temperature 0.1 instead of 0.15–0.2. |
| Thinking cap scaled to context (r4) | No separate measurement. |

## Caveats

- **One model, one machine, one harness.** These results say nothing about the small models
  itsy was designed for. On those its scaffolding may well be what makes them work.
- **Few trials.** Most within-itsy comparisons are not statistically significant. The
  pi-vs-itsy gap and the cost gap are.
- **go-lru-ttl separates no one.** pi passed it 14 of 22 times; it is hard for both agents.
- **go-ringbuf-bugfix dropped in r4.** itsy passed it 3/3 in r3 and 0/3 in r4 (itsy-listed
  1/3), while pi stayed at 3/3. The r4 build added two fixes, and nothing has isolated the
  cause.
- **Runs drift.** pi's own pass count ranged from 16/21 to 20/21 across r1–r4 with nothing
  changed, so differences of one or two trials within a run are noise.

## What to do with itsy

To keep improving itsy on capable models, remove interference instead of adding guidance:

1. **Respect the server's sampling settings.** When the server reports a thinking model that
   sets its own sampling, send no temperature. Keep the adaptive temperature elsewhere. This
   is the best-supported change.
2. **List skills instead of injecting them.** Stage standard `SKILL.md` files as they are, as
   pi and Claude Code get them.
3. **Allow whole-file writes** on providers other than llama.cpp: let `write_file` overwrite,
   and drop the 60-line advice.
4. **Keep the output and thinking caps** at their defaults.
5. **Find the go-ringbuf-bugfix regression** before upstreaming the r4 fixes.

To confirm items 1 and 2 together, run one full 7-case matrix with a single itsy contender
using `skill_trigger: as-is` and `--set temperature=1.0`, against pi, with 5 trials.
