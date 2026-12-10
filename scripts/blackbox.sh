#!/usr/bin/env bash
# blackbox.sh: zmx's own test suites against real zmx (the reference) and against an agmux daemon.
# Usage: scripts/blackbox.sh ZMX AGMUX ZMX_TESTS CHECK_PY RESULTS
#   ZMX_TESTS  the test/ directory of zmx-win's windows branch (git archive origin/windows test)
#   CHECK_PY   agterm's scripts/zmx-patches/check.py
# Needs bats on PATH (or BATS=...). Writes bats-{zmx,agmux}.tap, check-{zmx,agmux}.log and summary.md.
set -u
[[ $# -eq 5 ]] || { sed -n 2,6p "$0" >&2; exit 2; }
zmx=$(realpath "$1") agmux=$(realpath "$2") tests=$(realpath "$3") check=$(realpath "$4") out=$5
bats=${BATS:-bats}
mkdir -p "$out" && out=$(realpath "$out")
shim=$out/zmx-shim
sed -e "s|@ZMX_REAL@|$zmx|" -e "s|@AGMUX@|$agmux|" "$(dirname "$0")/zmx-shim.sh" > "$shim"
chmod +x "$shim"

for side in zmx agmux; do
  bin=$zmx; [[ $side == agmux ]] && bin=$shim
  (cd "$tests/.." && BATS_TEST_TIMEOUT=20 ZMX=$bin "$bats" --tap "$tests"/*.bats > "$out/bats-$side.tap" 2>&1)
  (cd "$out" && timeout 600 python3 -I "$check" "$bin" > "$out/check-$side.log" 2>&1)
done

count() { grep -cE "$1" "$2"; }
{
  echo "# zmx black-box suites: reference zmx vs agmux daemon"
  echo
  echo "- zmx: \`$("$zmx" version 2>/dev/null | head -1)\`"
  echo "- agmux: \`$("$agmux" version)\`"
  echo
  echo "| suite | zmx | agmux |"
  echo "|---|---|---|"
  echo "| bats (zmx-win test/) | $(count '^ok' "$out/bats-zmx.tap") ok / $(count '^not ok' "$out/bats-zmx.tap") not ok" \
    "| $(count '^ok' "$out/bats-agmux.tap") ok / $(count '^not ok' "$out/bats-agmux.tap") not ok |"
  echo "| check.py (agterm patches) | $(count '^PASS' "$out/check-zmx.log") PASS / $(count '^FAIL' "$out/check-zmx.log") FAIL" \
    "| $(count '^PASS' "$out/check-agmux.log") PASS / $(count '^FAIL' "$out/check-agmux.log") FAIL |"
  echo
  echo "## Differences"
  echo
  echo "| check | zmx | agmux |"
  echo "|---|---|---|"
  join -t $'\t' -a1 -a2 -e missing -o 0,1.2,2.2 \
    <(sed -nE 's/^(ok|not ok) [0-9]+ ([^#]*[^ #]).*/bats: \2\t\1/p' "$out/bats-zmx.tap" | sort) \
    <(sed -nE 's/^(ok|not ok) [0-9]+ ([^#]*[^ #]).*/bats: \2\t\1/p' "$out/bats-agmux.tap" | sort) |
    awk -F'\t' '$2 != $3 { printf "| %s | %s | %s |\n", $1, $2, $3 }'
  join -t $'\t' -a1 -a2 -e missing -o 0,1.2,2.2 \
    <(sed -nE 's/^(PASS|FAIL) ([^:]*[^: ]).*/check: \2\t\1/p' "$out/check-zmx.log" | sort) \
    <(sed -nE 's/^(PASS|FAIL) ([^:]*[^: ]).*/check: \2\t\1/p' "$out/check-agmux.log" | sort) |
    awk -F'\t' '$2 != $3 { printf "| %s | %s | %s |\n", $1, $2, $3 }'
} > "$out/summary.md"
cat "$out/summary.md"
