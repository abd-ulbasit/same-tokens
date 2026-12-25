package record

// The new fields are closed until the judge has rules for them. A file that has
// one is neither written nor read, whatever server it names: judged by the rules
// of today, a fingerprint or a count of rows would be passed over, and the file
// could pass where it must not.

// newField names a field of file that is closed and not empty, or gives "".
// Writing hands over the file itself, reading a pointer to it.
func newField(file any) string {
	switch f := file.(type) {
	case *Record:
		return newField(*f)
	case *Speed:
		return newField(*f)
	case Record:
		name := inHead(f.Head)
		for i := 0; name == "" && i < len(f.Runs); i++ {
			name = inRun(f.Runs[i])
		}
		for i := 0; name == "" && i < len(f.Kills); i++ {
			name = inKill(f.Kills[i])
		}
		return name
	case Speed:
		name := inHead(f.Head)
		for i := 0; name == "" && i < len(f.Rounds); i++ {
			name = inRun(f.Rounds[i].Run)
		}
		return name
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
