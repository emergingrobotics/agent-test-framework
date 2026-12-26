# agentbench full-r6: pi and itsy (qwen4 on helios)

Runs: full-r6-helios · 60 trials

## Overall

| Contender | Pass | Mean partial credit | Median time to pass | Median tokens | Median cost | Excluded (harness errors) |
|---|---|---|---|---|---|---|
| itsy-open@qwen4 | 12/20 (60%) | 0.83 | 558s | 573k | – | 0 |
| itsy-t1@qwen4 | 16/20 (80%) | 0.97 | 483s | 631k | – | 0 |
| pi@qwen4 | 17/20 (85%) | 0.99 | 395s | 368k | – | 0 |

## Pass rate by case

Each cell: passes/trials, median agent time of the passing trials.

| Case | Difficulty | itsy-open@qwen4 | itsy-t1@qwen4 | pi@qwen4 |
|---|---|---|---|---|
| go-lru-ttl | medium | 2/5 · 287s | 3/5 · 341s | 4/5 · 405s |
| rust-pi | medium | 3/5 · 734s | 5/5 · 547s | 4/5 · 427s |
| rust-expr | hard | 4/5 · 506s | 4/5 · 440s | 4/5 · 379s |
| rust-json | hard | 3/5 · 951s | 4/5 · 1402s | 5/5 · 407s |

## Partial credit by case

Mean fraction of hidden tests passed.

| Case | itsy-open@qwen4 | itsy-t1@qwen4 | pi@qwen4 |
|---|---|---|---|
| go-lru-ttl | 0.75 | 0.91 | 0.99 |
| rust-pi | 0.66 | 1.00 | 0.97 |
| rust-expr | 0.99 | 0.99 | 0.99 |
| rust-json | 0.92 | 0.98 | 1.00 |

## Head to head

Per case, the contender with the higher pass rate wins; a tie on pass rate goes to the lower median time to pass (within 10% is a draw).

| A vs B | A wins | B wins | Draws |
|---|---|---|---|
| itsy-open@qwen4 vs itsy-t1@qwen4 | 0 | 4 | 0 |
| itsy-open@qwen4 vs pi@qwen4 | 0 | 4 | 0 |
| itsy-t1@qwen4 vs pi@qwen4 | 1 | 3 | 0 |

## Notes

- Time is the agent process alone, timed inside the container; container start-up is excluded.
- Tokens and cost are what each agent reported; itsy reports tokens but no cost. A dash means the agent's output carried none.
- Excluded trials failed for a reason outside the agent (bad key, botbrig failure, agent missing from the image). They are left out of every rate; the reason is in the trial's `result.json`.
- With few trials, treat differences under one trial's worth of pass rate as noise.
