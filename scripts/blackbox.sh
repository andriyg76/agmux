#!/usr/bin/env bash
# blackbox.sh: zmx's own test suites against real zmx (the reference) and against agmux, on Linux or macOS.
# Usage: scripts/blackbox.sh ZMX AGMUX ZMX_TESTS RESULTS [CHECK_PY]
#   ZMX_TESTS  the test/ directory of andriyg76/zmx-win's windows branch (git archive of its test/)
#   CHECK_PY   agterm's scripts/zmx-patches/check.py, optional
# Needs bats on PATH (or BATS=...). The suites run agmux itself in zmx's place. Writes
# bats-{zmx,agmux}.xml, check-{zmx,agmux}.log and, through suite-summary.py, summary.md.
set -u
[[ $# -eq 4 || $# -eq 5 ]] || { sed -n 2,7p "$0" >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd)
zmx=$(realpath "$1") agmux=$(realpath "$2") tests=$(realpath "$3") out=$4 check=${5:+$(realpath "$5")}
bats=${BATS:-bats}
mkdir -p "$out" && out=$(realpath "$out")

for side in zmx agmux; do
  bin=$zmx; [[ $side == agmux ]] && bin=$agmux
  (cd "$tests/.." && BATS_TEST_TIMEOUT=20 ZMX=$bin "$bats" --formatter junit "$tests"/*.bats > "$out/bats-$side.xml" 2>"$out/bats-$side.err")
  if [[ -n $check ]]; then
    (cd "$out" && timeout 600 python3 -I "$check" "$bin" > "$out/check-$side.log" 2>&1)
  fi
done
python3 -I "$root/scripts/suite-summary.py" "$out" "$(uname -s | tr "[:upper:]" "[:lower:]")/$(uname -m): zmx \`$("$zmx" version 2>/dev/null | head -1 | tr -s ' \t' ' ')\`, agmux \`$("$agmux" version | head -1 | tr -s ' \t' ' ')\`"
