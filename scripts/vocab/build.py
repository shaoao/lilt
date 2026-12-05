#!/usr/bin/env python3
"""Builds Lilt's vocabulary from ECDICT.

ECDICT (https://github.com/skywind3000/ECDICT, MIT) is a 770,000-entry
English-Chinese dictionary with a phonetics column, a Chinese translation, an
exam tag list and two frequency ranks (BNC and COCA). It is the only input
this script reads, and the only output it writes is
internal/domain/vocab.json, which the app embeds.

    python3 scripts/vocab/build.py /path/to/ecdict.csv

The selection is the exam core, ordered by how often the word is actually
used: a learner should meet "water" long before "waterproof". Words are
banded by the first exam that expects them (中考 → 高考 → 四级 → 六级 → 考研),
which is the one piece of curriculum advice a Chinese learner already knows
how to read.
"""

import csv
import json
import re
import sys

# How many words the course is built on. The path takes five words a lesson,
# so this is roughly one lesson a screen of scroll.
TARGET = 2400

# The exam a word first belongs to, hardest last. The order is the order a
# learner meets them, so a word tagged "zk gk" is a 中考 word.
BANDS = [
    ("zk", 1, "中考"),
    ("gk", 2, "高考"),
    ("cet4", 3, "四级"),
    ("cet6", 4, "六级"),
    ("ky", 5, "考研"),
    ("toefl", 6, "托福"),
    ("ielts", 6, "雅思"),
    ("gre", 6, "GRE"),
]

WORD_RE = re.compile(r"^[a-z]{2,12}$")

# ECDICT writes phonetics in an ASCII transcription. These are the four
# substitutions that turn it into something an IPA reader recognises.
IPA_MAP = {
    "'": "ˈ",
    ",": "ˌ",
    ".": "ˌ",
    ":": "ː",
    "ә": "ə",
}

# A phonetic with anything outside this set is not a transcription this app
# can show, so the word is dropped rather than printed wrong.
IPA_OK = set("abcdefghijklmnopqrstuvwxyzˈˌːəɪʊɒæʌθðʃʒŋɑɔɜɚɝɹɾʔ-' ")

# Closed-class words carry grammar, not meaning: "the" glossed as "那" makes a
# multiple-choice question with no right answer. A learner meets them in
# sentences, which is what the hand-written opening lessons are for.
GRAMMAR = set("""
the a an of to in on at by for with from into onto about above after again
against all am among and any are as at be because been before being below
between both but by can could did do does doing down during each few for
from further had has have having he her here hers herself him himself his how
i if in into is it its itself just me more most my myself no nor not now of
off on once only or other our ours ourselves out over own same she should so
some such than that the their theirs them themselves then there these they
this those through to too under until up very was we were what when where
which while who whom why will with would you your yours yourself
""".split())

POS_MAP = {
    "n": "n.",
    "v": "v.",
    "vt": "v.",
    "vi": "v.",
    "a": "adj.",
    "adj": "adj.",
    "ad": "adv.",
    "adv": "adv.",
    "prep": "prep.",
    "pron": "pron.",
    "conj": "conj.",
    "num": "num.",
    "art": "art.",
    "int": "int.",
    "interj": "int.",
}


# ECDICT transcribes the diphthongs of an older phonetic system as letter
# pairs. These are the pairs, longest first, so "ei" becomes the "eɪ" an IPA
# reader expects instead of two vowels that were never said.
DIPHTHONGS = [
    ("iə", "ɪə"),
    ("uə", "ʊə"),
    ("ɔi", "ɔɪ"),
    ("ei", "eɪ"),
    ("ai", "aɪ"),
    ("au", "aʊ"),
    ("əu", "oʊ"),
    ("ou", "oʊ"),
]


