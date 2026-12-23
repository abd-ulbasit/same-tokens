"""The outside reference: the exact tokens a well-known library gives for 16 questions.

Our own engine will be judged against reference/tokens.json. If this script or that file were wrong,
a wrong engine could pass.

    reference.py compare   answer again and compare every token with tokens.json
    reference.py write     answer again and replace tokens.json
    reference.py form      only check that tokens.json is well formed (needs no library)
"""

import hashlib
import json
import os
import platform
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TOKENS = ROOT / "reference" / "tokens.json"

MODEL = "HuggingFaceTB/SmolLM2-135M"
COMMIT = "93efa2f097d58c2a74874c7e644dbc9b0cee75a2"
SHA256 = "80521b40281d6ce74e35c9282c22539e75aa0ac8578892b2a59955ef78d55da1"  # of model.safetensors
FILES = ["*.json", "merges.txt", "model.safetensors"]
VOCABULARY = 49152  # "vocab_size" in the model's config.json
STEPS = 64
THREADS = 4

# Different lengths, from a few tokens to a paragraph.
QUESTIONS = [
    "Hello",
    "def fibonacci(n):",
    "The capital of France is",
    "SELECT name FROM users WHERE",
    "Water boils at a temperature of",
    "The difference between TCP and UDP is",
    "Once upon a time there was a small village where",
    "Kubernetes is a system that runs containers. When a Pod dies,",
    "The recipe calls for two cups of flour, one egg and a pinch of salt. First,",
    "Dear team, I am writing to tell you about a change to the way we review code. Starting next week,",
    "Question: A train leaves at nine and travels for three hours at sixty miles an hour. How far does it go? Answer:",
    "Here are the rules of the library. Books may be kept for three weeks. Late books cost a small fee. "
    "Members who lose a book must",
    "My favourite season is autumn, for many reasons. The air is cool, the leaves turn red and gold, "
    "and the evenings are quiet. On weekends I like to",
    "Consider the following points. First, the history of the bridge. Second, its present state. "
    "Third, what the people who cross it every day expect from the city. In short,",
    "This is a longer passage that continues for some time. It mentions rivers, engines, contracts, gardens, "
    "satellites and bread, in no particular order. A reader might wonder why. The answer is simple: we want "
    "questions of different lengths. With that said,",
    "Meeting notes. Present: the whole team. The first item was the release date, which moved by one week because "
    "a test kept failing. The second item was the test itself: it passed alone and failed when other tests ran "
    "at the same time. After some discussion we agreed that a test which cannot be repeated cannot be trusted. "
    "The third item was lunch. The action for next week is to",
]


