# agentbench: full-r1-claude

Runs: full-r1-claude · 42 trials

## Overall

| Contender | Pass | Mean partial credit | Median time to pass | Median tokens | Median cost | Excluded (harness errors) |
|---|---|---|---|---|---|---|
| claude@opus | 21/21 (100%) | 1.00 | 51s | 95k | $0.202 | 0 |
| claude@sonnet | 21/21 (100%) | 1.00 | 24s | 58k | $0.050 | 0 |

## Pass rate by case

Each cell: passes/trials, median agent time of the passing trials.

| Case | Difficulty | claude@opus | claude@sonnet |
|---|---|---|---|
| go-pi | easy | 3/3 · 11s | 3/3 · 8s |
| skills-canary | easy | 3/3 · 5s | 3/3 · 5s |
| go-lru-ttl | medium | 3/3 · 95s | 3/3 · 32s |
| rust-pi | medium | 3/3 · 26s | 3/3 · 15s |
| go-ringbuf-bugfix | hard | 3/3 · 61s | 3/3 · 32s |
| rust-expr | hard | 3/3 · 70s | 3/3 · 24s |
| rust-json | hard | 3/3 · 51s | 3/3 · 28s |

## Partial credit by case

Mean fraction of hidden tests passed.

| Case | claude@opus | claude@sonnet |
|---|---|---|
| go-pi | 1.00 | 1.00 |
| skills-canary | 1.00 | 1.00 |
| go-lru-ttl | 1.00 | 1.00 |
| rust-pi | 1.00 | 1.00 |
| go-ringbuf-bugfix | 1.00 | 1.00 |
| rust-expr | 1.00 | 1.00 |
| rust-json | 1.00 | 1.00 |

## Head to head

Per case, the contender with the higher pass rate wins; a tie on pass rate goes to the lower median time to pass (within 10% is a draw).

| A vs B | A wins | B wins | Draws |
|---|---|---|---|
| claude@opus vs claude@sonnet | 0 | 6 | 1 |

## Notes

- Time is the agent process alone, timed inside the container; container start-up is excluded.
- Tokens and cost are what each agent reported; itsy reports tokens but no cost. A dash means the agent's output carried none.
- Excluded trials failed for a reason outside the agent (bad key, botbrig failure, agent missing from the image). They are left out of every rate; the reason is in the trial's `result.json`.
- With few trials, treat differences under one trial's worth of pass rate as noise.
