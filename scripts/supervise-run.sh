#!/usr/bin/env bash
# Keep a local-model run going until every trial is scored, unattended.
#
#   scripts/supervise-run.sh TAG [WAIT_PID]
#
# Waits for WAIT_PID (an earlier run) to exit, then runs scripts/full-run.sh TAG with
# SKIP_CLAUDE=1 and the environment you pass (OLLAMA_URL, LOCAL_MATRIX, SCALE, ...). It
# restarts the run, which resumes, until runs/TAG-local holds a result for every trial:
#
# - before each attempt it waits for the Ollama server to serve the model;
# - trials that ended in a harness error (botbrig failure, missing agent, bad key)
#   are deleted so the resume runs them again;
# - if the server stops answering for 3 checks in a row mid-run, the run is stopped,
#   the trials that ended during the outage are deleted (an agent cannot succeed
#   without its model, so those are not the agent's failures), and it resumes once
#   the server is back.
#
# Gives up after MAX_ATTEMPTS (default 8). Log: runs/TAG-supervise.log.
set -uo pipefail
cd "$(dirname "$0")/.."

tag=${1:?usage: supervise-run.sh TAG [WAIT_PID]}
wait_pid=${2:-}
matrix=${LOCAL_MATRIX:-${HELIOS_MATRIX:-matrices/ollama-qwen4.json}}
ollama=${OLLAMA_URL:?set OLLAMA_URL to your Ollama server, e.g. http://gpu-box.lan:11434}
ollama=${ollama%/}
max_attempts=${MAX_ATTEMPTS:-8}
rundir=runs/$tag-local
log=runs/$tag-supervise.log
export SKIP_CLAUDE=1 LOCAL_MATRIX=$matrix
unset SKIP_LOCAL SKIP_HELIOS HELIOS_MATRIX

model=$(jq -r '.models[].id' "$matrix")
ncases=$( [ -n "${CASES:-}" ] && tr ',' '\n' <<<"$CASES" | wc -l || jq '.cases | length' "$matrix")
expected=$(( ncases * $(jq '.contenders | length' "$matrix") * ${TRIALS:-$(jq '.trials' "$matrix")} ))

say() { printf '%s  %s\n' "$(date '+%F %T')" "$*" >> "$log"; }
server_up() { curl -fsS -m 15 "$ollama/api/tags" 2>/dev/null | jq -e --arg m "$model" '.models[] | select(.name == $m)' >/dev/null; }
scored() { find "$rundir/trials" -name result.json 2>/dev/null | wc -l; }

wait_for_server() {
    server_up && return
    say "$ollama is not serving $model; waiting"
    until server_up; do sleep 120; done
    say "$ollama is back"
}

requeue_harness_errors() {
    local f n=0
    while IFS= read -r f; do
        if jq -e '(.error // "") != ""' "$f" >/dev/null 2>&1; then
            say "requeue $(dirname "$f") ($(jq -r .error "$f"))"
            rm -f "$f"; n=$((n + 1))
        fi
    done < <(find "$rundir/trials" -name result.json 2>/dev/null)
    return 0
}

# Delete results written at or after epoch $1.
requeue_since() {
    local f
    while IFS= read -r f; do
        say "requeue $(dirname "$f") (ended during the model server outage)"
        rm -f "$f"
    done < <(find "$rundir/trials" -name result.json -newermt "@$1" 2>/dev/null)
}

stop_run() {
    local pgid=$1
    pkill -INT -f "agentbench run .*--id $tag-local" 2>/dev/null
    for _ in $(seq 1 24); do kill -0 -- "-$pgid" 2>/dev/null || return 0; sleep 5; done
    kill -TERM -- "-$pgid" 2>/dev/null; sleep 10
    kill -KILL -- "-$pgid" 2>/dev/null
}

if [ -n "$wait_pid" ]; then
    say "waiting for pid $wait_pid to exit"
    while kill -0 "$wait_pid" 2>/dev/null; do sleep 60; done
    say "pid $wait_pid exited"
fi
say "supervising $tag: $matrix, $expected trials expected"

for attempt in $(seq 1 "$max_attempts"); do
    wait_for_server
    requeue_harness_errors
    have=$(scored)
    if [ "$have" -ge "$expected" ]; then break; fi
    say "attempt $attempt: $have/$expected scored; starting full-run.sh $tag"

    setsid scripts/full-run.sh "$tag" >> "runs/$tag-supervise.out" 2>&1 < /dev/null &
    pid=$!
    down=0 outage_start=
    while kill -0 "$pid" 2>/dev/null; do
        sleep 60
        if server_up; then down=0; continue; fi
        down=$((down + 1))
        [ "$down" -eq 1 ] && outage_start=$(( $(date +%s) - 90 ))
        if [ "$down" -ge 3 ]; then
            say "$ollama unreachable for 3 checks; stopping the run"
            stop_run "$pid"
            requeue_since "$outage_start"
            break
        fi
    done
    wait "$pid" 2>/dev/null; rc=$?
    say "attempt $attempt ended (exit $rc), $(scored)/$expected scored"
    requeue_harness_errors
    [ "$(scored)" -ge "$expected" ] && break
    sleep 60
done

have=$(scored)
if [ "$have" -ge "$expected" ]; then
    # full-run.sh writes the report at its end; write it again in case the last
    # attempt was cut short after its final trial.
    ./bin/agentbench report -o "runs/$tag-report.md" \
        --title "agentbench $tag" "$rundir" >> "$log" 2>&1
    say "DONE: $have/$expected scored; report runs/$tag-report.md"
else
    say "GAVE UP after $max_attempts attempts: $have/$expected scored"
    exit 1
fi
