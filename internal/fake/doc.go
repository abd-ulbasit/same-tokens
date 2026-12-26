// Package fake is a server that speaks the part of llama.cpp's API that the tool
// uses, and answers from a rule instead of a model. It can also speak like our
// own engine: that fake is in the files engine*.go and shares only the rule, the
// mark in the state folder and a few timings with the other.
//
// It exists so that the tool can be tested against a server whose right table is
// known in advance. It has a small real scheduler: requests are combined into
// calls, share a memory and are pushed out of it, and the counters are counted
// where those things happen, never worked out from a formula.
//
// A third fake speaks like vLLM, in the files vllm*.go: its replies, its
// counters and the log with a line for each step.
//
// It can be told to lie (lies.go), each lie changing one habit (habits.go) of
// the honest server (turn.go, server.go), which can be read without them.
//
// One known difference: when the memory is full, llama.cpp first tries the call
// again in halves and so makes a few calls more. This server makes one.
//
// If it were wrong, the tests of the tool would pass for the wrong reason: a
// dishonest counter here could hide the same mistake in the code that judges.
package fake
