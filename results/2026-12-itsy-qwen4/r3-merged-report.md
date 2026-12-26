# agentbench full-r3: pi and itsy (qwen4 on helios)

Runs: full-r3-helios · 42 trials

## Overall

| Contender | Pass | Mean partial credit | Median time to pass | Median tokens | Median cost | Excluded (harness errors) |
|---|---|---|---|---|---|---|
| itsy@qwen4 | 14/21 (67%) | 0.90 | 177s | 281k | – | 0 |
| pi@qwen4 | 20/21 (95%) | 1.00 | 280s | 164k | – | 0 |

## Pass rate by case

Each cell: passes/trials, median agent time of the passing trials.

| Case | Difficulty | itsy@qwen4 | pi@qwen4 |
|---|---|---|---|
| go-pi | easy | 3/3 · 488s | 3/3 · 93s |
| skills-canary | easy | 3/3 · 14s | 3/3 · 10s |
| go-lru-ttl | medium | 2/3 · 671s | 2/3 · 237s |
| rust-pi | medium | 1/3 · 807s | 3/3 · 461s |
| go-ringbuf-bugfix | hard | 3/3 · 140s | 3/3 · 292s |
| rust-expr | hard | 0/3 · – | 3/3 · 378s |
| rust-json | hard | 2/3 · 234s | 3/3 · 512s |

## Partial credit by case

Mean fraction of hidden tests passed.

| Case | itsy@qwen4 | pi@qwen4 |
|---|---|---|
| go-pi | 1.00 | 1.00 |
| skills-canary | 1.00 | 1.00 |
| go-lru-ttl | 0.98 | 0.98 |
| rust-pi | 0.43 | 1.00 |
| go-ringbuf-bugfix | 1.00 | 1.00 |
| rust-expr | 0.93 | 1.00 |
| rust-json | 0.98 | 1.00 |

## Head to head

Per case, the contender with the higher pass rate wins; a tie on pass rate goes to the lower median time to pass (within 10% is a draw).

| A vs B | A wins | B wins | Draws |
|---|---|---|---|
| itsy@qwen4 vs pi@qwen4 | 1 | 6 | 0 |

## Notes

- Time is the agent process alone, timed inside the container; container start-up is excluded.
- Tokens and cost are what each agent reported; itsy reports tokens but no cost. A dash means the agent's output carried none.
- Excluded trials failed for a reason outside the agent (bad key, botbrig failure, agent missing from the image). They are left out of every rate; the reason is in the trial's `result.json`.
- With few trials, treat differences under one trial's worth of pass rate as noise.
