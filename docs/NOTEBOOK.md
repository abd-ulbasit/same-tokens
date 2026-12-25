# Notebook

This file is written by the owner. Claude adds empty entries and nothing else.
A wrong prediction is the useful kind: it shows what to look at.

## How to fill in an entry

1. **Before the run:** how many answers will change, and why do I think so?
2. **After the run:** what did happen? Link the run.
3. **If I was wrong:** what did I not know?
4. **Explain it back:** five sentences, no copying, as if to a colleague who got a different answer.

---

## The model, before running it

| Planted mistake | Will the promise fail? | Shortest story I can think of | What the checker found |
|---|---|---|---|
| `still_free` | | | |
| `too_early` | | | |
| `keeps_label` | | | |

## Milestone 1: the tool, before running it on another type of processor

You have seen the numbers for this Mac. Predict the ones for a GitHub runner (Intel or AMD), with the same 8-bit file.

| Situation | Answers I expect to change, out of 48 | Why |
|---|---|---|
| alone, twice | | |
| together | | |
| too little memory | | |
| killed half way | | |

**After:**

**What I did not know:**

**Explained back:**

## Milestone 3: many at once, before running it

Our own engine answers 32 questions of 64 tokens each, first alone, then together: 8 at once, with little memory. The model works with
32-bit numbers. Do not open [the evidence](evidence/README.md) or the section "Probes" of the design before this is filled in.

| Run | Answers I expect to change, out of 32 | Fingerprints I expect to differ, out of 2,048 | Why |
|---|---|---|---|
| together, safe path | | | |
| together, fast path that breaks rule 1 | | | |

| How often will a request be pushed out, and which one first? | Why |
|---|---|
| | |

**After:**

**What I did not know:**

**Explained back:**

## Milestone 4: kill it, before running it

Two Pods answer questions. One of them is killed 100 times, each time in the middle of its answers, and the other Pod finishes them. Each
answer has 64 tokens and is compared with the same question asked alone, without a kill. [The design](milestones/4.md) can be read before. Do not open
[the evidence](evidence/README.md) or the file for the builders before this is filled in.

| Run | Temperature | Finished answers I expect to change, out of 100 | Will fingerprints differ? | Why |
|---|---|---|---|---|
| as designed | 0 | | | |
| as designed | 0.8, with a seed | | | |
| positions start again after the hand-over | 0 | | | |
| positions start again after the hand-over | 0.8, with a seed | | | |
| fast path that breaks rule 1 | 0 | | | |

| What will the reader notice at the moment of the kill, and for how long? | Why |
|---|---|
| | |

| What could the 100th kill show that the first one did not? | Why |
|---|---|
| | |

**After:**

**What I did not know:**

**Explained back:**

## Milestone 5: the price, and others, before running it

Our own engine answers 48 questions in the five situations of the tool, on the safe path and on the fast path that breaks rule 1, and the
speed of both is measured with eight at once; vLLM answers together too. [The design](milestones/5.md) can be read before, but do not open
[the evidence](evidence/README.md) or the file for the builders before this is filled in. The list "What exists already" in the
[PRD](PRD.md) says what others measured: leave it for later too, if you want to guess without it.

| Our engine: situation | Path | Answers I expect to change, out of 48 | Will scores change? | Why |
|---|---|---|---|---|
| alone, twice | safe | | | |
| alone, twice | fast | | | |
| together | safe | | | |
| together | fast | | | |
| too little memory | safe | | | |
| too little memory | fast | | | |
| finished by a new request | safe | | | |
| finished by a new request | fast | | | |
| killed half way | safe | | | |
| killed half way | fast | | | |

| With eight at once, how many times as fast will the fast path be? | Why |
|---|---|
| | |

| vLLM | Answers I expect to change, out of 48 | Why |
|---|---|---|
| together | | |

**After:**

**What I did not know:**

**Explained back:**
