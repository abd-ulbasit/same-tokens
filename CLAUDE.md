# Working in this repository

**Same tokens** measures when a model server's answer changes although the question did not, and builds a small engine
made so that it does not. Read [docs/PRD.md](docs/PRD.md) first.

## How we work

All code here is written by Claude. The owner decides what gets built, reviews every change, and must be able to
explain every part. That makes two things matter more than speed: code that is easy to read, and checks that
can be trusted.

1. **The PRD decides.** [docs/PRD.md](docs/PRD.md) says what to build and what not to. If the code and the PRD disagree, stop and ask. Do not start a milestone the owner has not said yes to.
2. **Do not touch the judge.** These change only when the owner asks: the fixed definitions and milestones in the PRD, everything in `specs/`, the owner's predictions, and any check that decides pass or fail. Never weaken a check to make it pass. If a check looks wrong, say so and stop.
3. **A check counts only after it has failed.** For every new check, show it catching a mistake planted on purpose, in the same change.
4. **`docs/NOTEBOOK.md` belongs to the owner.** Claude may add an empty entry to fill in. It never writes the predictions or the explanations.

## Code

- Plain Go, standard library first. Each new dependency needs its reason in the commit message.
- One job per package. A function fits on a screen. A file over about 300 lines needs splitting.
- No reflection, no code generation, no generics or interfaces with one user. The boring way wins.
- Every package opens with a comment that says what it does, why it exists, and what would go wrong if it were wrong.
- Comments explain why. Names explain what.
- Errors say what was being done and with which input. No silent fallbacks.
- `make check` for every change. Also `make specs` when `specs/` changes, and `make reference` when `reference/` changes. CI runs the same commands.

## Changes

- Small: aim for under 300 changed lines, not counting generated files or test data.
- Each description has three short parts: **how it works**, **how I know it works** (command and result), **what to look at closely**.
- Say plainly what was not tested.

## Words

- Short sentences, everyday words, no em dashes.
- Every number comes from a file in this repository or a linked source. Never from memory.
- No secrets, tokens, addresses, personal details or home paths in files, logs or recordings.
- Credit earlier work by name and link. Never write "first" or "only".

## Only in this project

- Compare token numbers, never text. For our own engine compare scores bit for bit as well.
- Every comparison has a control that must match (alone, twice) and a version that must fail (the fast path that breaks rule 1).
- A result for "together" counts only if the server's own counters show it worked on several requests at once.
- In the engine's sums, write `float32(a*b) + c`, never `a*b + c`. Go may otherwise join the two steps on some processors and round differently.
- No matrix library in the engine; Go's own `math` package is fine. Libraries are used only to make the reference.
- No sum in the engine is split between threads. A test runs it with different thread counts.
- The engine stays under about 3,000 lines, tests not counted.
- Say "in these situations, for this model, on this type of processor". Never write that something is proven correct.
