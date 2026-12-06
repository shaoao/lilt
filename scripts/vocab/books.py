#!/usr/bin/env python3
"""Build the word-book files Lilt ships with.

A word book is one file. That is the whole idea: the learner's shelf is a
folder of JSON files, not a table compiled into the program, so a book can be
added, replaced or removed without touching Go.

The books come from TypeWords (https://typewords.cc, MIT, zyronon/TypeWords),
which publishes one JSON per book at files.typewords.cc. This script picks the
books Lilt wants, trims each entry to what a lesson can actually use, and
writes them into internal/domain/books/ as NN-id.json.

    python3 scripts/vocab/books.py                    # fetch and write all
    python3 scripts/vocab/books.py --only cet4 gre    # a subset
    python3 scripts/vocab/books.py --list             # what is available

The hand-written opening is not fetched: it is read from the dump of the Go
word list (build it with `go test ./internal/domain -run TestZZDump`), so the
one book that existed before this pipeline keeps its own sentences.
"""

import argparse
import json
import os
import re
import sys
import urllib.request

HOST = "https://files.typewords.cc"
MANIFEST = HOST + "/list/word.json"
OUT = os.path.join(os.path.dirname(__file__), "..", "..", "internal", "domain", "books")

# The shelf, in the order it is read. id, name, group, level, subtitle.
# Level is only a coarse shelf marker; within a book the algorithm derives
# the stage from each word's position, so nothing here decides difficulty.
SHELF = [
    ("zhongkaohexin", "中考核心", "升学", 1, "初中三年最该先认识的词"),
    ("gaokao3500", "高考 3500", "升学", 2, "高考阅读与写作的主力词"),
    ("kaoyan", "考研核心", "升学", 5, "考研阅读里反复出现的词"),
    ("cet4", "四级核心", "大学", 3, "四级真题里反复出现的那一批"),
    ("cet6", "六级核心", "大学", 4, "六级与长文阅读的门槛"),
    ("nce-new-1", "新概念一", "经典", 1, "从第一课开始的课本词汇"),
    ("nce-new-2", "新概念二", "经典", 2, "读完能开始写句子的那一本"),
    ("toefl", "托福核心", "留学", 6, "托福听读里的学术词汇"),
    ("ielts", "雅思核心", "留学", 6, "雅思写作与口语的高频词"),
    ("gre", "GRE 核心", "进阶", 6, "填空与阅读里的硬词"),
    ("gmat", "GMAT 核心", "进阶", 6, "商科逻辑题与阅读的词"),
    ("coder", "程序员常用词", "兴趣", 6, "代码里天天见到的英文"),
]

# The opening's file name is fixed: everything else is numbered after it.
INTRO = ("intro", "起步", "起步", 1, "第一晚上的开口课：招呼、日常、身边")

WORD_OK = re.compile(r"^[a-z][a-z'\-]*$")
NOISE = re.compile(r"【[^】]*】")


def get(url, cache=0):
    """Fetch a URL, or a cached copy that is recent enough."""
    key = "/tmp/lilt-books-" + re.sub(r"[^A-Za-z0-9._-]", "_", url.split("/")[-1])
    if cache and os.path.exists(key) and os.path.getsize(key) > 1000:
        with open(key, "rb") as f:
            return f.read()
    req = urllib.request.Request(url, headers={"User-Agent": "lilt/1.0"})
    with urllib.request.urlopen(req, timeout=120) as r:
        data = r.read()
    if cache and len(data) > 1000:
        with open(key, "wb") as f:
            f.write(data)
    return data


def clean_ipa(s):
    s = (s or "").strip().strip("/[]")
    return s if s else ""


def senses(entry):
    """The first two senses of a word, as one line a card can show."""
    out = []
    for t in entry.get("trans") or []:
        cn = NOISE.sub("", (t.get("cn") or "").strip())
        if "人名" in cn or "姓氏" in cn or "地名" in cn:
            continue
        cn = cn.split("；")[0].strip()
        if not cn:
            continue
        # The same sense twice (once with a bracket, once without) reads
        # like a stutter on a card.
        if any(cn.startswith(o) or o.startswith(cn) for o in out):
            continue
        out.append(cn)
        if len(out) == 2:
            break
    line = "；".join(out)
    if len(line) > 40:
        line = line[:40].rsplit("；", 1)[0] or line[:40]
    return line


def pos_of(entry):
    for t in entry.get("trans") or []:
        p = (t.get("pos") or "").strip()
        if p:
            return p
    return ""


