#!/usr/bin/env python3
"""Reads tasks.md, which is the only source of the work. Standard library only.

  tasks.py check                 every rule for the list, and what the lists of requirements miss
  tasks.py waves                 the waves with their lanes
  tasks.py next [--max 8]        JSON for the workflow p2p-build: the lanes that can start now
  tasks.py show T001 [T002]      the full text of tasks
  tasks.py tick T001 [T002]      marks finished tasks. Only the main session does this
"""
import json, os, re, sys
HERE = os.path.dirname(os.path.abspath(__file__)); FEATURE = os.path.dirname(HERE)
LIST = os.environ.get("P2P_TASKS", os.path.join(FEATURE, "tasks.md"))
LINE = re.compile(r"^- \[([ xX])\] (T\d{3})( \[P\])?( \[US[1-6]\])? (.+)$")
FIELDS = ("Lane", "After", "Files", "Covers", "Read", "Proof", "Kind")
KINDS = ("build", "exclusive", "long", "person")

def load():
    tasks, phase, cur = [], "", None
    for i, l in enumerate(open(LIST, encoding="utf-8").read().split("\n"), 1):
        if l.startswith("## "): phase, cur = l[3:], None
        m = LINE.match(l)
        if m:
            cur = {"id": m[2], "done": m[1] != " ", "p": bool(m[3]), "story": (m[4] or "").strip(" []"), "title": m[5], "phase": phase, "line": i, "Kind": "build"}
            tasks.append(cur); continue
        if re.match(r"^\s*- \[.\]", l): sys.exit(f"line {i}: a task has a wrong form: {l[:90]}")
        m = re.match(r"^  - (\w+): (.+)$", l)
        if cur and m and m[1] in FIELDS: cur[m[1]] = m[2]
        elif cur and l.strip() and not l.startswith("  "): cur = None
    for t in tasks:
        t["after"] = re.findall(r"T\d{3}", t.get("After", "")); t["files"] = re.findall(r"`([^`]+)`", t.get("Files", ""))
        t["covers"] = re.findall(r"(?:FR|SC)-\d{3}", t.get("Covers", "")); t["proof"] = re.findall(r"`([^`]+)`", t.get("Proof", ""))
        t["lane"] = t.get("Lane", "")
    return tasks

def lanes_of(tasks):
    by = {t["id"]: t for t in tasks}; lanes = {}
    for t in tasks: lanes.setdefault(t["lane"], {"lane": t["lane"], "tasks": [], "waits": set()})["tasks"].append(t)
    for l in lanes.values():
        for t in l["tasks"]: l["waits"] |= {by[a]["lane"] for a in t["after"] if a in by} - {l["lane"]}
    return lanes

def waves_of(lanes):
    wave, left = {}, dict(lanes)
    while left:
        ready = [k for k, l in left.items() if all(w in wave for w in l["waits"])]
        if not ready: sys.exit("lanes wait for each other: " + ", ".join(sorted(left)))
        for k in ready: wave[k] = 1 + max([wave[w] for w in left[k]["waits"]], default=0)
        for k in ready: del left[k]
    return wave

def overlap(a, b):
    a, b = a.rstrip("*"), b.rstrip("*")
    return a == b or (a.endswith("/") and b.startswith(a)) or (b.endswith("/") and a.startswith(b))

