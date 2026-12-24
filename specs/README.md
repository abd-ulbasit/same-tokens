# Sharing cache memory safely, as a model

This folder holds a **model**: a small description of the design, not the program. A checker called
[Quint](https://quint.sh) walks through *every* order in which things can happen in the model, within the sizes
set at the top of the file, and looks for one that breaks the promise. If it finds one, it prints the story step by step.

```bash
specs/check.sh
```

That checks five things: the promise holds when nothing is broken, each planted break is caught, the model really
reaches the interesting case, the file has no type errors, and `blocks.map` is what the model gives. About a minute.
It needs Java 21 and Node 20, or newer, and Go.

## The map

`blocks.map` is the whole unbroken model written out as text, so that a Go test can walk the real code through it
without Java. The first line holds the sha256 of `blocks.qnt`, the second names the columns. Then each line is one
state: its number, what it holds, and every step the model allows there with the number of the state it leads to.
State 0 is the start. `-` means nothing. The file is made, never written by hand:

```bash
make specs-write
```

Run it after **any** change to `blocks.qnt`, also in a comment, when the change is meant to stay. Until then
`make specs` fails, and `make check` will fail too once a Go test reads the map. If you only tried something, as in
the exercise below, put the model back instead.

## How to read `blocks.qnt`

Start at the bottom with `readsOwnPrefix`: *every block a request relies on holds exactly the numbers for that request's
own prefix.* Then the six variables. The pair to understand is `label` (what a block is filed under) and `data` (what was
really computed into it): every bug here is a moment when the two differ and somebody trusts the label. Then the actions:
share, take, fill, stop.

A line such as `free' = free.exclude(Set(b))` means "in the next step, `free` is this". Everything that does not change is
listed too. `all { }` means all of these must hold. `any { }` means the checker tries each one.

## Exercise, before you run anything

For each break, write in [the notebook](../docs/NOTEBOOK.md): will the promise fail, and what is the **shortest
story** you can think of that breaks it? Then run it and compare.

```bash
specs/check.sh still_free
specs/check.sh too_early
specs/check.sh keeps_label
```

Each prints the shortest story there is, one step at a time, showing only what that step changed.

After that, remove one condition from the unbroken model yourself, predict, and run the check again. `WRONG blocks.map`
is expected then, because the model changed. To see the story, and then to put the model back:

```bash
specs/check.sh intact
git restore specs/blocks.qnt
```

The second command throws away every change to that file that is not committed.

## What a pass does not mean

- It says the **design** is sound, not that the engine follows it. Tests that replay the model's stories against the real code do that.
- It covers 3 blocks and 3 requests of two blocks each, and only whole blocks. A real request also has a last block that is partly filled. The engine never shares that one.
- When two requests need the same block, the second one waits here until it is filled. The engine does the same.
- It says nothing about the numbers themselves. Whether the same sums give the same bits is tested, not modelled.
- It does not show that every request finishes. Two requests could push each other out forever and the promise would still hold.
