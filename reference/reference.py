"""The outside reference: the exact tokens a well-known library gives for 16 questions.

Our own engine will be judged against reference/tokens.json, and milestone 1 sends the token numbers
in questions/48.json. If this script or those files were wrong, a wrong engine could pass, or a server
could be asked something else than we say.

    reference.py compare    check 48.json with the tokenizer, answer again, compare with tokens.json
    reference.py write      answer again and replace tokens.json
    reference.py questions  write questions/48.json with the tokenizer (needs no weights)
    reference.py form       only check that both files are well formed (needs no library)
"""

import hashlib
import json
import os
import platform
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TOKENS = ROOT / "reference" / "tokens.json"
# Plain JSON: model, commit, then one line per question with its "number" (from 1), "text" and "tokens".
ASKED = ROOT / "questions" / "48.json"
# sha256 of the token lists in 48.json, so that "form" sees a changed number without the tokenizer.
# It catches an edit of that file alone. It does not catch an edit of the file and this line together,
# and says nothing about the tokenizer: "compare" checks that.
ASKED_TOKENS_SHA256 = "fe0e020348a114f39d44a3f93c2b642a0cfef65c398889f0729252f3cf6c8aee"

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

# The questions of milestone 1, from docs/milestones/1-interfaces.md: the first nine above and seven more,
# each with three endings. All openings with the first ending come first.
OPENINGS = QUESTIONS[:9] + [
    "To keep tomatoes alive in a dry summer,",
    "The bus was late again because",
    "A bicycle stays upright when",
    "He unpacked the old radio and found",
    "for i in range(10):",
    "The library closes at nine, and late books",
    "On a clear night in winter, the stars",
]
ENDINGS = [
    "",
    " There is a short answer and a long answer. The short one fits on a postcard, and it goes like this:",
    " Before we get to that, a few words about the weather. It rained on Monday, and by Wednesday the whole street "
    "smelled of wet leaves. Nobody minded much, since the bakery stayed open. With that settled, let us go back to "
    "the start and say that",
]
ASKED_TEXTS = [opening + ending for ending in ENDINGS for opening in OPENINGS]


def sha256(path):
    with open(path, "rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def download(weights=True):
    """Fetches the model at the pinned commit into .cache/ and checks the model file.

    Without weights it fetches only the small files, which is all the tokenizer needs.
    """
    os.environ["HF_HOME"] = str(ROOT / ".cache" / "hf")
    os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"
    os.environ["HF_HUB_DISABLE_PROGRESS_BARS"] = "1"
    from huggingface_hub import snapshot_download

    patterns = [f for f in FILES if weights or f != "model.safetensors"]
    folder = Path(snapshot_download(MODEL, revision=COMMIT, allow_patterns=patterns))
    if not weights:
        return folder
    model = folder / "model.safetensors"
    got = sha256(model)
    if got != SHA256:
        model.resolve().unlink()  # so the next run downloads it again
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


def tokenize_asked():
    """The text of questions/48.json as the pinned tokenizer makes it."""
    folder = download(weights=False)
    from transformers import AutoTokenizer

    tokenizer = AutoTokenizer.from_pretrained(folder)
    rows = [{"number": n, "text": t, "tokens": tokenizer(t)["input_ids"]} for n, t in enumerate(ASKED_TEXTS, 1)]
    return render({"model": MODEL, "commit": COMMIT, "questions": rows})


def asked_problems(text):
    """What is wrong with the text of questions/48.json; empty when nothing is."""
    data = json.loads(text)
    found = []
    if render(data) != text:
        found.append("layout differs from what 'questions' produces")
    if (data["model"], data["commit"]) != (MODEL, COMMIT):
        found.append("model or commit differs from reference.py")
    rows = data["questions"]
    if [(q["number"], q["text"]) for q in rows] != list(enumerate(ASKED_TEXTS, 1)):
        found.append(f"the numbers or texts are not the {len(ASKED_TEXTS)} in reference.py, in order")
    for n, q in enumerate(rows, 1):
        if not q["tokens"] or not all(type(t) is int and 0 <= t < VOCABULARY for t in q["tokens"]):
            found.append(f"question {n}: no tokens, or one that is not a number the model has")
    if hashlib.sha256(json.dumps([q["tokens"] for q in rows]).encode()).hexdigest() != ASKED_TOKENS_SHA256:
        found.append("the token lists differ from those ASKED_TOKENS_SHA256 in reference.py was made from")
    return found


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


def check_form(path, find):
    wrong = find(path.read_text())
    if wrong:
        sys.exit(f"{path.relative_to(ROOT)}: " + "; ".join(wrong))


def write_asked():
    text = tokenize_asked()
    ASKED.parent.mkdir(exist_ok=True)
    ASKED.write_text(text)
    lengths = [len(q["tokens"]) for q in json.loads(text)["questions"]]
    print(f"wrote {ASKED.relative_to(ROOT)}: {len(lengths)} questions, {sum(lengths)} tokens, ", end="")
    print(f"shortest {min(lengths)}, longest {max(lengths)}")


def main(mode):
    if mode == "questions":
        write_asked()
        return
    if mode == "write":
        new = TOKENS.with_suffix(".tmp")
        new.write_text(render(produce()))
        new.replace(TOKENS)
        print(f"wrote {TOKENS.relative_to(ROOT)}")
        return
    check_form(TOKENS, problems)
    check_form(ASKED, asked_problems)
    if mode == "form":
        print("ok      reference/tokens.json and questions/48.json are well formed")
        return
    if tokenize_asked() != ASKED.read_text():
        sys.exit("DIFFERENT. questions/48.json is not what the pinned tokenizer gives")
    print(f"same    all {len(ASKED_TEXTS)} questions in questions/48.json have the tokenizer's numbers")
    old, new = json.loads(TOKENS.read_text()), produce()
    difference = first_difference(old, new)
    if difference:
        sys.exit(f"DIFFERENT. {difference}\ncommitted on {old['made_on']}, now on {new['made_on']}")
    print(f"same    all {len(QUESTIONS)} x {STEPS} answer tokens match ({new['made_on']})")
    print(f"        smallest gap now: {new['smallest_gap']}")


if __name__ == "__main__":
    if sys.argv[1:] not in (["compare"], ["write"], ["questions"], ["form"]):
        sys.exit("usage: reference.py compare|write|questions|form")
    main(sys.argv[1])
