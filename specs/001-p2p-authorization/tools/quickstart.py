#!/usr/bin/env python3
"""quickstart.py [--from-to 3-11] [--keep] [--print] : runs the blocks of quickstart.md as one test.

It runs every block that is marked as bash, in the order of the page, in one bash. Settings of the environment:
P2P  the folder that holds the repositories p2p-d and p2p-m
Q    the folder for the test. The last section deletes it
--from-to  the sections to run. A section needs the ones before it
--keep     leaves the programs and the folder as they are
--print    only shows the script
"""
import argparse, os, re, subprocess, sys

PAGE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "quickstart.md")
MISTAKES = re.compile(r"^WRONG|: command not found$|: syntax error|: unbound variable$|: No such file or directory$")

parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
parser.add_argument("--from-to", default="3-11")
parser.add_argument("--keep", action="store_true")
parser.add_argument("--print", action="store_true")
parser.add_argument("--page", default=PAGE)
options = parser.parse_args()
first, _, last = options.from_to.partition("-")
wanted = range(int(first), int(last or first) + 1)

script, cleanup = [], []
for section in re.split(r"^(?=## )", open(options.page, encoding="utf-8").read(), flags=re.M):
    title = section.splitlines()[0].removeprefix("## ") if section else ""
    number = re.match(r"(\d+)\. ", title)
    blocks = re.findall(r"^```bash\n(.*?)^```$", section, flags=re.M | re.S)
    if title.endswith("Clean up"):
        cleanup = blocks
    elif number and int(number[1]) in wanted:
        for part in re.split(r"^(?=### )", section, flags=re.M):
            inner = re.findall(r"^```bash\n(.*?)^```$", part, flags=re.M | re.S)
            if inner:
                script.append(f"echo; echo {part.splitlines()[0].lstrip('# ')!r}")
                script += inner
script.append("echo; echo 'end of the page'")
if not options.keep:
    script += cleanup
text = "\n".join(script)
if options.print:
    print(text)
    sys.exit()

ok = wrong = 0
ended = False
stops = 'trap \'for f in "$Q"/pid/*; do [ -f "$f" ] && kill "$(cat "$f")" 2> /dev/null; done\' EXIT\n'
bash = subprocess.Popen(["bash", "-c", ("" if options.keep else stops) + text], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, stdin=subprocess.DEVNULL, text=True, errors="replace")
for line in bash.stdout:
    print(line, end="", flush=True)
    line = line.rstrip("\n")
    ok += line.startswith("ok ")
    wrong += bool(MISTAKES.search(line))
    ended = ended or line == "end of the page"
bash.wait()
if not ended:
    print("The script stopped before the end of the page.")
print(f"{ok} checks are ok, and {wrong} lines are wrong.")
sys.exit(0 if ended and ok and not wrong else 1)
