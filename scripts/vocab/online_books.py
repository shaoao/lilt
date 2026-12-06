#!/usr/bin/env python3
"""Build the online shelf: every TypeWords book, as files in books/online/.

The app carries thirteen books; this folder is the rest of the site. It is not
compiled into the binary — the app reads index.json and one book's file from a
CDN over the same repository — so the folder can grow without making the
download bigger.

    python3 scripts/vocab/online_books.py              # fetch all, write index
    python3 scripts/vocab/online_books.py --only cet4  # one book, then index
    python3 scripts/vocab/online_books.py --index      # rebuild the index only

Books are written into books/online/<category>/<file>.json with the same fields
the built-in files use, so the app's loader reads both without a second path.
Add a book to the folder, run this, push, and it appears in the online shelf.

Source: TypeWords (https://typewords.cc, MIT, zyronon/TypeWords).
"""

import argparse
import json
import os
import re
import threading
import time
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor, as_completed

ROOT = os.path.join(os.path.dirname(__file__), "..", "..", "books", "online")
MANIFEST = "https://files.typewords.cc/list/word.json"
BASE = "https://files.typewords.cc/dicts/en/word/"

CAT_SLUG = {1: "cn-exam", 2: "intl-exam", 3: "teen", 4: "teen", 5: "code"}
LABEL = {1: "入门", 2: "初级", 3: "中级", 4: "中高级", 5: "高级"}


def level_of(meta):
    name = meta.get("name", "")
    cat = meta.get("category", "")
    if cat == "青少年英语":
        if re.search(r"小学|入门|幼儿|启蒙|预备", name):
            return 1
        if re.search(r"初中|中考", name):
            return 2
        return 3
    if cat == "中国考试":
        if "中考" in name:
            return 2
        if re.search(r"高考", name):
            return 3
        if re.search(r"CET-4|四级|专升本", name):
            return 3
        if re.search(r"CET-6|六级|考研|专四", name):
            return 4
        if "专八" in name:
            return 5
        return 3
    if cat == "国际考试":
        if re.search(r"GRE|GMAT", name):
            return 5
        if re.search(r"IELTS|TOEFL|SAT|PTE|TOEIC|BEC|CEFR", name):
            return 4
        return 3
    if cat == "代码练习":
        return 4
    return 3


def short(s, n=60):
    s = s.strip()
    if len(s) > n:
        s = s[:n].rstrip("；;，,。 ") + "…"
    return s


def clean_zh(raw):
    parts = []
    for t in (raw.get("trans") or []):
        cn = (t.get("cn") or "").strip()
        if not cn:
            continue
        pos = (t.get("pos") or "").strip()
        senses = [x for x in re.split(r"[；;]", cn) if x.strip()][:2]
        seg = "；".join(x.strip() for x in senses)
        parts.append((pos + " " + seg).strip() if pos else seg)
        if len(parts) >= 2:
            break
    if not parts:
        for s in (raw.get("synos") or []):
            cn = (s.get("cn") or "").strip()
            if cn:
                pos = (s.get("pos") or "").strip()
                parts.append((pos + " " + cn).strip() if pos else cn)
                break
    return short("；".join(parts))


def clean_pos(raw):
    for t in (raw.get("trans") or []):
        if (t.get("pos") or "").strip():
            return t["pos"].strip()
    for s in (raw.get("synos") or []):
        if (s.get("pos") or "").strip():
            return s["pos"].strip()
    return ""


def convert(meta, raw):
    words = []
    for w in raw:
        en = (w.get("word") or "").strip()
        zh = clean_zh(w)
        if not en or not zh:
            continue
        ex, exzh = "", ""
        for s in (w.get("sentences") or []):
            c = (s.get("c") or "").strip()
            if c:
                ex, exzh = c, (s.get("cn") or "").strip()
                break
        words.append({
            "w": en,
            "ipa": (w.get("phonetic0") or w.get("phonetic1") or "").strip(),
            "pos": clean_pos(w),
            "zh": zh,
            "ex": ex,
            "exzh": exzh,
        })
    lvl = level_of(meta)
    desc = (meta.get("description") or "").strip()
    cat = meta.get("category") or ""
    tags = meta.get("tags") or []
    sub = " · ".join(x for x in [desc, cat, "、".join(tags)] if x)
    return {
        "id": "tw-" + meta["enName"],
        "name": meta["name"],
        "group": "我的",
        "sub": sub,
        "source": "TypeWords · typewords.cc",
        "level": lvl,
        "words": words,
    }


