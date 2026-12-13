#!/usr/bin/env python3
"""Compare OpenBar and DegenView per-script value checksums.

Both sides run the same 1000-bar synthetic price series (fixed-seed LCG) and
the same FNV-1a checksum over plotted values. A matching hash means the two
engines plotted identical values on every bar; a mismatch is a compatibility
bug worth reducing.

Inputs:
  degenview_report.txt  captured stderr from
      PINE_CORPUS_REPORT=1 cargo test --release corpus_matches_expectations -- --nocapture
  openbar_hashes.json   from go run ./cmd/pinecorpus -json
"""
import json
import re
import sys


def parse_degenview(path):
    # Lines look like: "oly9BAzw   ok             warnings=0  plots=2/1998 values=0123abcdef ..."
    rows = {}
    pat = re.compile(r"^(\S+)\s+(ok|compile-error|runtime-error)\s+warnings=(\d+)\s+(.*)$")
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            m = pat.match(line)
            if not m:
                continue
            slug, status, warnings, rest = m.groups()
            h = re.search(r"values=([0-9a-f]+)", rest)
            rows[slug] = {
                "status": status,
                "hash": h.group(1) if h else None,
                "warnings": int(warnings),
            }
    return rows


def parse_openbar(path):
    with open(path, encoding="utf-8") as f:
        data = json.load(f)
    return {
        r["slug"]: {
            "status": r["status"],
            "hash": r.get("hash"),
            "warnings": r.get("warnings", 0),
            "error": r.get("error", ""),
        }
        for r in data
    }


def main():
    if len(sys.argv) != 3:
        print(__doc__)
        sys.exit(2)
    dv = parse_degenview(sys.argv[1])
    ob = parse_openbar(sys.argv[2])
    slugs = sorted(set(dv) | set(ob))
    same, diff, missing = [], [], []
    for s in slugs:
        d, o = dv.get(s), ob.get(s)
        if not d or not o:
            missing.append((s, d, o))
            continue
        if d["status"] == "ok" and o["status"] == "ok" and d["hash"] and o["hash"]:
            (same if d["hash"] == o["hash"] else diff).append((s, d, o))
        else:
            # Status differs: report separately, not as a numeric mismatch.
            diff.append((s, d, o))

    print(f"scripts: {len(slugs)}  identical values: {len(same)}  differ: {len(diff)}  missing: {len(missing)}")
    print("\n=== identical (hash matches) ===")
    for s, d, o in same:
        print(f"  {s:<12} {d['hash']}")
    print("\n=== differ ===")
    for s, d, o in diff:
        ds, os_ = (d or {}), (o or {})
        dh, oh = ds.get("hash"), os_.get("hash")
        dst, ost = ds.get("status", "-"), os_.get("status", "-")
        flag = "STATUS" if dst != ost else ("HASH" if dh != oh else "?")
        print(f"  {s:<12} {flag:<6} dv={dst}/{dh or '-'}  ob={ost}/{oh or '-'}"
              f"  ob_err={os_.get('error', '')[:60]}")
    if missing:
        print("\n=== missing on one side ===")
        for s, d, o in missing:
            print(f"  {s:<12} dv={'yes' if d else 'no'} ob={'yes' if o else 'no'}")


if __name__ == "__main__":
    main()
