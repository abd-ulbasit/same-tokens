"""The outside reference: the exact tokens a well-known library gives for 16 questions.

Our own engine will be judged against reference/tokens.json, and the tool sends the token numbers in
questions/48.json and questions/48-apart.json. If this script or those files were wrong, a wrong engine could
pass, or a server could be asked something else than we say.

    reference.py compare        check the question files with the tokenizer, answer again, compare with the old files
    reference.py write          answer again and replace tokens.json, values.json, sampled.json and the files of
                                reference/tiny/ (not its weights)
    reference.py write values   replace only values.json
    reference.py write tiny     replace only the files in reference/tiny/
    reference.py write sampled  replace only the two sampled.json
    reference.py questions      write both question files with the tokenizer (needs no weights)
    reference.py form           only check that the committed files are well formed (needs no library)
    reference.py tiny [FOLDER]  make the weights of the tiny model, once (see tiny.py)

reference/values.json holds the layer values of question 16: what the library had inside it, not only what it
answered. What this shares with the tiny model is in layers.py. reference/sampled.json and reference/tiny/sampled.json
hold the answers at a temperature, chosen as sampled.py says, and reference/choices.json single choices (choices.py).
"""

import functools
import hashlib
import json
import sys
from pathlib import Path

import choices
import sampled
import tiny
from layers import (
    ROOT,
    THREADS,
    answer,
    answer_problems,
    answer_with_values,
    check_form,
    compare_tokens,
    expected_lines,
    made_on,
    pin_problems,
    read_values,
    render,
    render_values,
    replace_file,
    report_values,
    row_widths,
    sha256,
    smallest_gap,
    value_lines,
    values_problems,
)

TOKENS = ROOT / "reference" / "tokens.json"
SAMPLED = ROOT / "reference" / "sampled.json"  # the answers at a temperature
# sha256 of the whole file, as VALUES_SHA256: "form" sees a changed distance, which needs the library to work out.
SAMPLED_SHA256 = "0df23d953e00448fe446ae6f80b963713dfbccabcba5a778367acb2433b7b869"
# Plain JSON: model, commit, then one line per question with its "number" (from 1), "text" and "tokens".
ASKED = ROOT / "questions" / "48.json"
# sha256 of the whole file, so that "form" sees any changed byte without the tokenizer. Checking only the
# fields we know is not enough: Go's encoding/json ignores the case of a key, so an added "Tokens" would
# be what Go reads. "questions" prints the sum to paste here. An edit of the file and this line together
# passes "form": "compare" then catches other token numbers, but not reworded texts.
ASKED_SHA256 = "3b6b835e88d97eaaaed643534f3b2eb4666ecd68f4782d9acc28e9b978b6d79d"
# The same questions for our engine, which keeps blocks of 16 tokens and finds them again: three have a shorter
# opening, so that nobody finds a block of somebody else (docs/milestones/5-interfaces.md). llama.cpp keeps 48.json.
APART = ROOT / "questions" / "48-apart.json"
APART_SHA256 = "3f3b503c015b7c62b415f17d2294037a55cfdfb1a0c1d3a5d74047d686e689b7"
BLOCK = 16  # tokens

MODEL = "HuggingFaceTB/SmolLM2-135M"
COMMIT = "93efa2f097d58c2a74874c7e644dbc9b0cee75a2"
SHA256 = "80521b40281d6ce74e35c9282c22539e75aa0ac8578892b2a59955ef78d55da1"  # of model.safetensors
FILES = ["*.json", "merges.txt", "model.safetensors"]
VOCABULARY = 49152  # "vocab_size" in the model's config.json
STEPS = 64

# The layer values: one question at the end of its own tokens and at the last position read (the last answer
# token is never read), every 9th number of each part and every 99th score.
VALUES = ROOT / "reference" / "values.json"
# sha256 of the whole file, as ASKED_SHA256. "write" prints it.
VALUES_SHA256 = "098a58a03284fd5c26df296012f523ebb8f8da6b12a7c68b300f3bcd6ce3628e"
WATCHED, POSITIONS, EVERY, EVERY_SCORE = 16, (79, 142), 9, 99
TOLERANCE = 0.00002
LAYERS = 30  # "num_hidden_layers" in config.json, and the sizes below
WIDTHS = row_widths(width=576, queries=9, keys=3, head_width=64, vocabulary=VOCABULARY)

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

