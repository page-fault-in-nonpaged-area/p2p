#!/usr/bin/env bash
# Tries setups of OPA against each other, for a few seconds each. The numbers say nothing while other work runs on the machine.
# Usage, in the folder with bin/ and work/: trial.sh <file with setups> <check> <rounds> <seconds> <setup,setup,...>
set -euo pipefail
plan=$(mktemp); trap 'rm -f "$plan"' EXIT
echo "{\"checks\":[\"$2\"],\"rounds\":$3,\"pilots\":0,\"no_check\":true,\"warm_s\":1,\"full_s\":$4,\"changes_s\":$4}" > "$plan"
bin/run -setups "$1" -plan "$plan" -systems "$5" -max-foreign 100 -repeats 0 -out "${TRIALS:-trials.jsonl}"
