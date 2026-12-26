# agentbench full-r4: pi and itsy (qwen4 on helios)

Runs: full-r4-helios · 63 trials

## Overall

| Contender | Pass | Mean partial credit | Median time to pass | Median tokens | Median cost | Excluded (harness errors) |
|---|---|---|---|---|---|---|
| itsy-listed@qwen4 | 17/21 (81%) | 0.97 | 298s | 409k | – | 0 |
| itsy@qwen4 | 14/21 (67%) | 0.93 | 277s | 398k | – | 0 |
| pi@qwen4 | 19/21 (90%) | 0.99 | 295s | 172k | – | 0 |

## Pass rate by case

Each cell: passes/trials, median agent time of the passing trials.

| Case | Difficulty | itsy-listed@qwen4 | itsy@qwen4 | pi@qwen4 |
|---|---|---|---|---|
| go-pi | easy | 3/3 · 258s | 3/3 · 179s | 3/3 · 32s |
| skills-canary | easy | 3/3 · 25s | 3/3 · 16s | 3/3 · 7s |
| go-lru-ttl | medium | 2/3 · 363s | 2/3 · 317s | 1/3 · 294s |
| rust-pi | medium | 3/3 · 837s | 1/3 · 173s | 3/3 · 437s |
| go-ringbuf-bugfix | hard | 1/3 · 474s | 0/3 · – | 3/3 · 214s |
| rust-expr | hard | 3/3 · 415s | 2/3 · 413s | 3/3 · 414s |
| rust-json | hard | 2/3 · 622s | 3/3 · 385s | 3/3 · 449s |

## Partial credit by case

Mean fraction of hidden tests passed.

| Case | itsy-listed@qwen4 | itsy@qwen4 | pi@qwen4 |
|---|---|---|---|
| go-pi | 1.00 | 1.00 | 1.00 |
| skills-canary | 1.00 | 1.00 | 1.00 |
| go-lru-ttl | 0.96 | 0.96 | 0.96 |
| rust-pi | 1.00 | 0.62 | 1.00 |
| go-ringbuf-bugfix | 0.92 | 0.94 | 1.00 |
| rust-expr | 1.00 | 0.98 | 1.00 |
| rust-json | 0.89 | 1.00 | 1.00 |

## Head to head

Per case, the contender with the higher pass rate wins; a tie on pass rate goes to the lower median time to pass (within 10% is a draw).

| A vs B | A wins | B wins | Draws |
|---|---|---|---|
| itsy-listed@qwen4 vs itsy@qwen4 | 3 | 4 | 0 |
| itsy-listed@qwen4 vs pi@qwen4 | 1 | 5 | 1 |
| itsy@qwen4 vs pi@qwen4 | 2 | 5 | 0 |

## Notes

- Time is the agent process alone, timed inside the container; container start-up is excluded.
- Tokens and cost are what each agent reported; itsy reports tokens but no cost. A dash means the agent's output carried none.
- Excluded trials failed for a reason outside the agent (bad key, botbrig failure, agent missing from the image). They are left out of every rate; the reason is in the trial's `result.json`.
- With few trials, treat differences under one trial's worth of pass rate as noise.
