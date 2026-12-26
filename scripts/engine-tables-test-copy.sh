# The parts about what is published, of engine-tables-test.sh: read by it, not run by itself.
# shellcheck shell=bash disable=SC2329,SC2154,SC2034,SC2016

if part refused; then
tiny && with safe 1 && with show-safe 1 && run
is "a refused table ends with 1" test "$status" = 1
is "it is not in results/, and nor is the old one" gone "$out" safe
is "nor is the other one of the pair" gone "$out" fast
is "both are kept where they can be looked at" eval 'kept safe && kept fast'
is "and that is said" eval 'says "safe is refused." && ! says "fast is refused." &&
  says "count only as a pair, so neither is in results/engine-mac. Both are in .cache/engine-tables/tables-"'
is "the other table is still made" test "$(tools run)" = 2
tiny && with fast 1 && with show-fast 1 && run
is "a refused second table ends with 1" test "$status" = 1
is "neither it nor the one before it is published" gone "$out" safe fast
is "both are kept" eval 'kept safe && kept fast'
is "and which one was refused is said" eval 'says "fast is refused." && ! says "safe is refused."'
tiny && with show-safe 1 && run
is "a table that show refuses is not published either" test "$status" = 1 -a ! -e "$out/safe.json"
tiny && with safe 1 && run
is "nor one that run refused" test "$status" = 1 -a ! -e "$out/safe.json"
tiny && with safe 1 && with show-safe 1 && run && run
is "a later call does not remove a refused table" test "$(cat "$repo"/.cache/engine-tables/*/safe.json | wc -l)" -eq 2
tiny && with price 1 && with show-price 1 && run price
is "a refused price ends with 1" test "$status" = 1
is "is not in results/" gone "$out" price
is "and is kept" kept price
tiny && with show-price 1 && run price
is "a price that show refuses is not published either" test "$status" = 1 -a ! -e "$out/price.json"
fi

if part broken; then
for code in 2 3 137; do
  tiny && with safe "$code" && run
  is "a tool that ends with $code ends it with 2" ends 2 "safe: the tool ended with $code"
  is "with no second table and nothing published" test "$(tools run)" = 1 -a ! -e "$out/safe.json" -a ! -e "$out/fast.json"
done
tiny && with show-price 2 && run price
is "a price whose text cannot be made ends with 2" ends 2 "show-price: the tool ended with 2"
is "and is not published" gone "$out" price
tiny && with price 4 && run price
is "a price that ends with 4 ends with 2" ends 2 "price: the tool ended with 4"
tiny && with show-fast 3 && run
is "a show that ends with 3 ends with 2" ends 2 "show-fast: the tool ended with 3"
is "and publishes neither table" gone "$out" safe fast
tiny && with nofile-safe && run
is "a tool that says 0 and writes no file has not run" ends 2 "safe: the tool ended with 0 and left no"
tiny && with notable-show-safe && run
is "nor has a show that prints nothing" ends 2 "show-safe: the tool ended with 0 and left no"
is "and nothing is published" gone "$out" safe
tiny && with cp safe.txt && run
is "a full disk at the second file ends with 2" ends 2 "copying to results/engine-mac failed"
is "and leaves neither half in results/" gone "$out" safe fast
is "while both are kept" kept safe
tiny && with cp fast.txt && run
is "a full disk at the fourth file ends with 2" ends 2 "copying to results/engine-mac failed"
is "and leaves none of the four" gone "$out" safe fast
tiny && with cp safe.txt && with stop-taking-back && grouped
is "a second stop while a failed copy is taken back ends with 2" ends 2 "copying to results/engine-mac failed"
is "and it is all taken back" gone "$out" safe fast
tiny && with cp fast.txt && with rm-fails safe.json && run
is "a file that cannot be taken back is named" ends 2 "Could not remove, do it by hand: results/engine-mac/safe.json"
is "and the others are taken back" eval 'gone "$out" fast && [[ ! -e $out/safe.txt ]]'
for file in safe.json safe.txt fast.json fast.txt; do
  tiny && with cp-signal "$file" && run
  is "a signal while $file of the four is copied ends with 2" test "$status" = 2
  is "after all four are there ($file)" new "$out" safe fast
done
# Started with bash and not through "env": the env of Ubuntu 26.04 puts /dev/null in place of a closed output.
tiny && status=0 && { bash "$repo/scripts/engine-tables.sh" tables >&- 2>"$tmp/out" || status=$?; }
is "with standard output closed it ends with 2" ends 2 "writing to standard output failed"
is "starts no tool and gives up the lock" test "$(tools run)" = 0 -a ! -e "$repo/.cache/engine.lock"
is "and leaves no old table" gone "$out" safe fast
tiny && status=0 && { bash "$repo/scripts/engine-tables.sh" tables >&- 2>&- || status=$?; }
is "with both outputs closed it still ends with 2" test "$status" = 2
# A pipe whose reader has left, before anything is written: a fifo whose reading end is closed again. GitHub's
# runner ignores the signal of such a pipe from the start, and bash cannot undo that, so perl turns it on.
# shellcheck disable=SC2094 # one fifo, opened twice on purpose
tiny && mkfifo "$CODES/pipe" && exec 7<>"$CODES/pipe" 6>"$CODES/pipe" 7>&-
status=0 && { perl -e '$SIG{PIPE} = "DEFAULT"; exec @ARGV or exit 3' "$repo/scripts/engine-tables.sh" tables >&6 2>"$tmp/out" || status=$?; }
exec 6>&-
is "into a pipe whose reader has left it ends with 2" ends 2 "writing to standard output failed"
is "and gives up the lock" unlocked
tiny && : >"$repo/.cache/engine-tables" && run
is "a folder for the programs that cannot be made ends with 2" test "$status" = 2
fi
