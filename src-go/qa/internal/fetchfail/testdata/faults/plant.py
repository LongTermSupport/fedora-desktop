"""Plant each fault of faults.json in the download judge, one at a time, and say which the tests miss.

Usage: python3 -I plant.py <new folder for the overlays> [match]

A fault is a name, a passage of the package and what stands there instead. Each goes in through an
overlay, so the tree is never written. "match" runs no test: it says which passage does not stand
exactly once. The tests are run once with nothing planted, and must pass. Two faults are tried at a time,
and the run stops when the 5-minute load passes 28. Only this package's tests are run, not those of
cmd/qa-download-fail, which run the real curl.
Exit 0: every fault failed a test, or made the judge call itself without end. Exit 1: anything else; each fault not caught is named with its reason.
"""

import collections
import concurrent.futures
import json
import os
import pathlib
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
PACKAGE = HERE.parents[1]
QA = PACKAGE.parents[1]
MOST_LOAD = 28


def sources():
    return {
        path.name: path.read_text(encoding="utf-8")
        for path in PACKAGE.glob("*.go")
        if not path.name.endswith("_test.go") and path.is_file()
    }


def places(texts, passage):
    return sum(text.count(passage) for text in texts.values())


def judge(texts, out, number, fault):
    what, old, new = fault
    if places(texts, old) != 1 or old == new:
        return what, f"stands {places(texts, old)} times"
    name = next(name for name, text in texts.items() if old in text)
    planted = out / f"{number}.go"
    planted.write_text(texts[name].replace(old, new), encoding="utf-8")
    overlay = out / f"{number}.json"
    overlay.write_text(json.dumps({"Replace": {str(PACKAGE / name): str(planted)}}), encoding="utf-8")
    verdict = tested(overlay)
    return what, "MISSED" if verdict == "passed" else verdict


def tested(overlay, limit=300):
    """Run the package's tests over an overlay, and say how they ended."""
    try:
        done = subprocess.run(
            ["go", "test", "-count=1", "-vet=off", "-overlay", str(overlay), "./internal/fetchfail/"],
            cwd=QA,
            capture_output=True,
            text=True,
            timeout=limit,
            check=False,
        )
    except subprocess.TimeoutExpired:
        return "no answer in time"
    if done.returncode == 0:
        return "passed"
    if "[build failed]" in done.stdout + done.stderr:
        return "no build"
    # A judge that calls itself without end is stopped by Go before a test can say it failed.
    if "--- FAIL: " in done.stdout or "goroutine stack exceeds" in done.stdout + done.stderr:
        return "caught"
    return "ended without a failed test"


def main():
    if len(sys.argv) not in (2, 3) or sys.argv[2:] not in ([], ["match"]):
        sys.exit(__doc__)
    faults = json.loads((HERE / "faults.json").read_text(encoding="utf-8"))
    texts = sources()
    if sys.argv[2:]:
        lost = [what for what, old, new in faults if places(texts, old) != 1 or old == new]
        for what in lost:
            print("no one place:", what)
        print(len(faults), "faults,", len(lost), "without one place")
        sys.exit(1 if lost else 0)
    out = pathlib.Path(sys.argv[1]).resolve()
    out.mkdir()
    unplanted = out / "unplanted.json"
    unplanted.write_text('{"Replace": {}}', encoding="utf-8")
    verdict = tested(unplanted)
    if verdict != "passed":
        sys.exit(f"the package's tests do not pass before any fault is planted: {verdict}")
    seen = collections.Counter()
    with concurrent.futures.ThreadPoolExecutor(2) as pool:
        waiting = [pool.submit(judge, texts, out, n, fault) for n, fault in enumerate(faults, 1)]
        for done in waiting:
            what, verdict = done.result()
            seen[verdict] += 1
            if verdict != "caught":
                print(f"{verdict}: {what}", flush=True)
            if os.getloadavg()[1] > MOST_LOAD:
                pool.shutdown(wait=False, cancel_futures=True)
                sys.exit(f"stopped for the load after {sum(seen.values())} of {len(faults)} faults: {dict(seen)}")
    print(len(faults), "faults:", dict(seen))
    sys.exit(0 if seen["caught"] == len(faults) else 1)


if __name__ == "__main__":
    main()
