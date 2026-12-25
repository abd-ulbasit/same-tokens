"""The outside reference at a temperature: the library's scores, and our formula for choosing a token written a
second time, in Python, from the text of docs/milestones/4-interfaces.md, "Choosing at a temperature".

Our own engine will be judged against reference/sampled.json and reference/tiny/sampled.json. If the formula here
were wrong in the same way as the engine's, or a changed file passed, a wrong engine could pass too. What this
finds is a slip in the Go code, not a mistake in the formula: independent of us are only SHA-256, from hashlib,
and the library's scores.

reference.py is the command. reference/choices.json and its check are in choices.py.
"""

import copy
import hashlib
import json
from array import array
from bisect import bisect_right
from itertools import accumulate
from math import exp

import layers
import tiny

TINY = tiny.FOLDER / "sampled.json"
TEMPERATURE = 0.8
# The library's scores are off by a little from one processor to another. A random number this near a border
# between two tokens could give the other one there. Only the choice of a seed, when the file is written, uses it.
BORDER = 0.00002
LAST_SEED = 100  # far more than should ever be needed: reaching it means something is wrong


def random_number(seed, position):
    """From 0 up to, not including, 1.

    Seed and position go in as 8 bytes each, lowest byte first. The design says the first 8 bytes of the result are
    "read as a whole number" and not from which end: here the first byte is the highest, as SHA-256 writes its
    result. The Go side has to do the same.
    """
    given = seed.to_bytes(8, "little") + position.to_bytes(8, "little")
    return (int.from_bytes(hashlib.sha256(given).digest()[:8], "big") >> 11) / 2**53


def choose(scores, temperature, seed, position):
    """The token, the random number, and how far that number is from the nearest border to another token.

    The distance is in the same units as the random number: shares of the total weight.
    """
    highest = max(scores)
    # array("f") rounds each weight once to 32 bits. The sums are then in 64 bits, as Python's floats are.
    weights = array("f", [exp((score - highest) / temperature) for score in scores])
    # accumulate adds one at a time, token 0 first. Not sum(): since Python 3.12 it makes up for rounding, and
    # would give another total than the engine's loop. The last running sum is the total.
    running = list(accumulate(weights))
    total = running[-1]
    number = random_number(seed, position)
    target = number * total
    token = bisect_right(running, target)  # the first whose running sum is above the target
    # The first token has no other below it and the last none above it: 0 and the total are not borders.
    below = running[token - 1] if token else 0.0
    borders = [border for border in (below, running[token]) if 0 < border < total]
    distance = min((abs(target - border) / total for border in borders), default=1.0)
    return token, number, distance


class NearBorder(Exception):
    """A random number came too near a border: this seed will not do."""


def answer_with_seed(model, prompt, steps, seed, limit=0.0):
    """The answer at TEMPERATURE with this seed. Raises NearBorder for a random number nearer a border than limit.

    The library is asked by layers.answer, the same code that gives tokens.json: one question alone, with its
    cache of earlier tokens. So the only difference from temperature 0 is how a token is picked from the scores.
    """
    numbers, distances = [], []

    def pick(scores, position):
        token, number, distance = choose(scores, TEMPERATURE, seed, position)
        if distance < limit:
            raise NearBorder
        numbers.append(number)
        distances.append(float(f"{distance:.4g}"))
        return token

    tokens, _gaps = layers.answer(model, prompt, steps, pick=pick)
    return {"prompt": prompt, "seed": seed, "answer": tokens, "random": numbers, "distance": distances}


def lowest_seed(model, prompt, steps):
    """The answer with the lowest seed, from 1, with which every token stays BORDER away from a border."""
    for seed in range(1, LAST_SEED + 1):
        try:
            return answer_with_seed(model, prompt, steps, seed, BORDER)
        except NearBorder:
            continue
    raise SystemExit(f"no seed from 1 to {LAST_SEED} keeps every token {BORDER} away from a border: {prompt}")


def answers(model, prompts, steps, seeds):
    """Without seeds, to write a file: looks for them. With the seeds of a file, to compare: takes those.

    A comparison that looked for the lowest seed again would fail an honest run: scores that are off by a little
    can move a distance across BORDER, and the seed with it. So a committed seed that is not the lowest is no
    longer noticed. No verdict on the engine needs the lowest: it is held to the tokens of the seed in the file,
    and those are compared here.
    """
    import torch

    with torch.inference_mode():
        if seeds is None:
            return [lowest_seed(model, prompt, steps) for prompt in prompts]
        return [answer_with_seed(model, p, steps, seed) for p, seed in zip(prompts, seeds, strict=True)]


def produce(model, model_keys, asked, steps, seeds=None):
    """What sampled.json should hold. asked has (text, tokens) of each question."""
    found = answers(model, [prompt for _text, prompt in asked], steps, seeds)
    return document(model_keys, [{"question": text, **a} for (text, _prompt), a in zip(asked, found, strict=True)])


def produce_tiny(seeds=None):
    """What tiny/sampled.json should hold."""
    import torch

    torch.set_num_threads(layers.THREADS)
    return document({"sha256": tiny.SHA256}, answers(tiny.load(), tiny.PROMPTS, tiny.STEPS, seeds))


def tiny_problems(text):
    """What is wrong with the text of tiny/sampled.json; empty when nothing is."""
    return problems(text, {"sha256": tiny.SHA256}, tiny.PROMPTS, tiny.STEPS, tiny.VOCABULARY)


