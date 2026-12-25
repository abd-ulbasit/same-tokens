package engine

import "fmt"

// Sizes says how large a model is, and which file holds it. Nothing is guessed from
// the file: Load takes this one only.
type Sizes struct {
	Width, Queries, Keys, HeadWidth, Layers, Wide, Vocabulary, Positions int
	AngleBase                                                            float64
	Small                                                                float32
	File                                                                 string // the sha256 of the one file with these sizes
}

// SmolLM2 is SmolLM2-135M, and Tiny the made-up model in reference/tiny.
var (
	SmolLM2 = Sizes{576, 9, 3, 64, 30, 1536, 49152, 8192, 100000, 1e-5,
		"80521b40281d6ce74e35c9282c22539e75aa0ac8578892b2a59955ef78d55da1"}
	Tiny = Sizes{64, 4, 2, 16, 2, 80, 64, 256, 100000, 1e-5,
		"493654a9d8793a4d17df4dfbeefeb61247dbdbf92ea6c4a6b1089d7cf342cb88"}
)

// tensor is one tensor the file must have, and where its numbers go. into points
// at the field of the Model or of one of its layers that Load fills with them, so
// that the list below is also the only place that says which tensor is which.
type tensor struct {
	name  string // without ".weight", which every name ends in
	shape []int  // outputs by inputs
	into  *[]float32
}

// tensors lists all of them: the table "Parts and tensors" of
// docs/milestones/2-interfaces.md, in its order. m.layers must have its length.
func (s Sizes) tensors(m *Model) []tensor {
	width, wide := s.Width, s.Wide
	queries, keys := s.Queries*s.HeadWidth, s.Keys*s.HeadWidth
	list := []tensor{
		{"model.embed_tokens", []int{s.Vocabulary, width}, &m.tokens},
		{"model.norm", []int{width}, &m.last},
	}
	for n := range m.layers {
		l, in := &m.layers[n], fmt.Sprintf("model.layers.%d.", n)
		list = append(list,
			tensor{in + "input_layernorm", []int{width}, &l.first},
			tensor{in + "self_attn.q_proj", []int{queries, width}, &l.query},
			tensor{in + "self_attn.k_proj", []int{keys, width}, &l.key},
			tensor{in + "self_attn.v_proj", []int{keys, width}, &l.value},
			tensor{in + "self_attn.o_proj", []int{width, queries}, &l.out},
			tensor{in + "post_attention_layernorm", []int{width}, &l.second},
			tensor{in + "mlp.gate_proj", []int{wide, width}, &l.gate},
			tensor{in + "mlp.up_proj", []int{wide, width}, &l.up},
			tensor{in + "mlp.down_proj", []int{width, wide}, &l.down},
		)
	}
	return list
}
