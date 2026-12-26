# agentbench: full-r1-helios

Runs: full-r1-helios · 42 trials

## Overall

| Contender | Pass | Mean partial credit | Median time to pass | Median tokens | Median cost | Excluded (harness errors) |
|---|---|---|---|---|---|---|
| itsy@qwen4 | 13/21 (62%) | 0.84 | 175s | 188k | – | 0 |
| pi@qwen4 | 16/21 (76%) | 0.97 | 212s | 153k | – | 0 |

## Pass rate by case

Each cell: passes/trials, median agent time of the passing trials.

| Case | Difficulty | itsy@qwen4 | pi@qwen4 |
|---|---|---|---|
| go-pi | easy | 2/3 · 59s | 3/3 · 157s |
| skills-canary | easy | 3/3 · 8s | 3/3 · 16s |
| go-lru-ttl | medium | 1/3 · 664s | 2/3 · 270s |
| rust-pi | medium | 1/3 · 151s | 2/3 · 337s |
| go-ringbuf-bugfix | hard | 2/3 · 213s | 3/3 · 191s |
| rust-expr | hard | 2/3 · 306s | 0/3 · – |
| rust-json | hard | 2/3 · 351s | 3/3 · 475s |

## Partial credit by case

Mean fraction of hidden tests passed.

| Case | itsy@qwen4 | pi@qwen4 |
|---|---|---|
| go-pi | 0.67 | 1.00 |
| skills-canary | 1.00 | 1.00 |
| go-lru-ttl | 0.81 | 0.94 |
| rust-pi | 0.48 | 0.95 |
| go-ringbuf-bugfix | 0.94 | 1.00 |
| rust-expr | 0.98 | 0.93 |
| rust-json | 0.98 | 1.00 |

## Head to head

Per case, the contender with the higher pass rate wins; a tie on pass rate goes to the lower median time to pass (within 10% is a draw).

| A vs B | A wins | B wins | Draws |
|---|---|---|---|
| itsy@qwen4 vs pi@qwen4 | 2 | 5 | 0 |

## Notes

- Time is the agent process alone, timed inside the container; container start-up is excluded.
- Tokens and cost are what each agent reported; itsy reports tokens but no cost. A dash means the agent's output carried none.
- Excluded trials failed for a reason outside the agent (bad key, botbrig failure, agent missing from the image). They are left out of every rate; the reason is in the trial's `result.json`.
- With few trials, treat differences under one trial's worth of pass rate as noise.