def seeds_of(path):
    return [q["seed"] for q in json.loads(path.read_text())["questions"]]


def nearest(questions):
    """Questions and steps are counted from 1."""
    distance, question, step = min(
        (d, q, s) for q, item in enumerate(questions, 1) for s, d in enumerate(item["distance"], 1)
    )
    return {"distance": distance, "question": question, "step": step}


def document(model_keys, questions):
    """What a sampled.json holds. model_keys names the model, as the head of its tokens.json does."""
    head = {**model_keys, "numbers": "float32", "temperature": TEMPERATURE, "border": BORDER}
    return {**head, "made_on": layers.made_on(), "nearest": nearest(questions), "questions": questions}


def problems(text, model_keys, prompts, steps, vocabulary):
    """What is wrong with the text of a sampled.json; empty when nothing is. Needs no library.

    prompts has the tokens of each question, from the tokens.json beside it.
    """
    try:
        data = json.loads(text)
        if layers.render(data) != text:
            return ["layout differs from what 'write' produces"]
        head = [*model_keys, "numbers", "temperature", "border", "made_on", "nearest", "questions"]
        if list(data) != head or any(data[k] != v for k, v in model_keys.items()):
            return [f"the head must be {', '.join(head)}, with the model of reference.py"]
        if (data["numbers"], data["temperature"], data["border"]) != ("float32", TEMPERATURE, BORDER):
            return [f"needs numbers float32, temperature {TEMPERATURE} and border {BORDER}"]
        questions = data["questions"]
        if [q["prompt"] for q in questions] != prompts:
            return [f"needs the {len(prompts)} questions of tokens.json, in order"]
        found = [wrong for n, q in enumerate(questions, 1) for wrong in question_problems(n, q, steps, vocabulary)]
        if not found and data["nearest"] != nearest(questions):
            found.append("nearest does not match the distances")
        return found
    except (ValueError, KeyError, TypeError, OverflowError) as error:
        return [f"cannot be read as sampled answers: {type(error).__name__}: {error}"]


def question_problems(n, q, steps, vocabulary):
    if type(q["seed"]) is not int or not 1 <= q["seed"] <= LAST_SEED:
        return [f"question {n}: the seed is not a number from 1 to {LAST_SEED}"]
    if any(len(q[key]) != steps for key in ("answer", "random", "distance")):
        return [f"question {n}: needs {steps} answer tokens, random numbers and distances"]
    found = []
    if not all(type(t) is int and 0 <= t < vocabulary for t in q["answer"]):
        found.append(f"question {n}: a token is not a number the model has")
    for step, number in enumerate(q["random"]):
        expected = random_number(q["seed"], len(q["prompt"]) + step)
        if number != expected:
            found.append(f"question {n}, step {step + 1}: random number {number}, seed and position give {expected}")
    if not all(BORDER <= d <= 1 for d in q["distance"]):
        found.append(f"question {n}: a distance is below {BORDER}, above 1 or not a number")
    return found


def first_difference(old, new):
    """What differs first, or None. The distances are left out: they move a little with the library's scores.

    The seeds too: the new answers were made with the committed ones. A changed seed shows in the random numbers.
    """
    if len(old["questions"]) != len(new["questions"]):
        missing = min(len(old["questions"]), len(new["questions"])) + 1
        return f"question {missing} is missing: {len(old['questions'])} committed, {len(new['questions'])} answered now"
    for q, (a, b) in enumerate(zip(old["questions"], new["questions"], strict=True), 1):
        if a["prompt"] != b["prompt"]:
            return f"question {q}: the question's own tokens differ: committed {a['prompt']}, now {b['prompt']}"
        for key, name in (("random", "random number"), ("answer", "token")):
            if len(a[key]) != len(b[key]):
                return f"question {q}: {len(a[key])} committed of {name}, now {len(b[key])}"
            for step, (x, y) in enumerate(zip(a[key], b[key], strict=True), 1):
                if x != y:
                    return f"question {q}, step {step}: committed {name} {x}, now {y}"
    return None


def check_comparison(committed):
    """Stops unless first_difference names each of three planted changes: one that accepts all would look well."""
    last = len(committed["questions"])
    step = len(committed["questions"][-1]["answer"])

    def changed(change):
        moved = copy.deepcopy(committed)
        change(moved["questions"])
        return first_difference(committed, moved) or ""

    def token(questions):
        questions[-1]["answer"][-1] += 1

    def number(questions):
        questions[-1]["random"][-1] /= 2

    planted = [
        (token, f"question {last}, step {step}: committed token"),
        (number, f"question {last}, step {step}: committed random number"),
        (list.pop, f"question {last} is missing"),
    ]
    for change, says in planted:
        if says not in changed(change):
            raise SystemExit(f"BROKEN. The comparison of sampled answers does not say: {says}")


def compare(path, name, new):
    old = json.loads(path.read_text())
    check_comparison(old)
    difference = first_difference(old, new)
    if difference:
        raise SystemExit(f"DIFFERENT. {name}, {difference}\ncommitted on {old['made_on']}, now on {new['made_on']}")
    seeds = [q["seed"] for q in new["questions"]]
    print(f"same    {name}: random numbers and tokens at temperature {TEMPERATURE} match, with the seeds {seeds}")
    print(f"        nearest a border now: {new['nearest']}")