def ipa(raw):
    out = []
    for ch in raw.strip():
        out.append(IPA_MAP.get(ch, ch))
    text = "".join(out).strip()
    for pair, sound in DIPHTHONGS:
        text = text.replace(pair, sound)
    # One word has one primary stress; a second mark is ECDICT's habit of
    # marking both halves of a compound, which reads as two words.
    if text.count("ˈ") > 1:
        head, sep, tail = text.partition("ˈ")
        text = head + sep + tail.replace("ˈ", "ˌ")
    return text


def meaning(raw):
    """The shortest honest gloss: the first sense, without its part of
    speech, trimmed to something that fits in an answer button."""
    # ECDICT escapes its line breaks as the two characters backslash-n.
    raw = raw.replace("\\n", "\n")
    first = ""
    for line in raw.split("\n"):
        line = line.strip()
        if not line or line.startswith("["):
            continue
        first = line
        break
    if not first:
        return "", ""
    pos = ""
    m = re.match(r"^([a-z]+)\.\s*(.*)$", first)
    if m:
        pos = POS_MAP.get(m.group(1), "")
        first = m.group(2)
    # Senses are separated by any of the comma forms ECDICT uses.
    parts = [p.strip() for p in re.split(r"[，,；;、]", first) if p.strip()]
    if not parts:
        return "", ""
    gloss = parts[0]
    # "给...浇水" reads badly in a button; "给…浇水" reads fine.
    gloss = gloss.replace("...", "…")
    if len(gloss) > 12:
        gloss = gloss[:12]
    # A half-open bracket means the sense was cut off mid-thought.
    if gloss.count("(") != gloss.count(")") or gloss.count("（") != gloss.count("）"):
        return "", ""
    if not gloss or gloss[0] in "(（[【":
        return "", ""
    return gloss, pos


def band(tags):
    for tag, level, _ in BANDS:
        if tag in tags:
            return level
    return 6


def main(path):
    rows = []
    with open(path, newline="", encoding="utf-8") as fh:
        for row in csv.DictReader(fh):
            word = row["word"]
            if not WORD_RE.match(word):
                continue
            if not row["phonetic"] or not row["translation"]:
                continue
            if word in GRAMMAR:
                continue
            tags = set((row.get("tag") or "").split())
            if not tags & {t for t, _, _ in BANDS}:
                continue
            # A word with no frequency at all has never been counted in real
            # text, which means a learner will never meet it either.
            ranks = [int(row[k]) for k in ("bnc", "frq") if row.get(k) and int(row[k]) > 0]
            if not ranks:
                continue
            sound = ipa(row["phonetic"])
            if not sound or set(sound) - IPA_OK:
                continue
            gloss = meaning(row["translation"])
            if not gloss:
                continue
            text, pos = gloss
            rows.append({
                "en": word,
                "ipa": sound,
                "zh": text,
                "pos": pos,
                "lv": band(tags),
                "rank": min(ranks),
            })

    rows.sort(key=lambda r: (r["rank"], r["en"]))

    # One gloss per meaning per level: two words with the same Chinese label
    # make a multiple-choice question with two right answers.
    seen = set()
    words = []
    for r in rows:
        key = (r["zh"], r["lv"])
        if key in seen:
            continue
        seen.add(key)
        words.append({k: r[k] for k in ("en", "ipa", "zh", "pos", "lv", "rank")})
        if len(words) >= TARGET:
            break

    # Easiest band first, and inside a band the words people actually use
    # soonest first: that is the order the path walks.
    words.sort(key=lambda w: (w["lv"], w["rank"], w["en"]))
    for w in words:
        del w["rank"]
    out = {
        "source": "ECDICT (MIT) — https://github.com/skywind3000/ECDICT",
        "words": words,
    }
    with open("internal/domain/vocab.json", "w", encoding="utf-8") as fh:
        json.dump(out, fh, ensure_ascii=False, separators=(",", ":"))

    per = {}
    for w in words:
        per[w["lv"]] = per.get(w["lv"], 0) + 1
    print(f"{len(words)} words", {k: per[k] for k in sorted(per)})


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: build.py <ecdict.csv>")
    main(sys.argv[1])
