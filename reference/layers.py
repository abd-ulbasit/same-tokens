"""What the outside references of the real model and of the tiny one share: answering one question with the
library, reading the layer values on the way, and writing and checking the files.

Our engine will be judged against these files. If this module read the wrong module of the library, or a check
here let a changed file pass, a wrong engine could pass too.

"Layer values" are rows of numbers inside the model (see docs/PRD.md and report.Values in
docs/milestones/2-interfaces.md). Nothing here knows which model it is looking at.
"""

import copy
import hashlib
import json
import math
import os
import platform
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
THREADS = 4
VALUE_KEYS = ("question", "position", "part", "layer", "every")  # then "largest" and "numbers"
IN_LAYER = ["normalize 1", "query", "key", "value", "attention", "normalize 2", "think", "layer"]

# The library reads these when it is imported, so they are set before any caller can import it.
os.environ["HF_HOME"] = str(ROOT / ".cache" / "hf")
os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"
os.environ["HF_HUB_DISABLE_PROGRESS_BARS"] = "1"


def sha256(path):
    with open(path, "rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def made_on():
    return f"{platform.system()} {platform.machine()}, {THREADS} threads"


def answer(model, prompt, steps, after=None, pick=None):
    """One question alone, greedy (temperature 0). Returns the tokens and, per step, best minus second best score.

    With pick the token is pick(scores, position) instead; positions count from the first token of the question.
    after(step) is called when the library has done step 0 (the whole question), 1, 2 and so on.
    """
    import torch
    from transformers import DynamicCache

    tokens, gaps, cache, step_input = [], [], DynamicCache(), torch.tensor([prompt])
    for step in range(steps):
        out = model(input_ids=step_input, cache=cache, use_cache=True)  # the cache grows in place
        if after:
            after(step)
        scores = out.logits[0, -1]
        best = torch.topk(scores, 2)
        tokens.append(int(best.indices[0]) if pick is None else pick(scores.tolist(), len(prompt) + step))
        gaps.append(float(f"{float(best.values[0] - best.values[1]):.4g}"))
        step_input = torch.tensor([[tokens[-1]]])
    return tokens, gaps


def parts(model):
    """The compared parts in the order they are made: (name, layer, the library's module whose output it is).

    The outputs of q_proj, k_proj and v_proj are the queries, keys and values before they are turned by position.
    "attention" and "think" are what is added to the row, not the row after adding.
    """
    found = [("embed", -1, model.model.embed_tokens)]
    for n, layer in enumerate(model.model.layers):
        found += [
            ("normalize 1", n, layer.input_layernorm),
            ("query", n, layer.self_attn.q_proj),
            ("key", n, layer.self_attn.k_proj),
            ("value", n, layer.self_attn.v_proj),
            ("attention", n, layer.self_attn),
            ("normalize 2", n, layer.post_attention_layernorm),
            ("think", n, layer.mlp),
            ("layer", n, layer),
        ]
    return [*found, ("normalize 3", -1, model.model.norm), ("scores", -1, model.lm_head)]


def answer_with_values(model, prompt, steps):
    """As answer(), and the rows of every part at two positions: the end of the question and the last one read.

    Returns tokens, gaps and [(position, [(part, layer, row), ...]), ...].
    """
    latest, taken = {}, []

    def keep(key):
        def hook(_module, _inputs, output):
            out = output[0] if isinstance(output, tuple) else output
            latest[key] = out[0, -1].detach().clone()  # the one question, the last position of this step

        return hook

    wanted = parts(model)
    handles = [module.register_forward_hook(keep((part, layer))) for part, layer, module in wanted]

    def after(step):
        if step in (0, steps - 1):
            # Step 0 ends at the last position of the question, every later step reads one more.
            taken.append((len(prompt) - 1 + step, [(part, layer, latest[part, layer]) for part, layer, _ in wanted]))
        latest.clear()  # a part the library stops calling must fail, not repeat an old row

    try:
        tokens, gaps = answer(model, prompt, steps, after)
    finally:
        for handle in handles:
            handle.remove()
    return tokens, gaps, taken


def row_widths(width, queries, keys, head_width, vocabulary):
    """How many numbers a row of each part has. Queries, keys and values: all heads side by side."""
    widths = dict.fromkeys(["embed", *IN_LAYER, "normalize 3"], width)
    heads = {"query": queries * head_width, "key": keys * head_width, "value": keys * head_width}
    return widths | heads | {"scores": vocabulary}


def expected_lines(widths, layer_count, places, every, every_score):
    """The lines a values.json must have, known without the library. places: [(question, position), ...].

    One (question, position, part, layer, every, how many numbers) each.
    """
    rows = [("embed", -1)] + [(part, n) for n in range(layer_count) for part in IN_LAYER]
    rows += [("normalize 3", -1), ("scores", -1)]
    lines = []
    for question, position in places:
        for part, layer in rows:
            n = every_score if part == "scores" else every
            lines.append((question, position, part, layer, n, len(range(0, widths[part], n))))
    return lines


def value_lines(question, taken, every, every_score):
    """One entry per row, keeping numbers 0, every, 2*every ... (of the scores: every_score)."""
    lines = []
    for position, rows in taken:
        for part, layer, row in rows:
            n = every_score if part == "scores" else every
            key = dict(zip(VALUE_KEYS, (question, position, part, layer, n), strict=True))
            lines.append({**key, "largest": row.abs().max().item(), "numbers": row[::n].tolist()})
    return lines


def render(data):
    """Plain JSON with one question per line."""
    head = [f"  {json.dumps(k)}: {json.dumps(v)}," for k, v in data.items() if k != "questions"]
    rows = ",\n".join("    " + json.dumps(q) for q in data["questions"])
    return "\n".join(["{", *head, '  "questions": [', rows, "  ]", "}"]) + "\n"


def render_values(data):
    """Plain JSON with one row of the model per line. 9 digits are enough to give back the same float32."""

    def line(v):
        start = json.dumps({k: v[k] for k in VALUE_KEYS})[:-1]
        numbers = ", ".join(f"{x:.9g}" for x in v["numbers"])
        return f'    {start}, "largest": {v["largest"]:.9g}, "numbers": [{numbers}]}}'

    head = [f'  "sha256": {json.dumps(data["sha256"])},', f'  "tolerance": {json.dumps(data["tolerance"])},']
    rows = ",\n".join(line(v) for v in data["values"])
    return "\n".join(["{", *head, '  "values": [', rows, "  ]", "}"]) + "\n"


def read_values(text):
    # "-0" is a whole number to Python, which has no minus zero: without this it would come back as "0".
    return json.loads(text, parse_int=lambda s: -0.0 if s == "-0" else int(s))


def line_name(v):
    return f"question {v['question']}, position {v['position']}, layer {v['layer']}, {v['part']}"


def values_problems(text, sha, tolerance, expected):
    """What is wrong with the text of a values.json; empty when nothing is.

    expected has one (question, position, part, layer, every, how many numbers) for each line, in order.
    """
    try:
        data = read_values(text)
        for v in data["values"]:  # before the layout, which would not say what is wrong
            if not all(math.isfinite(x) for x in [v["largest"], *v["numbers"]]):
                return [f"{line_name(v)}: a number is not finite"]
        if render_values(data) != text:
            return ["layout differs from what 'write' produces"]
        found = []
        if (data["sha256"], data["tolerance"]) != (sha, tolerance):
            found.append(f"sha256 or tolerance differs: needs {sha} and {tolerance}")
        lines = data["values"]
        if len(lines) != len(expected):
            found.append(f"has {len(lines)} lines, needs {len(expected)}")
        for n, (v, (*key, count)) in enumerate(zip(lines, expected, strict=False), 1):
            if [v[k] for k in VALUE_KEYS] != key:
                wanted = line_name(dict(zip(VALUE_KEYS, key, strict=True)))
                return [*found, f"line {n} of the values is {line_name(v)}, needs {wanted} (every {key[-1]})"]
            found += [f"{line_name(v)}: {wrong}" for wrong in row_problems(v, count)]
        return found
    except (ValueError, KeyError, TypeError) as error:
        return [f"cannot be read as layer values: {type(error).__name__}: {error}"]


def row_problems(v, count):
    numbers, largest = v["numbers"], v["largest"]
    if len(numbers) != count:
        return [f"has {len(numbers)} numbers, needs {count}"]
    kept = max(abs(x) for x in numbers)
    # A "largest" that is too large would make the comparison weaker. With every number kept it is known exactly.
    if largest <= 0 or largest < kept or (v["every"] == 1 and largest != kept):
        return [f"largest is {largest:.9g}, the largest number kept is {kept:.9g}"]
    return []


def values_difference(old, new, tolerance):
    """Returns (what is off first, None) or (None, the worst difference / largest and where it is)."""
    if len(old) != len(new):
        return f"{len(old)} lines committed, {len(new)} now", None
    worst = (0.0, "nowhere: every number is the same")
    for a, b in zip(old, new, strict=True):
        if [a[k] for k in VALUE_KEYS] != [b[k] for k in VALUE_KEYS] or len(a["numbers"]) != len(b["numbers"]):
            return f"committed line is {line_name(a)}, now {line_name(b)}", None
        names = ["largest", *(f"number {i * a['every']}" for i in range(len(a["numbers"])))]
        pairs = zip([a["largest"], *a["numbers"]], [b["largest"], *b["numbers"]], strict=True)
        for name, (x, y) in zip(names, pairs, strict=True):
            off = abs(x - y) / a["largest"]
            where = f"{line_name(a)}, {name}: committed {x:.9g}, now {y:.9g}"
            if not off <= tolerance:  # written this way round so that "not a number" is off too
                return f"{where}, off by {off:.3g} of the row's largest, limit {tolerance}", None
            worst = max(worst, (off, where))
    return None, worst


def compare_values(old, new, tolerance):
    """values_difference, after it has shown here that it can refuse: a comparison that accepts all would look well."""
    moved = copy.deepcopy(old)
    moved[-1]["numbers"][-1] += 2 * tolerance * moved[-1]["largest"]
    if values_difference(old, moved, tolerance)[0] is None:
        sys.exit("BROKEN. The comparison of layer values accepts a number moved by twice the limit")
    return values_difference(old, new, tolerance)


def compare_tokens(old, new):
    """first_difference, after the same kind of check: the last token of all, one higher."""
    moved = copy.deepcopy(old)
    moved["questions"][-1]["answer"][-1] += 1
    if first_difference(old, moved) is None:
        sys.exit("BROKEN. The comparison of tokens accepts a changed token")
    return first_difference(old, new)


def pin_problems(text, pinned, constant):
    """For a committed file whose every byte is pinned in the code: a small edit can pass every other check."""
    got = hashlib.sha256(text.encode()).hexdigest()
    return [] if got == pinned else [f"the file's sha256 is {got}, {constant} says otherwise"]


def report_values(model_name, committed, now):
    """Stops with what is off first, or says how close the two are."""
    wrong, worst = compare_values(committed["values"], now["values"], committed["tolerance"])
    if wrong:
        sys.exit(f"DIFFERENT. {model_name}, {wrong}")
    print(f"same    {model_name}: all {len(committed['values'])} rows of layer values within {committed['tolerance']}")
    print(f"        worst {worst[0]:.3g} at {worst[1]}")


def answer_problems(questions, steps, vocabulary):
    """What is wrong with the tokens and gaps of the questions of a tokens.json."""
    found = []
    for n, q in enumerate(questions, 1):
        ids = q["prompt"] + q["answer"]
        if not q["prompt"] or not all(type(t) is int and 0 <= t < vocabulary for t in ids):
            found.append(f"question {n}: a token is not a number the model has")
        if len(q["answer"]) != steps or len(q["gaps"]) != steps:
            found.append(f"question {n}: needs {steps} answer tokens and {steps} gaps")
        if not all(0 <= g < float("inf") for g in q["gaps"]):
            found.append(f"question {n}: a gap is negative or not a number")
    return found


def smallest_gap(questions):
    """Questions and steps are counted from 1."""
    gap, q, step = min((g, q, s) for q, item in enumerate(questions, 1) for s, g in enumerate(item["gaps"], 1))
    return {"gap": gap, "question": q, "step": step}


def first_difference(old, new):
    for q, (a, b) in enumerate(zip(old["questions"], new["questions"], strict=True), 1):
        if a["prompt"] != b["prompt"]:
            return f"question {q}: the question's own tokens differ: committed {a['prompt']}, now {b['prompt']}"
        for step, (x, y) in enumerate(zip(a["answer"], b["answer"], strict=True)):
            if x != y:
                return (
                    f"question {q}, step {step + 1}: committed token {x} (gap {a['gaps'][step]}), "
                    f"now {y} (gap {b['gaps'][step]})"
                )
    return None


def check_form(path, find):
    wrong = find(path.read_bytes().decode())  # as stored: read_text() would hide \r\n
    if wrong:
        shown = wrong[:5] + ([f"and {len(wrong) - 5} more"] if len(wrong) > 5 else [])
        sys.exit(f"{path.relative_to(ROOT)}: " + "; ".join(shown))


def replace_file(path, text):
    """Writes beside the file first, so that a failure leaves the old one whole."""
    new = path.with_suffix(".tmp")
    new.write_text(text)
    new.replace(path)
    print(f"wrote {path.relative_to(ROOT)}")