def check(tasks):
    bad = []; ids = [t["id"] for t in tasks]; by = {t["id"]: t for t in tasks}; lanes = lanes_of(tasks)
    if ids != [f"T{n:03d}" for n in range(1, len(ids) + 1)]: bad.append("the IDs do not count up from T001 without a gap")
    for t in tasks:
        say = lambda x: bad.append(f"{t['id']} (line {t['line']}): {x}")
        for f in ("Lane", "Files", "Covers", "Proof"):
            if f not in t: say(f"has no {f}")
        if t["Kind"] not in KINDS: say(f"has an unknown Kind {t['Kind']}")
        if t["Kind"] != "build" and t["p"]: say("runs alone, so it cannot have [P]")
        story = "User Story" in t["phase"]
        if story != bool(t["story"]): say("the story label does not fit the phase")
        if story and t["story"][2:] not in t["phase"]: say("the story label names another story than the phase")
        if not any(f in t["title"] or os.path.basename(f.rstrip('/*')) in t["title"] for f in t["files"]): say("the title names none of its files")
        for a in t["after"]:
            if a not in by: say(f"waits for {a}, which does not exist")
            elif a >= t["id"]: say(f"waits for {a}, which comes later")
        for f in t["files"]:
            if f.startswith("/") or ".." in f: say(f"has a path outside the repo: {f}")
        if any(re.search(r"\./\.\.\.(\s|$)", p) and " -C " not in p for p in t["proof"]) and t["Kind"] == "build": say("proves itself with ./... of the root module, which breaks on the work of others")
    wave = waves_of(lanes)
    def before(a, b, seen=None):
        seen = seen or set()
        return any(w == a or (w not in seen and not seen.add(w) and before(a, w, seen)) for w in lanes[b]["waits"])
    names = sorted(lanes)
    for i, a in enumerate(names):
        if len({t["phase"] for t in lanes[a]["tasks"]}) > 1: bad.append(f"lane {a} is in more than one phase")
        for b in names[i + 1:]:
            if before(a, b) or before(b, a): continue
            if all(t["Kind"] == "build" for l in (a, b) for t in lanes[l]["tasks"]):
                pack = lambda l: {os.path.dirname(f) for t in lanes[l]["tasks"] for f in t["files"] if f.endswith(".go")}
                for x in pack(a) & pack(b): bad.append(f"lanes {a} and {b} can run together, but both write into the Go package {x}, so a half-written file of one breaks the tests of the other")
            for x in {f for t in lanes[a]["tasks"] for f in t["files"]}:
                for y in {f for t in lanes[b]["tasks"] for f in t["files"]}:
                    if overlap(x, y): bad.append(f"lanes {a} and {b} can run together, but both change {x if len(x) > len(y) else y}")
    full = {}
    def closure(i):
        if i not in full: full[i] = set(); full[i] = set(by[i]["after"]).union(*[closure(a) for a in by[i]["after"] if a in by])
        return full[i]
    for t in tasks:
        if not t["p"]: continue
        for u in tasks:
            if u is not t and u["p"] and u["phase"] == t["phase"] and u["id"] not in closure(t["id"]) and t["id"] not in closure(u["id"]):
                if u["id"] > t["id"] and any(overlap(x, y) for x in t["files"] for y in u["files"]): bad.append(f"{t['id']} and {u['id']} have [P] and share a file")
    spec = open(os.path.join(FEATURE, "spec.md"), encoding="utf-8").read(); known = set(re.findall(r"(?m)^- \*\*((?:FR|SC)-\d{3})", spec)); used = {c for t in tasks for c in t["covers"]}
    if known - used: bad.append("no task covers " + ", ".join(sorted(known - used)))
    if used - known: bad.append("tasks name unknown requirements " + ", ".join(sorted(used - known)))
    model = os.path.join(FEATURE, "data-model.md")
    if os.path.exists(model):
        fields = set(re.findall(r"(?m)^\| `([A-Z]\w+\.\w+)`", open(model, encoding="utf-8").read())); text = "\n".join(t["title"] + " " + t.get("Read", "") for t in tasks); cited = set(re.findall(r"`([A-Z]\w+\.\w+)`", text))
        still = set(re.findall(r"`([A-Z]\w+\.\w+)`", "\n".join(t["title"] + " " + t.get("Read", "") for t in tasks if not t["done"])))
        if fields - cited: bad.append(f"no task cites {len(fields - cited)} fields of data-model.md: " + ", ".join(sorted(fields - cited)))
        if still - fields: bad.append("open tasks cite unknown fields: " + ", ".join(sorted(still - fields)))
    print(f"{len(tasks)} tasks, {len(lanes)} lanes, {max(wave.values())} waves, {len(known)} requirements, {sum(t['p'] for t in tasks)} with [P]")
    for b in bad: print("  PROBLEM", b)
    print("RESULT:", "all good" if not bad else f"{len(bad)} problems"); return not bad

def brief(t): return {k: t[k] for k in ("id", "title", "files", "covers", "proof")} | {"read": t.get("Read", ""), "after": t["after"], "kind": t["Kind"]}

def main(a):
    tasks = load(); by = {t["id"]: t for t in tasks}; cmd = a[0] if a else "check"
    if cmd == "check": sys.exit(not check(tasks))
    lanes = lanes_of(tasks)
    if cmd == "waves":
        wave = waves_of(lanes)
        for n in range(1, max(wave.values()) + 1):
            print(f"Wave {n}")
            for k in [k for k in lanes if wave[k] == n]: print(f"  {k:16} {len(lanes[k]['tasks']):2} tasks  {lanes[k]['tasks'][0]['id']} to {lanes[k]['tasks'][-1]['id']}  waits for {', '.join(sorted(lanes[k]['waits'])) or 'nothing'}")
    elif cmd == "next":
        most = int(a[a.index("--max") + 1]) if "--max" in a else 8; ready, alone, waits = [], [], []
        for k, l in lanes.items():
            left = [t for t in l["tasks"] if not t["done"]]
            if not left or any(not by[x]["done"] for t in left for x in t["after"] if by[x]["lane"] != k): continue
            (ready if all(t["Kind"] == "build" for t in left) else waits if any(t["Kind"] == "person" for t in left) else alone).append({"lane": k, "tasks": [brief(t) for t in left]})
        print(json.dumps({"lanes": ready[:most], "later": [l["lane"] for l in ready[most:]], "alone": alone, "needs_a_person": waits, "open": sum(not t["done"] for t in tasks)}, indent=1, ensure_ascii=False))
    elif cmd == "show":
        for i in a[1:]: print(json.dumps(brief(by[i]) | {"lane": by[i]["lane"], "phase": by[i]["phase"], "done": by[i]["done"]}, indent=1, ensure_ascii=False))
    elif cmd == "tick":
        wrong = [i for i in a[1:] if i not in by]
        if wrong or len(a) < 2: sys.exit("unknown tasks: " + ", ".join(wrong))
        early = [f"{i} waits for {x}" for i in a[1:] for x in by[i]["after"] if not by[x]["done"] and x not in a[1:]]
        if early: sys.exit("too early: " + ", ".join(early))
        L = open(LIST, encoding="utf-8").read().split("\n")
        for i in a[1:]: n = by[i]["line"] - 1; L[n] = L[n].replace("- [ ]", "- [X]", 1)
        open(LIST, "w", encoding="utf-8").write("\n".join(L)); print("ticked", *a[1:])
    else: sys.exit(__doc__)
if __name__ == "__main__": main(sys.argv[1:])
