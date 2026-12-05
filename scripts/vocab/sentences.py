#!/usr/bin/env python3
"""Attach one real example sentence to each word in vocab.json.

The dictionary (ECDICT) gives a headword, a pronunciation and a meaning, but
no sentence. A sentence is what the harder exercises are made of — filling a
gap and putting a sentence back in order both need one — so the vocabulary
without them can only ever ask "what does this mean".

Sentences come from the English–Chinese pairs on Tatoeba, mirrored by
manythings.org (CC-BY 2.0 FR). The pair set is small and gentle: short
sentences, everyday language, a human translation for each. Exactly one
sentence is kept per word, and the pick is deterministic, so rebuilding the
file does not reshuffle a learner's exercises.

    python3 scripts/vocab/sentences.py /tmp/cmn.txt internal/domain/vocab.json

Attribution for the sentences is kept in the README and in LICENSE; this
script does not add per-sentence credits to the data because the app never
shows a sentence on its own, only as an exercise built from one.
"""

import json
import re
import sys

try:
    # Tatoeba's Chinese side is partly traditional; the app is written in
    # simplified. Without the converter the sentences are still usable, so a
    # missing package is not worth failing the build over.
    from opencc import OpenCC

    _t2s = OpenCC("t2s")
except Exception:  # pragma: no cover - depends on the machine
    _t2s = None


def simplify(text):
    return _t2s.convert(text) if _t2s else text

# A sentence has to be short enough to hold in the head while building it,
# and long enough that word order means something.
MIN_TOKENS = 4
MAX_TOKENS = 8
# Chinese side: a translation, not a paragraph.
MAX_ZH = 24

WORD = re.compile(r"^[a-z]{2,12}$")
TOKEN = re.compile(r"[A-Za-z']+")


def tokens(line):
    return TOKEN.findall(line)


def clean_en(line):
    line = line.strip()
    if not line or line[-1] not in ".!?":
        return ""
    # Straight ASCII only: curly quotes and dashes read badly in a monospaced
    # exercise, and a sentence is shown as a row of chips.
    for bad in "\u2018\u2019\u201c\u201d\u2014\u2013\u2026":
        if bad in line:
            return ""
    if not line[0].isupper():
        return ""
    return line


def clean_zh(line):
    line = simplify(line.strip())
    if not line or len(line) > MAX_ZH:
        return ""
    if re.search(r"[A-Za-z]", line):
        return ""
    # A translation reads as a sentence, so it gets a sentence's ending.
    if line[-1] not in "。！？…":
        return ""
    return line


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    pairs_path, vocab_path = sys.argv[1], sys.argv[2]

    data = json.load(open(vocab_path, encoding="utf-8"))
    words = data["words"]
    known = {w["en"] for w in words}

    # word -> (score, sentence, translation)
    best = {}
    with open(pairs_path, encoding="utf-8") as f:
        for line in f:
            parts = line.rstrip("\n").split("\t")
            if len(parts) < 2:
                continue
            en, zh = clean_en(parts[0]), clean_zh(parts[1])
            if not en or not zh:
                continue
            toks = tokens(en)
            if not MIN_TOKENS <= len(toks) <= MAX_TOKENS:
                continue
            seen = set()
            for t in toks:
                low = t.lower()
                if low in known:
                    seen.add(low)
            # A sentence about one word is the ideal; two is still usable,
            # because a list of eleven thousand words means almost every
            # short sentence holds two of them. Four would be a reading
            # test rather than a gap to fill.
            if not 1 <= len(seen) <= 3:
                continue
            # Tatoeba is thick with "Tom did it" lines; they are fine
            # sentences but a course made of them reads like one family's
            # diary, so a named opener loses the tie.
            named = 1 if toks[0] in ("Tom", "Mary") else 0
            score = (len(seen) - 1, named, len(toks), len(zh), en)
            for word in seen:
                if toks.count(word) > 1 and word != "i":
                    continue
                if word not in best or score < best[word][0]:
                    best[word] = (score, en, zh)

    attached = 0
    for w in words:
        # Rebuilding starts from nothing: a word whose sentence no longer
        # qualifies must lose the one it had, or the file would keep the
        # loosest pick it ever made.
        w.pop("ex", None)
        w.pop("exzh", None)
        pick = best.get(w["en"])
        if not pick:
            continue
        w["ex"] = pick[1]
        w["exzh"] = pick[2]
        attached += 1

    # The source still leads the file, so the about line keeps working.
    data["sentences"] = (
        "Tatoeba English–Chinese pairs (CC-BY 2.0 FR), via manythings.org"
    )
    with open(vocab_path, "w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, separators=(",", ":"))
        f.write("\n")

    print(f"{attached} of {len(words)} words now carry a sentence")


if __name__ == "__main__":
    main()
