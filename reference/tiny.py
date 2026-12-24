"""The tiny model: a made-up model of the same kind as the real one, small enough to commit, so that our engine
can be judged without any download. Its weights are random, so its answers mean nothing.

If it were wrong, the engine's own tests would accept a wrong engine. Its rows are small on purpose: then a
wrong constant in a normalize shows in the layer values.

reference/tiny/ holds the weights, the answers and the layer values. reference.py is the command: "tiny" makes
the weights, once; "write" and "compare" only answer from them. See docs/milestones/2-interfaces.md, note J2.
"""

import json
import random
import sys

import layers

FOLDER = layers.ROOT / "reference" / "tiny"
SHA256 = "493654a9d8793a4d17df4dfbeefeb61247dbdbf92ea6c4a6b1089d7cf342cb88"  # of model.safetensors
# sha256 of the two committed files, so that "form" sees any changed byte: a number moved by less than the
# tolerance would pass "compare". "write" prints the sums to paste here.
TOKENS_SHA256 = "624da4cd732a4282a941a443cfa37afa7d2f24e7634ed8abf7a76ece3462f2cc"
VALUES_SHA256 = "73f6b22d53e0de697c2055bf513a65e8f73ab34f1195fc56525bd386f87b2f45"
SEED = 1
VOCABULARY, WIDTH, QUERIES, KEYS, HEAD_WIDTH, LAYERS, WIDE = 64, 64, 4, 2, 16, 2, 80
STEPS = 24
TOLERANCE = 0.000005
# Six questions of random tokens. Python keeps this generator the same, so "form" knows them without the library.
_draw = random.Random(SEED)
PROMPTS = [[_draw.randrange(VOCABULARY) for _ in range(length)] for length in (1, 2, 5, 12, 23, 40)]
# How many numbers a row of each part has. Queries, keys and values: all heads side by side.
WIDTHS = dict.fromkeys(["embed", "normalize 1", "attention", "normalize 2", "think", "layer", "normalize 3"], WIDTH)
WIDTHS |= {"query": QUERIES * HEAD_WIDTH, "key": KEYS * HEAD_WIDTH, "value": KEYS * HEAD_WIDTH, "scores": VOCABULARY}
IN_LAYER = ["normalize 1", "query", "key", "value", "attention", "normalize 2", "think", "layer"]


def empty_model():
    """The library's model of the tiny shape, with whatever weights it starts with."""
    from transformers import LlamaConfig, LlamaForCausalLM

    config = LlamaConfig(
        vocab_size=VOCABULARY,
        hidden_size=WIDTH,
        num_attention_heads=QUERIES,
        num_key_value_heads=KEYS,
        head_dim=HEAD_WIDTH,
        num_hidden_layers=LAYERS,
        intermediate_size=WIDE,
        max_position_embeddings=256,
        rope_parameters={"rope_type": "default", "rope_theta": 100000.0},
        rms_norm_eps=1e-5,
        tie_word_embeddings=True,
        initializer_range=0.15,
    )
    return LlamaForCausalLM(config)


def make(folder=FOLDER):
    """Makes the weights. Never over a file that is there: the committed answers belong to those bytes."""
    path = folder / "model.safetensors"
    if path.exists():
        sys.exit(f"{path} is already there; the tiny model is made once")
    import torch
    from safetensors.torch import save

    torch.manual_seed(SEED)
    model = empty_model()
    inner = model.model
    with torch.no_grad():
        for layer in inner.layers:
            for norm in (layer.input_layernorm, layer.post_attention_layernorm):
                norm.weight.copy_(0.5 + torch.rand(WIDTH))
        inner.norm.weight.copy_(0.5 + torch.rand(WIDTH))
        inner.embed_tokens.weight.mul_(0.2)  # also the table the scores are made with
        for layer in inner.layers:
            layer.self_attn.o_proj.weight.mul_(0.2)
            layer.mlp.down_proj.weight.mul_(0.2)
    state = {k: v.to(torch.bfloat16).contiguous() for k, v in model.state_dict().items() if k != "lm_head.weight"}
    folder.mkdir(parents=True, exist_ok=True)
    with open(path, "xb") as f:
        f.write(save(state))
    print(f"wrote {path}: {path.stat().st_size} bytes, sha256 {layers.sha256(path)}")


def load():
    """The library's model with the committed weights, in float32 as the real one is."""
    check_weights()
    from safetensors.torch import load_file

    state = {k: v.float() for k, v in load_file(FOLDER / "model.safetensors").items()}
    state["lm_head.weight"] = state["model.embed_tokens.weight"]
    model = empty_model()
    model.load_state_dict(state)  # a missing or an extra tensor is an error
    return model.eval()


