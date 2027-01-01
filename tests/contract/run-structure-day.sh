#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
OUT="${ODEA_DAY_OUT:-$(mktemp -d -t odea-days-XXXXXX)}"
mkdir -p "${OUT}"

tree() {
    mkdir -p "${OUT}/$1"
    git -C "${REPO_ROOT}" archive "$2" | tar -x -C "${OUT}/$1"
}

play() {
    echo "== day: $1"
    ODEA_E2E_TREE="${OUT}/$2" ODEA_E2E_RUN='^TestStructureDay$' ODEA_DAY_JOURNAL="${OUT}/$1.journal" \
        "${SCRIPT_DIR}/run-e2e-recette.sh" || FAILED=1
}

tree base "$1"
tree candidate "$2"
play base-first base
play base-second base
play candidate candidate
ODEA_DAY_PLAN="${SCRIPT_DIR}/plant-fair.json" play candidate-posed candidate

echo "== noise: base against base"
python3 -I "${SCRIPT_DIR}/compare_days.py" "${OUT}/base-first.journal" "${OUT}/base-second.journal" || NOISY=1
echo "== verdict: base against candidate"
python3 -I "${SCRIPT_DIR}/compare_days.py" "${OUT}/base-first.journal" "${OUT}/candidate.journal" || FAILED=1
echo "== verdict: base against candidate with the structure posed"
python3 -I "${SCRIPT_DIR}/compare_days.py" "${OUT}/base-first.journal" "${OUT}/candidate-posed.journal" || POSED=1
[[ -z "${POSED:-}" && -z "${NOISY:-}" && -z "${FAILED:-}" ]]