lock = threading.Lock()
done = 0


def fetch(meta):
    raw_url = BASE + urllib.parse.quote(meta["url"])
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
    last = None
    for attempt in range(3):
        try:
            req = urllib.request.Request(raw_url, headers={"User-Agent": "lilt-book-sync/1.0"})
            with opener.open(req, timeout=90) as r:
                raw = json.loads(r.read())
            doc = convert(meta, raw)
            if not doc["words"]:
                raise ValueError("no words after conversion")
            slug = CAT_SLUG.get(meta.get("categoryId"), "other")
            folder = os.path.join(ROOT, slug)
            os.makedirs(folder, exist_ok=True)
            path = os.path.join(folder, meta["enName"] + ".json")
            body = json.dumps(doc, ensure_ascii=False, separators=(",", ":"))
            tmp = path + ".tmp"
            with open(tmp, "w", encoding="utf-8") as f:
                f.write(body)
            os.replace(tmp, path)
            return meta, True
        except Exception as e:
            last = e
            time.sleep(1.5 * (attempt + 1))
    print("FAIL", meta["name"], last, flush=True)
    return meta, False


def build_index():
    by_file = {}
    for m in manifest():
        by_file[m["enName"] + ".json"] = m
    books, words_total, bytes_total = [], 0, 0
    for dirpath, _, files in os.walk(ROOT):
        for name in sorted(files):
            if not name.endswith(".json") or name == "index.json":
                continue
            meta = by_file.get(name)
            if not meta:
                print("no metadata for", name)
                continue
            path = os.path.join(dirpath, name)
            with open(path, encoding="utf-8") as f:
                doc = json.load(f)
            n = len(doc.get("words") or [])
            lvl = level_of(meta)
            books.append({
                "id": "tw-" + meta["enName"],
                "name": meta["name"],
                "desc": (meta.get("description") or "").strip(),
                "category": meta.get("category") or "",
                "tags": meta.get("tags") or [],
                "difficulty": LABEL.get(lvl, "中级"),
                "level": lvl,
                "words": n,
                "bytes": os.path.getsize(path),
                "path": os.path.relpath(path, ROOT),
                "updated": (meta.get("updatedAt") or "")[:10],
            })
            words_total += n
            bytes_total += os.path.getsize(path)
    books.sort(key=lambda b: (b["category"], -b["words"]))
    index = {
        "version": 1,
        "updated": time.strftime("%Y-%m-%d"),
        "total": len(books),
        "words": words_total,
        "bytes": bytes_total,
        "books": books,
    }
    os.makedirs(ROOT, exist_ok=True)
    with open(os.path.join(ROOT, "index.json"), "w", encoding="utf-8") as f:
        json.dump(index, f, ensure_ascii=False, separators=(",", ":"))
    print(f"index: {len(books)} books, {words_total} words, {bytes_total/1048576:.1f} MB")


_cache = None


def manifest():
    global _cache
    if _cache is None:
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with opener.open(MANIFEST, timeout=60) as r:
            metas = json.load(r)
        _cache = [m for m in metas if m.get("type") in ("word", "special_word") and not m.get("hidden")]
    return _cache


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--only", nargs="*", help="book file names, without .json")
    ap.add_argument("--index", action="store_true", help="rebuild index.json only")
    args = ap.parse_args()

    if not args.index:
        metas = manifest()
        if args.only:
            want = set(args.only)
            metas = [m for m in metas if m["enName"] in want]
        with ThreadPoolExecutor(max_workers=8) as ex:
            futures = {ex.submit(fetch, m): m for m in metas}
            for fut in as_completed(futures):
                fut.result()
                with lock:
                    global done
                    done += 1
                    print(f"[{done}/{len(metas)}]", flush=True)
    build_index()


if __name__ == "__main__":
    main()
