#!/usr/bin/env bash
# Measures every setup of OPA that can be the fastest, so that opa/setups.json can name the right one. Do this on a quiet machine, before the full form.
# Usage: choose.sh <the folder of run.sh> [rounds] [seconds] [layout|locks|logs|changes|rules ...]
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); cd "$1"; rounds=${2:-6} seconds=${3:-5}; shift $(($# < 3 ? $# : 3))
try() { bash "$here/trial.sh" "$here/opa/tried.json" "$1" "$rounds" "$seconds" "$2"; }
export TRIALS=trials-$(date -u +%Y%m%d-%H%M%S).jsonl
TRIALS=/dev/null bash "$here/trial.sh" "$here/opa/tried.json" entries-100k 1 40 set-last # many processors run faster for the first half minute
for group in "${@:-layout}"; do
    case $group in
    layout) try entries-100k set-first,set-last,list-first,list-last,flat-first,flat-last,set-first-ro,set-last-ro,list-first-ro,list-last-ro,flat-first-ro,flat-last-ro,set-last-o1,set-authz ;;
    locks) try locks-10k single-first,single-last,single-authz,single-last-o1,single-last-ro,single-last-o1-ro,router-first,router-last,router-authz,router-last-ro ;;
    logs) try entries-100k set-last,log-max-1s-32k,log-max-1s-4m,log-event,log-immediate,gogc-400,gogc-off,memlimit ;;
    changes) try change-one whole,parts; try change-all whole,parts ;;
    rules) try rules rules-first,rules-last,rules-authz,rules-first-o1,rules-last-o1,rules-authz-o1 ;;
    esac
done
bash "$here/summary.sh" "$TRIALS"
