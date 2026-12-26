package record

import "cmp"

// The new fields belong to our engine: the judge has rules for them in its table
// and its price, and nowhere else. Judged by the rules for llama.cpp, a
// fingerprint or a count of rows would be passed over, and the file could pass
// where it must not. So every other file that has one is neither written nor
// read: a file of llama.cpp, a speed file, a file of vllm until it has rules,
// and one of a server nobody knows. A price is kept to our engine by price.go.
// Those of vLLM alone, see ofVLLM, have no rules in any file yet.

// newField names a field of file that it may not have and is not empty, or gives
// "". Writing hands over the file itself, reading a pointer to it.
func newField(file any) string {
	switch f := file.(type) {
	case *Record:
		return newField(*f)
	case *Speed:
		return newField(*f)
	case *Price:
		return newField(*f)
	case Price:
		return inPrice(f)
	case Record:
		if f.Speaks == "engine" {
			// The one table that holds them, but those of vLLM; the judge asks
			// for each.
			return ofVLLM(f.Head, f.Runs, f.Kills)
		}
		name := inHead(f.Head)
		for i := 0; name == "" && i < len(f.Runs); i++ {
			name = inRun(f.Runs[i])
		}
		for i := 0; name == "" && i < len(f.Kills); i++ {
			name = inKill(f.Kills[i])
		}
		return cmp.Or(name, ofVLLM(f.Head, f.Runs, f.Kills))
	case Speed:
		name := inHead(f.Head)
		for i := 0; name == "" && i < len(f.Rounds); i++ {
			name = inRun(f.Rounds[i].Run)
		}
		runs := make([]Run, len(f.Rounds))
		for i, r := range f.Rounds {
			runs[i] = r.Run
		}
		return cmp.Or(name, ofVLLM(f.Head, runs, nil))
	}
	return ""
}

// inPrice looks for the fields of vLLM alone. A price is of our engine, whose
// other new fields it may hold, see ofEngine.
func inPrice(p Price) string {
	runs := make([]Run, len(p.Rounds))
	for i, r := range p.Rounds {
		runs[i] = r.Run
	}
	return ofVLLM(p.Head, runs, nil)
}

// whoMayHave says, of a field that newField named, which files may have it.
func whoMayHave(name string) string {
	switch name {
	case "Features", "Steps", "First": // those of ofVLLM
		return "a field of vLLM alone, which no file may have yet"
	}
	return "a field that only a table or a price of our engine may have"
}

// ofVLLM names a field of vLLM alone that is not empty, or gives "". It is the
// one list of them, for every kind of file.
func ofVLLM(h Head, runs []Run, kills []Kill) string {
	if h.Features != "" {
		return "Features"
	}
	for _, r := range runs {
		if r.Before.Steps != nil || r.After.Steps != nil {
			return "Steps"
		}
	}
	for _, k := range kills {
		switch {
		case k.Before.Steps != nil || k.After.Steps != nil:
			return "Steps"
		case k.First != nil:
			return "First"
		}
	}
	return ""
}

func inHead(h Head) string {
	switch {
	case h.Speaks != "":
		return "Speaks"
	case len(h.Unsaid) > 0:
		return "Unsaid"
	}
	for _, s := range h.Servers {
		if s.Broken != "" {
			return "Broken"
		}
	}
	return ""
}

func inRun(r Run) string {
	if r.Before.Counted != nil || r.After.Counted != nil {
		return "Counted"
	}
	for _, a := range r.Answers {
		if name := inAnswer(a); name != "" {
			return name
		}
	}
	return ""
}

func inKill(k Kill) string {
	switch {
	case len(k.Scores) > 0:
		return "Scores"
	case k.Marked != "":
		return "Marked"
	case k.Before.Counted != nil || k.After.Counted != nil:
		return "Counted"
	}
	return inAnswer(k.Rest)
}

func inAnswer(a Answer) string {
	switch {
	case len(a.Scores) > 0:
		return "Scores"
	case a.Start != "":
		return "Start"
	}
	return ""
}
