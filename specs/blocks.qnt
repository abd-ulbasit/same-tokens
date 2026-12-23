// Who may use a block of cache memory, and when, in about 100 lines.
//
// An inference server keeps what it has already computed for a prompt in fixed-size blocks.
// Two requests with the same beginning share blocks. When memory runs out, a request can lose
// its blocks and start again later. A mistake here is silent: the server reads someone else's
// numbers and still produces fluent text.
//
// The promise: a request never relies on a block that does not hold exactly its own prefix.
//
// BREAK plants one realistic mistake:
//   "none"           nothing planted; the promise must hold
//   "still_free"     a shared block stays on the free list, so it can be handed out again
//   "too_early"      a request shares a block that is still being filled
//   "keeps_label"    a request is stopped while filling a block, and the block keeps its label
module blocks {
  const BREAK: str

  pure val BLOCKS = Set(1, 2, 3)
  // One letter stands for one full block of prompt tokens. r1 and r2 begin the same way.
  pure val PROMPT = Map("r1" -> ["s", "a"], "r2" -> ["s", "b"], "r3" -> ["c", "d"])
  pure val REQUESTS = PROMPT.keys()
  pure val NOTHING: List[str] = []

  var label: int -> List[str]   // the prefix a block is filed under; others look here to share it
  var data: int -> List[str]    // the prefix its numbers were really computed from
  var users: int -> int         // how many requests hold the block
  var free: Set[int]            // blocks that may be handed out and overwritten
  var held: str -> List[int]    // per request: its blocks, in prompt order
  var filling: str -> bool      // per request: is its last block still being computed?

  def prefix(r: str, n: int): List[str] = PROMPT.get(r).slice(0, n)
  def count(r: str): int = length(held.get(r))
  def wanted(r: str): List[str] = prefix(r, count(r) + 1)
  def canGrow(r: str): bool = not(filling.get(r)) and count(r) < length(PROMPT.get(r))
  def beingFilled(b: int): bool =
    REQUESTS.exists(r => filling.get(r) and held.get(r)[count(r) - 1] == b)

  action init = all {
    label' = BLOCKS.mapBy(_ => NOTHING), data' = BLOCKS.mapBy(_ => NOTHING),
    users' = BLOCKS.mapBy(_ => 0), free' = BLOCKS,
    held' = REQUESTS.mapBy(_ => []), filling' = REQUESTS.mapBy(_ => false),
  }

  // Someone already computed this prefix: use their block.
  action share(r: str, b: int): bool = all {
    canGrow(r), label.get(b) == wanted(r),
    BREAK == "too_early" or not(beingFilled(b)),
    users' = users.setBy(b, n => n + 1),
    free' = if (BREAK == "still_free") free else free.exclude(Set(b)),
    held' = held.setBy(r, bs => bs.append(b)),
    label' = label, data' = data, filling' = filling,
  }

  // Nobody has it: take a free block and file it under the new prefix. The numbers come later.
  action take(r: str, b: int): bool = all {
    canGrow(r), free.contains(b), BLOCKS.forall(x => label.get(x) != wanted(r)),
    label' = label.set(b, wanted(r)),
    users' = users.set(b, 1),
    free' = free.exclude(Set(b)),
    held' = held.setBy(r, bs => bs.append(b)),
    filling' = filling.set(r, true),
    data' = data,
  }

  // The computation for the last block is done.
  action fill(r: str): bool = all {
    filling.get(r),
    data' = data.set(held.get(r)[count(r) - 1], prefix(r, count(r))),
    filling' = filling.set(r, false),
    label' = label, users' = users, free' = free, held' = held,
  }

  // Finished, or pushed out to make room. Either way the blocks go back. A finished block keeps
  // its label so others can share it; a half-filled one must lose it.
  action stop(r: str): bool = {
    val mine = held.get(r).indices().map(i => held.get(r)[i])
    val left = BLOCKS.mapBy(b => if (mine.contains(b)) users.get(b) - 1 else users.get(b))
    all {
      count(r) > 0,
      users' = left,
      free' = free.union(mine.filter(b => left.get(b) == 0)),
      held' = held.set(r, []),
      filling' = filling.set(r, false),
      label' = if (filling.get(r) and BREAK != "keeps_label")
        label.set(held.get(r)[count(r) - 1], NOTHING) else label,
      data' = data,
    }
  }

  action step = {
    nondet r = REQUESTS.oneOf()
    nondet b = BLOCKS.oneOf()
    any { share(r, b), take(r, b), fill(r), stop(r) }
  }

  // Blocks a request relies on: all it holds, except the one it is computing itself right now.
  def relied(r: str): Set[int] =
    0.to(count(r) - 1).filter(i => not(filling.get(r) and i == count(r) - 1))

  // THE PROMISE
  val readsOwnPrefix = REQUESTS.forall(r =>
    relied(r).forall(i => data.get(held.get(r)[i]) == prefix(r, i + 1)))

  // Not a promise: the checker must BREAK this one. It says "one block is never shared by two requests
  // while another, used before, is being filled again for a different prefix". If the checker cannot
  // break it, sharing and pushing out never really happen in the model and a pass means nothing.
  val neverSharedAndReused = not(and {
    BLOCKS.exists(b => users.get(b) > 1),
    BLOCKS.exists(b => data.get(b) != NOTHING and label.get(b) != NOTHING and label.get(b) != data.get(b)),
  })
}

module intact      { import blocks(BREAK = "none").* }
module still_free  { import blocks(BREAK = "still_free").* }
module too_early   { import blocks(BREAK = "too_early").* }
module keeps_label { import blocks(BREAK = "keeps_label").* }
