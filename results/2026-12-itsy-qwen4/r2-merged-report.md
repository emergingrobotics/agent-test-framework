# agentbench full-r2: claude (subscription) vs pi and itsy (qwen4 on helios)

Runs: full-r2-helios · 42 trials

## Overall

| Contender | Pass | Mean partial credit | Median time to pass | Median tokens | Median cost | Excluded (harness errors) |
|---|---|---|---|---|---|---|
| itsy@qwen4 | 13/21 (62%) | 0.81 | 211s | 201k | – | 0 |
| pi@qwen4 | 20/21 (95%) | 0.98 | 377s | 243k | – | 0 |

## Pass rate by case

Each cell: passes/trials, median agent time of the passing trials.

| Case | Difficulty | itsy@qwen4 | pi@qwen4 |
|---|---|---|---|
| go-pi | easy | 2/3 · 185s | 3/3 · 63s |
| skills-canary | easy | 3/3 · 8s | 3/3 · 6s |
| go-lru-ttl | medium | 2/3 · 576s | 3/3 · 991s |
| rust-pi | medium | 0/3 · – | 2/3 · 418s |
| go-ringbuf-bugfix | hard | 2/3 · 208s | 3/3 · 876s |
| rust-expr | hard | 2/3 · 257s | 3/3 · 403s |
| rust-json | hard | 2/3 · 406s | 3/3 · 590s |

## Partial credit by case

Mean fraction of hidden tests passed.

| Case | itsy@qwen4 | pi@qwen4 |
|---|---|---|
| go-pi | 0.67 | 1.00 |
| skills-canary | 1.00 | 1.00 |
| go-lru-ttl | 0.93 | 1.00 |
| rust-pi | 0.14 | 0.83 |
| go-ringbuf-bugfix | 0.98 | 1.00 |
| rust-expr | 0.98 | 1.00 |
| rust-json | 0.96 | 1.00 |

## Head to head

Per case, the contender with the higher pass rate wins; a tie on pass rate goes to the lower median time to pass (within 10% is a draw).

| A vs B | A wins | B wins | Draws |
|---|---|---|---|
| itsy@qwen4 vs pi@qwen4 | 0 | 7 | 0 |

## Notes

- Time is the agent process alone, timed inside the container; container start-up is excluded.
- Tokens and cost are what each agent reported; itsy reports tokens but no cost. A dash means the agent's output carried none.
- Excluded trials failed for a reason outside the agent (bad key, botbrig failure, agent missing from the image). They are left out of every rate; the reason is in the trial's `result.json`.
- With few trials, treat differences under one trial's worth of pass rate as noise.
