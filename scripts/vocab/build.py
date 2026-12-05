#!/usr/bin/env python3
"""Builds Lilt's vocabulary from ECDICT.

ECDICT (https://github.com/skywind3000/ECDICT, MIT) is a 770,000-entry
English-Chinese dictionary with a phonetics column, a Chinese translation, an
exam tag list and two frequency ranks (BNC and COCA). It is the only input
this script reads, and the only output it writes is
internal/domain/vocab.json, which the app embeds.

    python3 scripts/vocab/build.py /path/to/ecdict.csv

The selection is the exam core, ordered by how often the word is actually
used: a learner should meet "water" long before "waterproof". Every word
keeps the list of word books it belongs to, because a Chinese learner does
not study "the dictionary" — they study 中考, 四级, 考研. One word can sit in
several lists at once (a 四级 word is nearly always a 高考 word too), and the
app decides what belongs where from these memberships rather than from four
hand-sorted piles.

Each book is deduplicated on its own: inside one list, no two words may share
a Chinese gloss, or a multiple-choice question would have two right answers.
A word dropped from 四级 for that reason can still be the 六级 word for the
same meaning, which is why the dedupe runs per book and not once overall.
"""

import csv
import json
import re
import sys

# A ceiling, not a target: every tagged word that survives the filters is
# kept, and this only exists so a future ECDICT release cannot silently grow
# the binary by megabytes.
CEILING = 14000

# The exam bands, easiest first. The number is the level a word inherits from
# the first band that expects it: it decides which other words a multiple
# choice can offer as wrong answers, so it only has to be roughly right.
BANDS = [
    ("zk", 1),
    ("gk", 2),
    ("cet4", 3),
    ("cet6", 4),
    ("ky", 5),
    ("toefl", 6),
    ("ielts", 6),
    ("gre", 6),
]

# The word books, in the order the app lists them: the school path, then the
# exams a learner takes after it.
BOOKS = ["zk", "gk", "cet4", "cet6", "ky", "toefl", "ielts", "gre"]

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
    for tag, level in BANDS:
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
            tags = set((row.get("tag") or "").split()) & set(BOOKS)
            if not tags:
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
                "books": tags,
            })

    rows.sort(key=lambda r: (r["rank"], r["en"]))

    # Per book, keep the first word for each meaning: the most frequent one,
    # because rows are already in frequency order. Whatever a word loses is
    # lost for that book alone, so the same meaning can still appear in a
    # harder list under a different word.
    members = {}
    for book in BOOKS:
        seen = set()
        for r in rows:
            if book not in r["books"]:
                continue
            if r["zh"] in seen:
                r["books"].discard(book)
                continue
            seen.add(r["zh"])
            members.setdefault(book, 0)
            members[book] += 1

    words = []
    for r in rows:
        if not r["books"]:
            continue
        words.append({
            "en": r["en"],
            "ipa": r["ipa"],
            "zh": r["zh"],
            "pos": r["pos"],
            "lv": r["lv"],
            "rank": r["rank"],
            "books": [b for b in BOOKS if b in r["books"]],
        })
        if len(words) >= CEILING:
            break

    out = {
        "source": "ECDICT (MIT) — https://github.com/skywind3000/ECDICT",
        "books": BOOKS,
        "words": words,
    }
    with open("internal/domain/vocab.json", "w", encoding="utf-8") as fh:
        json.dump(out, fh, ensure_ascii=False, separators=(",", ":"))

    print(f"{len(words)} words")
    counts = {}
    for w in words:
        for b in w["books"]:
            counts[b] = counts.get(b, 0) + 1
    print({b: counts.get(b, 0) for b in BOOKS})


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit("usage: build.py <ecdict.csv>")
    main(sys.argv[1])
