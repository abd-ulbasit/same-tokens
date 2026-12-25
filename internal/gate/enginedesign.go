package gate

// What the design of milestone 5 fixes for the files of our engine.

import (
	"slices"
	"strings"
)

// engineFileDesign is one file of a folder of our engine.
type engineFileDesign struct {
	name   string
	price  bool     // the third kind of file, which the judge judges as a whole
	more   []string // arguments behind the shared command
	broken string   // the rule every engine of the file says it breaks
	cuts   []int
	length int
}

var engineDesign = []engineFileDesign{
	{name: "safe", cuts: []int{32, 64, 96}, length: 128},
	{name: "fast", cuts: []int{64}, length: 128, more: []string{"-break-rule-1"}, broken: "rule 1"},
	// Its rounds take both paths, and the judge holds each to its name.
	{name: "price", price: true, length: 64},
}

const (
	// engineModelSHA256 is that of model.safetensors, as reference/reference.py pins it.
	engineModelSHA256 = "80521b40281d6ce74e35c9282c22539e75aa0ac8578892b2a59955ef78d55da1"

	// engineMemory is room for eight requests at once, in blocks of 16 tokens.
	engineMemory = 256
	// engineLowMemory, for "too little memory", is a guess from the tiny model.
	// It is chosen for good once, before the real runs, by push-outs and rows
	// calculated again alone, so that no score can have had a say in it.
	engineLowMemory = 80
)

var engineAsks = asking{file: "questions/48-apart.json",
	sum:       "3f3b503c015b7c62b415f17d2294037a55cfdfb1a0c1d3a5d74047d686e689b7",
	sent:      "89dd2d0ac52e055b6237ee9b22a1f4f5540133cbbcbcc09997a3c1a5d3f8e0a4",
	questions: questions}

// engineCommand is the command both paths share, as a results file has it.
var engineCommand = strings.Fields("engine -serve 127.0.0.1:{port} -model model.safetensors -sizes smollm2" +
	" -together 8 -blocks {memory} -threads 4")

func designOf(file string) engineFileDesign {
	name, _, _ := strings.Cut(file, ".")
	return engineDesign[slices.IndexFunc(engineDesign, func(d engineFileDesign) bool { return d.name == name })]
}

// engineNames are the files of a folder.
func engineNames() []string {
	var all []string
	for _, d := range engineDesign {
		all = append(all, d.name+".json", d.name+".txt")
	}
	return all
}
