#!/usr/bin/env bash
# Compares p2p-d with OPA and prints the result page. Usage, on the test machine: run.sh <folder for programs, data, and results> [once|short|full|memory|<file with a plan>] [more options of bin/run]
# It uses 15 processors, and 16 for the proof of the generator. PROVE=0 leaves that proof out.
# More options are, for example: -max-foreign 100 (accept a busy machine), -systems opa,node,node-raised,opa-again (also the node with higher limits for decisions at once).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); folder=$1; plan=${2:-short}; shift; shift || true
mkdir -p "$folder"; folder=$(realpath "$folder"); cd "$folder"
bash "$here/build.sh" "$folder/bin"
for check in entries-100k entries-1m locks-10k change-one change-all rules memory; do
    [[ -e work/$check/complete ]] || { bin/gen -out work -opa bin/opa "$check" && touch "work/$check/complete"; }
done
results=$folder/results/$(date -u +%Y%m%d-%H%M%S)-$(basename "$plan" .json); mkdir -p "$results"
cp -r "$here/opa" "$here/policies" "$results/"
[[ ${PROVE:-1} = 0 ]] || bash "$here/prove-generator.sh" 0-3,12-15 4-11 8 64 | tee "$results/generator.jsonl"
plans=("$plan"); [[ $plan != full || "$*" == *-checks* ]] || plans+=(memory)
for part in "${plans[@]}"; do
    bin/run -plan "$part" -setups "$here/opa/setups.json" -out "$results/runs.jsonl" \
        -load-cpus 4-11 -threads 8 -connections 64 -helper-cpus 12-14 "$@"
done
bin/report -in "$results/runs.jsonl" | tee "$results/result.md"