def sha256(path):
    with open(path, "rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def download():
    """Fetches the model at the pinned commit into .cache/ and checks the model file."""
    os.environ["HF_HOME"] = str(ROOT / ".cache" / "hf")
    os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"
    os.environ["HF_HUB_DISABLE_PROGRESS_BARS"] = "1"
    from huggingface_hub import snapshot_download

    folder = Path(snapshot_download(MODEL, revision=COMMIT, allow_patterns=FILES))
    weights = folder / "model.safetensors"
    got = sha256(weights)
    if got != SHA256:
        weights.resolve().unlink()  # so the next run downloads it again
        sys.exit(f"{MODEL} model.safetensors: sha256 is {got}, expected {SHA256}. File deleted.")
    return folder


def answer(model, prompt):
    """Greedy (temperature 0), one question alone. Returns the tokens and, per step, best minus second best score."""
    import torch
    from transformers import DynamicCache

    tokens, gaps, cache, step_input = [], [], DynamicCache(), torch.tensor([prompt])
    for _ in range(STEPS):
        out = model(input_ids=step_input, cache=cache, use_cache=True)  # the cache grows in place
        best = torch.topk(out.logits[0, -1], 2)
        tokens.append(int(best.indices[0]))
        gaps.append(float(f"{float(best.values[0] - best.values[1]):.4g}"))
        step_input = torch.tensor([[tokens[-1]]])
    return tokens, gaps


def produce():
    folder = download()
    import torch
    from transformers import AutoModelForCausalLM, AutoTokenizer

    torch.set_num_threads(THREADS)
    tokenizer = AutoTokenizer.from_pretrained(folder)
    model = AutoModelForCausalLM.from_pretrained(folder, dtype=torch.float32).eval()
    questions = []
    with torch.inference_mode():
        for text in QUESTIONS:
            prompt = tokenizer(text)["input_ids"]
            tokens, gaps = answer(model, prompt)
            questions.append({"question": text, "prompt": prompt, "answer": tokens, "gaps": gaps})
    made_on = f"{platform.system()} {platform.machine()}, {THREADS} threads"
    head = {"model": MODEL, "commit": COMMIT, "sha256": SHA256, "numbers": "float32", "made_on": made_on}
    return {**head, "smallest_gap": smallest_gap(questions), "questions": questions}


def smallest_gap(questions):
    """Questions and steps are counted from 1."""
    gap, q, step = min((g, q, s) for q, item in enumerate(questions, 1) for s, g in enumerate(item["gaps"], 1))
    return {"gap": gap, "question": q, "step": step}


def render(data):
    """Plain JSON with one question per line."""
    head = [f"  {json.dumps(k)}: {json.dumps(v)}," for k, v in data.items() if k != "questions"]
    rows = ",\n".join("    " + json.dumps(q) for q in data["questions"])
    return "\n".join(["{", *head, '  "questions": [', rows, "  ]", "}"]) + "\n"


def first_difference(old, new):
    for q, (a, b) in enumerate(zip(old["questions"], new["questions"], strict=True), 1):
        if a["prompt"] != b["prompt"]:
            return f"question {q}: the question's own tokens differ: committed {a['prompt']}, now {b['prompt']}"
        for step in range(STEPS):
            if a["answer"][step] != b["answer"][step]:
                return (
                    f"question {q}, step {step + 1}: committed token {a['answer'][step]} (gap {a['gaps'][step]}), "
                    f"now {b['answer'][step]} (gap {b['gaps'][step]})"
                )
    return None


def problems(text):
    """What is wrong with the text of tokens.json; empty when nothing is."""
    data = json.loads(text)
    found = []
    if render(data) != text:
        found.append("layout differs from what 'write' produces")
    if (data["model"], data["commit"], data["sha256"]) != (MODEL, COMMIT, SHA256):
        found.append("model, commit or sha256 differs from reference.py")
    if [q["question"] for q in data["questions"]] != QUESTIONS:
        return found + ["the questions differ from reference.py"]
    for n, q in enumerate(data["questions"], 1):
        ids = q["prompt"] + q["answer"]
        if not q["prompt"] or not all(type(t) is int and 0 <= t < VOCABULARY for t in ids):
            found.append(f"question {n}: a token is not a number the model has")
        if len(q["answer"]) != STEPS or len(q["gaps"]) != STEPS:
            found.append(f"question {n}: needs {STEPS} answer tokens and {STEPS} gaps")
        if not all(0 <= g < float("inf") for g in q["gaps"]):
            found.append(f"question {n}: a gap is negative or not a number")
    if not found and data["smallest_gap"] != smallest_gap(data["questions"]):
        found.append("smallest_gap does not match the gaps")
    return found


def main(mode):
    if mode == "write":
        new = TOKENS.with_suffix(".tmp")
        new.write_text(render(produce()))
        new.replace(TOKENS)
        print(f"wrote {TOKENS.relative_to(ROOT)}")
        return
    wrong = problems(TOKENS.read_text())
    if wrong:
        sys.exit("reference/tokens.json: " + "; ".join(wrong))
    if mode == "form":
        print("ok      reference/tokens.json is well formed")
        return
    old, new = json.loads(TOKENS.read_text()), produce()
    difference = first_difference(old, new)
    if difference:
        sys.exit(f"DIFFERENT. {difference}\ncommitted on {old['made_on']}, now on {new['made_on']}")
    print(f"same    all {len(QUESTIONS)} x {STEPS} answer tokens match ({new['made_on']})")
    print(f"        smallest gap now: {new['smallest_gap']}")


if __name__ == "__main__":
    if sys.argv[1:] not in (["compare"], ["write"], ["form"]):
        sys.exit("usage: reference.py compare|write|form")
    main(sys.argv[1])
