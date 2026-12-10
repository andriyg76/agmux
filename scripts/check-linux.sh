#!/usr/bin/env bash
# Checks agmux against a real zmx on Linux or macOS and keeps the evidence: one log per check plus summary.md in RESULTS.
# usage: scripts/check-linux.sh ZMX AGMUX RESULTS
# ZMX is a zmx 1.0+ binary (agterm-server's Linux tarball carries one). Runs in its own short ZMX_DIR.
set -uo pipefail
# portable to macOS: grep reads its whole input (grep -q would SIGPIPE a writer under pipefail), wc -l output is trimmed

zmx=$(realpath "$1") agmux=$(realpath "$2") results=$3
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$results" && results=$(realpath "$results")
rm -f "$results"/*.log "$results"/*.out "$results/summary.md"
export ZMX_DIR=$(mktemp -d /tmp/agmux-check.XXXX)
unset ZMX_SESSION ZMX_SESSION_PREFIX ZMX_NO_DETACH_KEY
trap '"$zmx" kill --force $("$zmx" list --short 2>/dev/null) >/dev/null 2>&1; pkill -f "$agmux daemon" 2>/dev/null; rm -rf "$ZMX_DIR"' EXIT

n=0 pass=0 fail=0 rows=""
drive() { OUT="$results/$1.out" python3 -I "$here/ptydrive.py" "$2" -- "${@:3}"; }
log() { echo "\$ $*" >> "$cur"; "$@" >> "$cur" 2>&1; local rc=$?; echo "[exit $rc]" >> "$cur"; return $rc; }
check() { # check NAME DESCRIPTION -- body runs in a function named body_NAME
	local name=$1 desc=$2 rc
	n=$((n + 1)); cur="$results/$(printf %02d $n)-$name.log"
	echo "# $desc" > "$cur"
	if "body_$name"; then rc=PASS; pass=$((pass + 1)); else rc=FAIL; fail=$((fail + 1)); fi
	echo "== $rc" >> "$cur"
	rows+="| $(printf %02d $n) | \`$name\` | $desc | **$rc** |"$'\n'
	printf '%-4s %s\n' "$rc" "$name"
}
has() { grep -a -q -- "$2" "$results/$1.out"; local rc=$?; echo "grep '$2' in $1.out: $([ $rc = 0 ] && echo found || echo missing)" >> "$cur"; return $rc; }

body_zmx_list_matches() {
	log "$zmx" attach --detached z1 bash --norc --noprofile && log "$zmx" attach --detached z2 sh && sleep 0.5 &&
	log "$zmx" list && log "$agmux" list || return 1
	local want got
	want=$("$zmx" list | sed -E 's/.*name=([^\t]+)\tpid=([0-9]+).*/\1 \2/' | sort)
	got=$("$agmux" list | awk 'NR>1 {print $1, $2}' | sort)
	echo "zmx: $want | agmux: $got" >> "$cur"; [ "$want" = "$got" ]
}
body_attach_zmx_session() {
	log drive attach-z1 'w:echo mark-$((40+2))\r;z:40x132;w:stty size\r;d' "$agmux" attach z1 || return 1
	has attach-z1 'mark-42' && has attach-z1 '40 132' && log "$zmx" history z1
}
body_reattach_zmx_replay() { log drive reattach-z1 'd' "$agmux" attach z1 && has reattach-z1 'mark-42'; }
body_agmux_create() {
	log drive create-a1 'w:echo made-$((6*7))\r;d' "$agmux" attach a1 bash --norc --noprofile && has create-a1 'made-42' &&
	log "$agmux" list && "$agmux" list | grep '^a1 .* 0 ' >/dev/null
}
body_zmx_list_sees_agmux() { log "$zmx" list && "$zmx" list | grep 'name=a1' >/dev/null; }
body_zmx_attach_into_agmux() {
	log drive zmx-into-a1 'w:echo via-zmx-$((40+3))\r;d' "$zmx" attach a1 && has zmx-into-a1 'via-zmx-43'
}
body_agmux_reattach_replay() { log drive reattach-a1 'd' "$agmux" attach a1 && has reattach-a1 'via-zmx-43'; }
body_zmx_history_on_agmux() { log "$zmx" history a1 && "$zmx" history a1 2>&1 | grep 'via-zmx-43' >/dev/null; }
body_zmx_screen_on_agmux() {
	log "$zmx" screen a1 || return 1
	local first; first=$("$zmx" screen a1 | head -1); echo "header line: $first" >> "$cur"
	echo "$first" | grep '30' >/dev/null && "$zmx" screen a1 | grep 'via-zmx-43' >/dev/null
}
body_zmx_history_screen_on_agmux() {
	log "$zmx" history --screen a1 && log "$zmx" history --vt a1 && "$zmx" history --vt a1 | grep 'via-zmx-43' >/dev/null
}
body_da_without_client() {
	local f="$ZMX_DIR/da-reply"
	log drive create-d1 'd' "$agmux" attach d1 bash --norc --noprofile -c \
		"sleep 1.5; stty raw -echo; printf '\\033[c'; IFS= read -r -d c -t 3 r; printf '%q' \"\$r\" > $f; sleep 30" || return 1
	sleep 3; log cat "$f" && grep -q '62;22' "$f"; local rc=$?; "$agmux" kill d1 >/dev/null 2>&1; return $rc
}
body_kill_one_of_two() {
	log drive create-a2 'd' "$agmux" attach a2 sh && log "$agmux" kill z1 && log "$agmux" kill a2 && sleep 0.5 &&
	log "$agmux" list && ! "$agmux" list | grep '^a2 ' >/dev/null && "$agmux" list | grep '^a1 ' >/dev/null && log pgrep -f "$agmux daemon"
}
body_shell_exit_ends_daemon() {
	log "$agmux" kill z2; log drive exit-a1 'w:exit 3\r;s:1' "$agmux" attach a1; sleep 0.7
	log "$agmux" list && log ls -A "$ZMX_DIR/.agmux" && ! pgrep -f "$agmux daemon" >> "$cur" &&
	! ls "$ZMX_DIR/.agmux" | grep 'gen-' >/dev/null
}
body_concurrent_create() {
	drive race1 's:1;d' "$agmux" attach r1 sh > /dev/null & drive race2 's:1;d' "$agmux" attach r2 sh > /dev/null &
	drive race3 's:1;d' "$agmux" attach r1 sh > /dev/null & wait
	log "$agmux" list && log ls "$ZMX_DIR/.agmux" || return 1
	local daemons=$(pgrep -f "$agmux daemon" | wc -l | tr -d " "); echo "daemons: $daemons" >> "$cur"
	[ "$daemons" = 1 ] && [ "$("$agmux" list | awk 'NR>1' | wc -l | tr -d ' ')" = 2 ] && "$agmux" kill r1 && "$agmux" kill r2
}
body_missing_session() { ! log "$agmux" kill nope && grep -q 'does not answer' "$cur"; }

