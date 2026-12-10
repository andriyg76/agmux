#!/usr/bin/env bash
# zmx-shim.sh: stand-in for the zmx binary that makes agmux own every session.
# A command that would create a session (attach, run) has agmux create it first,
# then the real zmx client runs unchanged against the agmux daemon.
# Usage: ZMX_REAL=/path/zmx AGMUX=/path/agmux zmx-shim.sh <zmx args...>
# A test that clears the environment needs the paths baked in: scripts/blackbox.sh writes a copy with the
# placeholders below replaced.
set -u
ZMX_REAL=${ZMX_REAL:-@ZMX_REAL@} AGMUX=${AGMUX:-@AGMUX@}
[[ $ZMX_REAL != @* && $AGMUX != @* ]] || { echo "zmx-shim: set ZMX_REAL and AGMUX" >&2; exit 2; }

sub=${1-}
case $sub in
attach|a|run|r)
  args=("${@:2}") name="" cmd=() i=0 detached=""

  while (( i < ${#args[@]} )); do
    case ${args[i]} in
    --labels) i=$((i + 2)); continue ;;
    --detached) detached=1; i=$((i + 1)); continue ;;
    -d) i=$((i + 1)); continue ;;
    --help|-h) name=""; break ;;
    esac
    name=${args[i]}
    cmd=("${args[@]:i+1}")
    break
  done
  # a detached create is creation only, so agmux answers it whole, exists included
  if [[ -n $detached && -n $name ]]; then
    exec "$AGMUX" new "$name" "${cmd[@]}"
  fi
  if [[ -n $name && -z ${ZMX_SESSION-} ]]; then
    case $sub in
    run|r) "$AGMUX" new "$name" >/dev/null 2>&1 ;;
    *) "$AGMUX" new "$name" "${cmd[@]}" >/dev/null 2>&1 ;;
    esac
    rc=$?
    # 1 is "exists"; any other failure stops here, or the real zmx would create the session on a zmx daemon
    if (( rc == 0 )); then
      echo "session \"${ZMX_SESSION_PREFIX-}$name\" created" # what zmx prints when it creates
    elif (( rc != 1 )); then
      echo "zmx-shim: agmux new $name failed (exit $rc)" >&2
      exit "$rc"
    fi
  fi
  ;;
esac
exec "$ZMX_REAL" "$@"