def check_weights():
    got = layers.sha256(FOLDER / "model.safetensors")
    if got != SHA256:
        sys.exit(f"reference/tiny/model.safetensors: sha256 is {got}, expected {SHA256}")


def produce():
    """Answers again. Returns what tokens.json and values.json should hold."""
    import torch

    torch.set_num_threads(layers.THREADS)
    model = load()
    questions, values = [], []
    with torch.inference_mode():
        for number, prompt in enumerate(PROMPTS, 1):
            tokens, gaps, taken = layers.answer_with_values(model, prompt, STEPS)
            questions.append({"prompt": prompt, "answer": tokens, "gaps": gaps})
            values += layers.value_lines(number, taken, 1, 1)
    head = {"sha256": SHA256, "numbers": "float32", "made_on": layers.made_on()}
    tokens = {**head, "smallest_gap": layers.smallest_gap(questions), "questions": questions}
    return tokens, {"sha256": SHA256, "tolerance": TOLERANCE, "values": values}


def expected_lines():
    """The lines values.json must have, known without the library."""
    rows = [("embed", -1)] + [(part, n) for n in range(LAYERS) for part in IN_LAYER]
    rows += [("normalize 3", -1), ("scores", -1)]
    return [
        (number, position, part, layer, 1, WIDTHS[part])
        for number, prompt in enumerate(PROMPTS, 1)
        for position in (len(prompt) - 1, len(prompt) + STEPS - 2)  # the last answer token is never read
        for part, layer in rows
    ]


def tokens_problems(text):
    """What is wrong with the text of tiny/tokens.json; empty when nothing is."""
    try:
        data = json.loads(text)
        if layers.render(data) != text:
            return ["layout differs from what 'write' produces"]
        keys = ["sha256", "numbers", "made_on", "smallest_gap", "questions"]
        if list(data) != keys or any(list(q) != ["prompt", "answer", "gaps"] for q in data["questions"]):
            return [f"the keys must be {', '.join(keys)}, and in a question prompt, answer, gaps"]
        if [q["prompt"] for q in data["questions"]] != PROMPTS:
            return ["the questions differ from tiny.py"]
        found = layers.answer_problems(data["questions"], STEPS, VOCABULARY)
        if (data["sha256"], data["numbers"]) != (SHA256, "float32"):
            found.append("sha256 or numbers differs from tiny.py")
        if not found and data["smallest_gap"] != layers.smallest_gap(data["questions"]):
            found.append("smallest_gap does not match the gaps")
        return found
    except (ValueError, KeyError, TypeError) as error:
        return [f"cannot be read as tokens: {type(error).__name__}: {error}"]


def form():
    check_weights()
    layers.check_form(
        FOLDER / "tokens.json",
        lambda text: layers.pin_problems(text, TOKENS_SHA256, "TOKENS_SHA256") + tokens_problems(text),
    )
    layers.check_form(
        FOLDER / "values.json",
        lambda text: (
            layers.pin_problems(text, VALUES_SHA256, "VALUES_SHA256")
            + layers.values_problems(text, SHA256, TOLERANCE, expected_lines())
        ),
    )
    print("ok      reference/tiny/: the weights, tokens.json and values.json are well formed")


def write():
    tokens, values = produce()
    layers.replace_file(FOLDER / "tokens.json", layers.render(tokens))
    layers.replace_file(FOLDER / "values.json", layers.render_values(values))
    for constant, name in (("TOKENS_SHA256", "tokens.json"), ("VALUES_SHA256", "values.json")):
        print(f'now set in reference/tiny.py: {constant} = "{layers.sha256(FOLDER / name)}"')


def compare():
    old = json.loads((FOLDER / "tokens.json").read_text())
    committed = layers.read_values((FOLDER / "values.json").read_text())
    new, now = produce()
    difference = layers.compare_tokens(old, new)
    if difference:
        sys.exit(f"DIFFERENT. tiny model, {difference}\ncommitted on {old['made_on']}, now on {new['made_on']}")
    print(f"same    tiny model: all {len(PROMPTS)} x {STEPS} answer tokens match ({new['made_on']})")
    wrong, worst = layers.compare_values(committed["values"], now["values"], committed["tolerance"])
    if wrong:
        sys.exit(f"DIFFERENT. tiny model, {wrong}")
    print(f"same    tiny model: all {len(committed['values'])} rows of layer values within {committed['tolerance']}")
    print(f"        worst {worst[0]:.3g} at {worst[1]}")


if __name__ == "__main__":
    sys.exit("run reference.py, not this file")
