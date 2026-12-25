// Carrying an answer on when an engine dies, in about 130 lines.
//
// A router stands between the reader and the engines. It passes each token on and remembers it.
// If the engine breaks off, it asks another one for the rest: the question, the tokens it remembers,
// and the length that is left. A mistake here is silent: the reader gets an answer with a token
// lost, doubled or changed, and it still reads well.
//
// The promise: what the reader received is always the beginning of the full answer.
//
// The answer has 3 tokens and the router has 3 tries. A token is written as the position it was made
// for, so the full answer is 1, 2, 3. A token that arrived only half is written as 0.
//
// BREAK plants one realistic mistake:
//   "none"            nothing planted; the promise must hold
//   "counts_again"    the engine counts positions from the start of its own piece
//   "forgets_last"    the router asks before it remembers the last token it passed on
//   "trusts_engine"   the router counts as passed on what the engine says it wrote
//   "hears_old"       the router still takes tokens from an engine it has given up
//   "takes_half"      the router takes a token that arrived half
module rescue {
  const BREAK: str

  pure val LENGTH = 3
  pure val TRIES = Set(1, 2, 3)
  pure val HALF = 0

  var got: List[int]           // what the reader received
  var known: List[int]         // what the router remembers
  var tries: int               // how often the router asked
  var hears: int               // the try it reads from, 0 for none
  var asked: int -> int        // per try: how many tokens were known when it began
  var wrote: int -> int        // per try: how many tokens its engine wrote
  var way: int -> List[int]    // per try: tokens written that have not arrived at the router yet
  var alive: int -> bool       // per try: is its engine still at work?

  // Nothing can come after the end of the answer.
  def complete(t: int): bool = asked.get(t) + wrote.get(t) == LENGTH
  def whole(tokens: List[int]): bool = length(tokens) > 0 and tokens[0] != HALF

  action init = all {
    got' = [], known' = [], tries' = 0, hears' = 0,
    asked' = TRIES.mapBy(_ => 0), wrote' = TRIES.mapBy(_ => 0),
    way' = TRIES.mapBy(_ => []), alive' = TRIES.mapBy(_ => false),
  }

  // A new try, with what is known.
  action ask = {
    val from = if (BREAK == "forgets_last" and length(known) > 0) length(known) - 1 else length(known)
    all {
      hears == 0, tries < TRIES.size(), length(known) < LENGTH,
      tries' = tries + 1, hears' = tries + 1,
      asked' = asked.set(tries + 1, from),
      alive' = alive.set(tries + 1, true),
      got' = got, known' = known, wrote' = wrote, way' = way,
    }
  }

  // The engine of try t chooses one more token. One that was given up does so too, but then
  // the model lets at most one token be on the way: more would show nothing new.
  action write(t: int): bool = {
    val position = asked.get(t) + wrote.get(t) + 1
    val token = if (BREAK == "counts_again") wrote.get(t) + 1 else position
    all {
      alive.get(t), not(complete(t)),
      t == hears or length(way.get(t)) == 0,
      wrote' = wrote.setBy(t, n => n + 1),
      way' = way.setBy(t, w => w.append(token)),
      got' = got, known' = known, tries' = tries, hears' = hears, asked' = asked, alive' = alive,
    }
  }

  // The engine of try t dies. Of what is on the way the first n tokens still arrive,
  // and perhaps half of the next one. Only the engine the router reads from is killed here:
  // nobody reads from one that was given up, so its death would change nothing anybody sees.
  action kill(t: int, n: int, half: bool): bool = all {
    t == hears, alive.get(t), n <= length(way.get(t)), not(half) or n < length(way.get(t)),
    alive' = alive.set(t, false),
    way' = way.setBy(t, w => if (half) w.slice(0, n).append(HALF) else w.slice(0, n)),
    got' = got, known' = known, tries' = tries, hears' = hears, asked' = asked, wrote' = wrote,
  }

  // The router passes one token on and remembers it. Both in one step: if it died in between,
  // the answer would be lost anyway.
  action hear(t: int): bool = all {
    t == hears or (BREAK == "hears_old" and t <= tries),
    length(known) < LENGTH, // with the last token the answer is done
    length(way.get(t)) > 0,
    BREAK == "takes_half" or way.get(t)[0] != HALF,
    got' = got.append(way.get(t)[0]),
    known' = known.append(way.get(t)[0]),
    way' = way.setBy(t, w => w.slice(1, length(w))),
    tries' = tries, hears' = hears, asked' = asked, wrote' = wrote, alive' = alive,
  }

  // The router gives up the engine it reads from: the connection has ended and nothing whole
  // is left, or the engine is alive and the connection broke or a line was wrong. What is on
  // the way is thrown away.
  action leave = all {
    hears != 0, length(known) < LENGTH, // a complete answer is done: nothing to give up
    alive.get(hears) or not(whole(way.get(hears))),
    hears' = 0,
    way' = way.set(hears, []),
    known' = if (BREAK == "trusts_engine") range(1, asked.get(hears) + wrote.get(hears) + 1) else known,
    got' = got, tries' = tries, asked' = asked, wrote' = wrote, alive' = alive,
  }

  action step = {
    nondet t = TRIES.oneOf()
    nondet n = 0.to(LENGTH).oneOf()
    nondet half = Set(false, true).oneOf()
    any { ask, write(t), kill(t, n, half), hear(t), leave }
  }

  // THE PROMISE
  val alwaysABeginning = length(got) <= LENGTH and got.indices().forall(i => got[i] == i + 1)

  // Not a promise: the checker must BREAK this one. It says "a complete answer never needs all
  // three tries, with a token lost in a dead engine and an engine that was given up still at
  // work". If the checker cannot break it, the hard cases never happen and a pass means nothing.
  val neverHandedOverTwice = not(and {
    length(got) == LENGTH,
    tries == 3,
    // A try wrote further than where the next one had to begin, and it is dead: that token was lost.
    Set(1, 2).exists(t => not(alive.get(t)) and asked.get(t) + wrote.get(t) > asked.get(t + 1)),
    Set(1, 2).exists(t => alive.get(t) and not(complete(t))),
  })
}

module intact        { import rescue(BREAK = "none").* }
module counts_again  { import rescue(BREAK = "counts_again").* }
module forgets_last  { import rescue(BREAK = "forgets_last").* }
module trusts_engine { import rescue(BREAK = "trusts_engine").* }
module hears_old     { import rescue(BREAK = "hears_old").* }
module takes_half    { import rescue(BREAK = "takes_half").* }