check zmx_list_matches "agmux list shows the same sessions and pids as zmx list (zmx daemons)"
check attach_zmx_session "agmux attach into a zmx session: input, resize to 40x132, Ctrl-\\ detach"
check reattach_zmx_replay "re-attach to a zmx session replays its screen"
check agmux_create "agmux attach creates a session through the agmux daemon"
check zmx_list_sees_agmux "zmx list shows the agmux session"
check zmx_attach_into_agmux "zmx attach into an agmux session: input and detach"
check agmux_reattach_replay "re-attach to an agmux session replays its screen (needs -tags ghosttyvt)"
check zmx_history_on_agmux "zmx history reads an agmux session (needs -tags ghosttyvt)"
check zmx_screen_on_agmux "zmx screen reads an agmux session's geometry and text (needs -tags ghosttyvt)"
check zmx_history_screen_on_agmux "zmx history --screen and --vt read an agmux session (needs -tags ghosttyvt)"
check da_without_client "a DA query with no client attached is answered by the daemon (needs -tags ghosttyvt)"
check kill_one_of_two "agmux kill ends one session; the daemon keeps the other"
check shell_exit_ends_daemon "the last session's shell exits: session ends, daemon exits and cleans .agmux"
check concurrent_create "three concurrent creates (two of one name) start one daemon and two sessions"
check missing_session "a missing session is an error"

{
	echo "# agmux Linux checks"
	echo
	echo "- date: $(date -u +%FT%TZ)"
	echo "- host: $(uname -srm)"
	echo "- agmux: $(cd "$here/.." && git rev-parse --short HEAD)$(cd "$here/.." && git diff --quiet || echo ' (dirty)'), $("$agmux" version 2>/dev/null || echo 'built with go '"$(go env GOVERSION)")"
	echo "- zmx: $("$zmx" version | head -1 | tr -s '\t' ' ')"
	echo "- result: $pass/$n passed"
	echo
	echo "| # | check | what | result |"
	echo "|---|---|---|---|"
	printf '%s' "$rows"
	echo
	echo "Each check's commands and output are in \`NN-name.log\`; what each pty showed is in \`*.out\`."
} > "$results/summary.md"
echo "$pass/$n passed; $results/summary.md"
[ "$fail" = 0 ]