def sentence(entry, word):
    """The sentence a gap can be cut into: short, translated, and about the word."""
    best, best_key = None, None
    for s in entry.get("sentences") or []:
        en = (s.get("c") or "").strip()
        zh = (s.get("cn") or "").strip()
        if not en or not zh:
            continue
        toks = en.split()
        if not 3 <= len(toks) <= 12:
            continue
        if not re.search(r"(?<![A-Za-z])" + re.escape(word) + r"(?![A-Za-z])", en, re.I):
            continue
        key = (len(toks), len(zh))
        if best_key is None or key < best_key:
            best, best_key = (en, zh), key
    return best or ("", "")


def trim(entry):
    w = (entry.get("word") or "").strip()
    if not WORD_OK.match(w.lower()) or len(w) < 2:
        return None
    zh = senses(entry)
    if not zh:
        return None
    ipa = clean_ipa(entry.get("phonetic0")) or clean_ipa(entry.get("phonetic1"))
    ex, exzh = sentence(entry, w)
    return {
        "w": w.lower(),
        "ipa": ipa,
        "pos": pos_of(entry),
        "zh": zh,
        "ex": ex,
        "exzh": exzh,
    }


def pull(book_id, patch):
    entry = patch.get(book_id)
    if not entry:
        print("  ! %-14s not on the shelf" % book_id, file=sys.stderr)
        return None
    url = HOST + "/dicts/%s/word/%s" % (entry.get("language", "en"), entry["url"])
    raw = json.loads(get(url, cache=1).decode("utf-8"))
    if isinstance(raw, dict):
        raw = raw.get("words") or []
    name, group, level, sub = next((s[1:] for s in SHELF if s[0] == book_id), (None, None, None, None))
    words, seen = [], set()
    for e in raw:
        if not isinstance(e, dict):
            continue
        t = trim(e)
        if not t or t["w"] in seen:
            continue
        seen.add(t["w"])
        words.append(t)
    return {
        "id": book_id,
        "name": name or entry.get("name") or book_id,
        "group": group or entry.get("category") or "其他",
        "level": level or 3,
        "sub": sub or entry.get("description") or "",
        "source": "typewords.cc/" + entry["url"],
        "words": words,
    }


def write(path, book):
    text = json.dumps(book, ensure_ascii=False, separators=(",", ":"))
    with open(path, "w", encoding="utf-8") as f:
        f.write(text + "\n")
    return len(text)


def intro_book(src):
    with open(src, encoding="utf-8") as f:
        rows = json.load(f)[:120]
    words = []
    for r in rows:
        words.append({
            "w": r["w"].lower(),
            "ipa": r.get("ipa", ""),
            "pos": r.get("pos", ""),
            "zh": r.get("zh", ""),
            "ex": r.get("ex", ""),
            "exzh": r.get("exzh", ""),
        })
    book_id, name, group, level, sub = INTRO
    return {
        "id": book_id, "name": name, "group": group, "level": level, "sub": sub,
        "source": "hand-written", "words": words,
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--only", nargs="*", help="book ids to build")
    ap.add_argument("--manifest", default=MANIFEST)
    # The opening book is hand-written and lives in the repository, so a
    # rebuild is reproducible on a machine that has never seen /tmp.
    here = os.path.dirname(os.path.abspath(__file__))
    ap.add_argument("--intro", default=os.path.join(here, "intro_words.json"))
    ap.add_argument("--list", action="store_true")
    args = ap.parse_args()

    manifest = json.loads(get(args.manifest, cache=1).decode("utf-8"))
    patch = {b.get("enName"): b for b in manifest if isinstance(b, dict)}
    if args.list:
        for b in sorted(manifest, key=lambda x: (x.get("category") or "", -(x.get("length") or 0))):
            print("%-28s %-22s %5d  %s" % (b.get("enName"), b.get("name"), b.get("length") or 0,
                                          b.get("category")))
        return

    os.makedirs(OUT, exist_ok=True)
    for old in os.listdir(OUT):
        if old.endswith(".json"):
            os.remove(os.path.join(OUT, old))

    shelf = [s for s in SHELF if not args.only or s[0] in args.only]
    total = 0
    if args.only is None and os.path.exists(args.intro):
        book = intro_book(args.intro)
        size = write(os.path.join(OUT, "00-intro.json"), book)
        total += size
        print("%-16s %5d words %8.1f KB" % (book["id"], len(book["words"]), size / 1024))

    for i, (book_id, *_rest) in enumerate(shelf, start=1):
        book = pull(book_id, patch)
        if not book:
            continue
        size = write(os.path.join(OUT, "%02d-%s.json" % (i, book_id)), book)
        total += size
        gaps = sum(1 for w in book["words"] if w["ex"])
        print("%-16s %5d words %5d with sentence %8.1f KB" % (
            book["id"], len(book["words"]), gaps, size / 1024))
    print("total %.1f MB in %s" % (total / 1024 / 1024, os.path.normpath(OUT)))


if __name__ == "__main__":
    main()