# The questions of milestone 1, from docs/milestones/1-interfaces.md: eight of the first nine above and eight more,
# each with three endings. All openings with the first ending come first.
# Numbers 4 and 14 replaced others, whose answers split a character over two tokens on some processors. llama.cpp
# leaves such a token out of a stream, so what had arrived before a kill could not be counted.
OPENINGS = [
    *QUESTIONS[:3],
    "The train to the coast leaves at",
    *QUESTIONS[4:9],
    "To keep tomatoes alive in a dry summer,",
    "The bus was late again because",
    "A bicycle stays upright when",
    "He unpacked the old radio and found",
    "To sharpen a kitchen knife, hold it",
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
# Opening 9, cut: questions 9, 25 and 41.
APART_OPENINGS = [*OPENINGS[:8], "The recipe calls for two cups of flour,", *OPENINGS[9:]]
APART_TEXTS = [opening + ending for ending in ENDINGS for opening in APART_OPENINGS]


def download(weights=True):
    """Fetches the model at the pinned commit into .cache/ and checks the model file.

    Without weights it fetches only the small files, which is all the tokenizer needs.
    """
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


@functools.cache
def load():
    """The tokenizer and the model. Loaded once: tokens.json and sampled.json come from the same one."""
    folder = download()
    import torch
    from transformers import AutoModelForCausalLM, AutoTokenizer

    torch.set_num_threads(THREADS)
    tokenizer = AutoTokenizer.from_pretrained(folder)
    return tokenizer, AutoModelForCausalLM.from_pretrained(folder, dtype=torch.float32).eval()


def produce():
    """Answers again. Returns what tokens.json and values.json should hold."""
    tokenizer, model = load()
    import torch

    questions = []
    with torch.inference_mode():
        for number, text in enumerate(QUESTIONS, 1):
            prompt = tokenizer(text)["input_ids"]
            if number == WATCHED:
                tokens, gaps, taken = answer_with_values(model, prompt, STEPS)
                values = value_lines(number, taken, EVERY, EVERY_SCORE)
            else:
                tokens, gaps = answer(model, prompt, STEPS)
            questions.append({"question": text, "prompt": prompt, "answer": tokens, "gaps": gaps})
    head = {"model": MODEL, "commit": COMMIT, "sha256": SHA256, "numbers": "float32", "made_on": made_on()}
    answers = {**head, "smallest_gap": smallest_gap(questions), "questions": questions}
    return answers, {"sha256": SHA256, "tolerance": TOLERANCE, "values": values}


def produce_sampled(seeds=None):
    """What sampled.json should hold. See sampled.answers for seeds."""
    tokenizer, model = load()
    keys = {"model": MODEL, "commit": COMMIT, "sha256": SHA256}
    asked = [(text, tokenizer(text)["input_ids"]) for text in QUESTIONS]
    return sampled.produce(model, keys, asked, STEPS, seeds)


def sampled_problems(text):
    """What is wrong with the text of sampled.json; empty when nothing is."""
    asked = json.loads(TOKENS.read_text())["questions"]
    keys = {"model": MODEL, "commit": COMMIT, "sha256": SHA256}
    found = sampled.problems(text, keys, [q["prompt"] for q in asked], STEPS, VOCABULARY)
    if not found and [q.get("question") for q in json.loads(text)["questions"]] != QUESTIONS:
        found.append("the questions differ from reference.py")
    return found


def check_forms():
    """Every committed file is well formed. Needs no library."""
    check_form(choices.PATH, choices.problems)  # first: a slip in the formula is said as one
    check_form(TOKENS, problems)
    check_form(ASKED, asked_problems)
    check_form(APART, apart_problems)
    check_form(VALUES, layer_problems)
    tiny.form()
    check_form(SAMPLED, sampled_problems)
    check_form(sampled.TINY, sampled.tiny_problems)
    for path in (SAMPLED, sampled.TINY):
        sampled.check_comparison(json.loads(path.read_text()))
    print("ok      reference/sampled.json, reference/tiny/sampled.json and reference/choices.json are well formed")


def check_pins():
    """Apart from check_forms, so that "compare" can first name the token that changed and then come here."""
    check_form(SAMPLED, lambda text: pin_problems(text, SAMPLED_SHA256, "SAMPLED_SHA256"))
    check_form(sampled.TINY, lambda text: pin_problems(text, tiny.SAMPLED_SHA256, "SAMPLED_SHA256 in tiny.py"))


def layer_problems(text):
    """What is wrong with the text of values.json; empty when nothing is."""
    places = [(WATCHED, position) for position in POSITIONS]
    expected = expected_lines(WIDTHS, LAYERS, places, EVERY, EVERY_SCORE)
    pinned = pin_problems(text, VALUES_SHA256, "VALUES_SHA256")
    return pinned + values_problems(text, SHA256, TOLERANCE, expected)


def write(which):
    """which: [] for everything, ["values"], ["tiny"] or ["sampled"] for one part."""
    if which in ([], ["values"]):
        tokens, values = produce()
        if not which:
            replace_file(TOKENS, render(tokens))
        replace_file(VALUES, render_values(values))
        print(f'now set in reference/reference.py: VALUES_SHA256 = "{sha256(VALUES)}"')
    if which in ([], ["tiny"]):
        tiny.write()
    if which != ["values"]:
        replace_file(sampled.TINY, render(sampled.produce_tiny()))
        print(f'now set in reference/tiny.py: SAMPLED_SHA256 = "{sha256(sampled.TINY)}"')
    if which in ([], ["sampled"]):
        replace_file(SAMPLED, render(produce_sampled()))
        print(f'now set in reference/reference.py: SAMPLED_SHA256 = "{sha256(SAMPLED)}"')


def tokenize(texts):
    """The text of a question file as the pinned tokenizer makes it."""
    folder = download(weights=False)
    from transformers import AutoTokenizer

    tokenizer = AutoTokenizer.from_pretrained(folder)
    rows = [{"number": n, "text": t, "tokens": tokenizer(t)["input_ids"]} for n, t in enumerate(texts, 1)]
    return render({"model": MODEL, "commit": COMMIT, "questions": rows})


def question_problems(text, texts, pinned, constant):
    """What is wrong with the text of a question file; empty when nothing is."""
    found = []
    if hashlib.sha256(text.encode()).hexdigest() != pinned:
        found.append(f"the file's sha256 differs from {constant} in reference.py")
    if [q["text"] for q in json.loads(text)["questions"]] != texts:
        found.append(f"the texts are not the {len(texts)} in reference.py, in order")
    return found


def asked_problems(text):
    return question_problems(text, ASKED_TEXTS, ASKED_SHA256, "ASKED_SHA256")


def apart_problems(text):
    shared = shared_beginnings(json.loads(text)["questions"])
    return shared + question_problems(text, APART_TEXTS, APART_SHA256, "APART_SHA256")


def shared_beginnings(questions):
    """Every question that begins with the same block of tokens as an earlier one.

    A question of exactly one block counts too: with a token of its answer behind it, a longer one could find it.
    """
    found, seen = [], {}
    for question in questions:
        if len(question["tokens"]) < BLOCK:
            continue
        earlier = seen.setdefault(tuple(question["tokens"][:BLOCK]), question["number"])
        if earlier != question["number"]:
            found.append(f"questions {earlier} and {question['number']} begin with the same {BLOCK} tokens")
    return found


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
    found += answer_problems(data["questions"], STEPS, VOCABULARY)
    if not found and data["smallest_gap"] != smallest_gap(data["questions"]):
        found.append("smallest_gap does not match the gaps")
    return found


def write_questions(path, texts, constant):
    text = tokenize(texts)
    path.parent.mkdir(exist_ok=True)
    path.write_text(text)
    lengths = [len(q["tokens"]) for q in json.loads(text)["questions"]]
    print(f"wrote {path.relative_to(ROOT)}: {len(lengths)} questions, {sum(lengths)} tokens, ", end="")
    print(f"shortest {min(lengths)}, longest {max(lengths)}")
    print(f'now set in reference/reference.py: {constant} = "{sha256(path)}"')


def compare_questions(path, texts):
    name = path.relative_to(ROOT)
    if tokenize(texts) != path.read_text():
        sys.exit(f"DIFFERENT. {name} is not what the pinned tokenizer gives")
    print(f"same    all {len(texts)} questions in {name} have the tokenizer's numbers")


def main(mode, rest):
    if mode == "questions":
        write_questions(ASKED, ASKED_TEXTS, "ASKED_SHA256")
        write_questions(APART, APART_TEXTS, "APART_SHA256")
        return
    if mode == "tiny":
        tiny.make(*map(Path, rest))
        return
    if mode == "write":
        write(rest)
        return
    check_forms()
    if mode == "form":
        check_pins()
        print("ok      reference/tokens.json, reference/values.json and both files in questions/ are well formed")
        return
    tiny.compare()  # first: it needs no download
    sampled.compare(sampled.TINY, "tiny model", sampled.produce_tiny(sampled.seeds_of(sampled.TINY)))
    compare_questions(ASKED, ASKED_TEXTS)
    compare_questions(APART, APART_TEXTS)
    old, (new, now) = json.loads(TOKENS.read_text()), produce()
    difference = compare_tokens(old, new)
    if difference:
        sys.exit(f"DIFFERENT. {difference}\ncommitted on {old['made_on']}, now on {new['made_on']}")
    print(f"same    all {len(QUESTIONS)} x {STEPS} answer tokens match ({new['made_on']})")
    print(f"        smallest gap now: {new['smallest_gap']}")
    report_values("real model", read_values(VALUES.read_text()), now)
    sampled.compare(SAMPLED, "real model", produce_sampled(sampled.seeds_of(SAMPLED)))
    check_pins()  # last: a changed token is named above


if __name__ == "__main__":
    words = sys.argv[1:]
    known = (
        ["compare"],
        ["write"],
        ["write", "tiny"],
        ["write", "values"],
        ["write", "sampled"],
        ["questions"],
        ["form"],
        ["tiny"],
    )
    if words not in known and (words[:1] != ["tiny"] or len(words) != 2):
        sys.exit("usage: reference.py compare|write [tiny|values|sampled]|questions|form|tiny [FOLDER]")
    main(words[0], words[1:])
