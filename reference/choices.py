"""reference/choices.json: single choices of a token, for the Go side to get right, and the check of that table.

Each case has some scores, a temperature, a seed and a position, and what the formula in sampled.py gives for them:
the random number, the token and the distance to the nearest border. "catches" names slips in the formula that would
give another token for this case. Every slip is written out below, so the table cannot say it
catches what it does not. Without that a wrong Choose could pass the known answers.

The scores are exact as 32-bit numbers. Some cases sit on a border on purpose: they need the sums to be done
exactly as the design says.
"""

import hashlib
import json
from array import array
from math import exp

import layers
import sampled

PATH = layers.ROOT / "reference" / "choices.json"


def wrong(slip, scores, temperature, seed, position):
    """The token that the formula with this one slip gives."""
    first, second = (position, seed) if slip == "seed and position swapped" else (seed, position)
    end = "big" if slip == "seed and position highest byte first" else "little"
    given = first.to_bytes(8, end) + second.to_bytes(8, end)
    end = "little" if slip == "result lowest byte first" else "big"
    number = (int.from_bytes(hashlib.sha256(given).digest()[:8], end) >> 11) / 2**53

    highest = max(scores)
    weights = [exp((score - highest) / temperature) for score in scores]
    if slip != "weights not rounded to 32 bits":
        weights = array("f", weights)
    order = list(range(len(weights)))
    if slip == "running sum and total from the last token on":
        order.reverse()
    added = order
    if slip == "total from the last token on":
        added = order[::-1]
    if slip == "last weight left out of the total":
        added = order[:-1]
    total = 0.0
    for token in added:
        total += weights[token]
    running = 0.0
    for token in order:
        running += weights[token]
        if running > number * total or (slip == ">= instead of >" and running >= number * total):
            return token
    return None  # this slip has no token at all, which is also not the right one


SLIPS = [
    ">= instead of >",
    "total from the last token on",
    "running sum and total from the last token on",
    "last weight left out of the total",
    "weights not rounded to 32 bits",
    "seed and position swapped",
    "seed and position highest byte first",
    "result lowest byte first",
]


def problems(text):
    """What is wrong with the text of choices.json; empty when nothing is."""
    try:
        data = json.loads(text)
        if render(data) != text:
            return ["layout differs: one case on a line"]
        found, distances, caught = [], [], set()
        for case in data["cases"]:
            found += case_problems(case)
            distances += distance_problems(case)
            caught.update(case["catches"])
        found += distances  # after the tokens: check_form shows only the first few
        found += [f"no case catches: {slip}" for slip in SLIPS if slip not in caught]
        return found
    except (ValueError, KeyError, TypeError, OverflowError, IndexError) as error:
        return [f"cannot be read as choices: {type(error).__name__}: {error}"]


def case_problems(case):
    name, scores = case["name"], case["scores"]
    if list(array("f", scores)) != scores:
        return [f"{name}: a score is not exact as a 32-bit number"]
    asked = (scores, case["temperature"], case["seed"], case["position"])
    token, number, _distance = sampled.choose(*asked)
    found = []
    if (case["random"], case["token"]) != (number, token):
        said = f"says random number {case['random']} and token {case['token']}"
        found.append(f"{name}: {said}, the formula gives {number} and {token}")
    for slip in case["catches"]:
        if slip not in SLIPS:
            found.append(f"{name}: there is no slip called {slip}")
        elif wrong(slip, *asked) == case["token"]:
            found.append(f"{name}: with '{slip}' the token is still {case['token']}")
    return found


def distance_problems(case):
    _token, _number, distance = sampled.choose(case["scores"], case["temperature"], case["seed"], case["position"])
    if case["distance"] == distance:
        return []
    return [f"{case['name']}: says distance {case['distance']}, the formula gives {distance}"]


def render(data):
    rows = ",\n".join("    " + json.dumps(case) for case in data["cases"])
    return "\n".join(["{", '  "cases": [', rows, "  ]", "}"]) + "\n"
