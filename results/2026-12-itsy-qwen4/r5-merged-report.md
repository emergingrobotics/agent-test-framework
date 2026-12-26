# agentbench full-r5: pi and itsy (qwen4 on helios)

Runs: full-r5-helios · 60 trials

## Overall

| Contender | Pass | Mean partial credit | Median time to pass | Median tokens | Median cost | Excluded (harness errors) |
|---|---|---|---|---|---|---|
| itsy-t1@qwen4 | 13/20 (65%) | 0.87 | 498s | 877k | – | 0 |
| itsy@qwen4 | 12/20 (60%) | 0.79 | 341s | 526k | – | 0 |
| pi@qwen4 | 15/20 (75%) | 0.98 | 358s | 261k | – | 0 |

## Pass rate by case

Each cell: passes/trials, median agent time of the passing trials.

| Case | Difficulty | itsy-t1@qwen4 | itsy@qwen4 | pi@qwen4 |
|---|---|---|---|---|
| go-lru-ttl | medium | 2/5 · 566s | 4/5 · 260s | 2/5 · 289s |
| rust-pi | medium | 2/5 · 1077s | 0/5 · – | 4/5 · 359s |
| rust-expr | hard | 5/5 · 404s | 3/5 · 356s | 5/5 · 306s |
| rust-json | hard | 4/5 · 594s | 5/5 · 360s | 4/5 · 574s |

## Partial credit by case

Mean fraction of hidden tests passed.

| Case | itsy-t1@qwen4 | itsy@qwen4 | pi@qwen4 |
|---|---|---|---|
| go-lru-ttl | 0.95 | 0.97 | 0.95 |
| rust-pi | 0.54 | 0.20 | 1.00 |
| rust-expr | 1.00 | 0.97 | 1.00 |
| rust-json | 0.98 | 1.00 | 0.97 |

## Head to head

Per case, the contender with the higher pass rate wins; a tie on pass rate goes to the lower median time to pass (within 10% is a draw).

| A vs B | A wins | B wins | Draws |
|---|---|---|---|
| itsy-t1@qwen4 vs itsy@qwen4 | 2 | 2 | 0 |
| itsy-t1@qwen4 vs pi@qwen4 | 0 | 3 | 1 |
| itsy@qwen4 vs pi@qwen4 | 2 | 2 | 0 |

## Notes

- Time is the agent process alone, timed inside the container; container start-up is excluded.
- Tokens and cost are what each agent reported; itsy reports tokens but no cost. A dash means the agent's output carried none.
- Excluded trials failed for a reason outside the agent (bad key, botbrig failure, agent missing from the image). They are left out of every rate; the reason is in the trial's `result.json`.
- With few trials, treat differences under one trial's worth of pass rate as noise.
