#!/usr/bin/env bash
# Time-to-successful-result benchmark: omp vs hax, same model, same skills, same
# machine. Each trial runs one agent one-shot in a fresh temp workdir seeded with
# an identical .agents/skills set, times the invocation, then applies the success
# oracle (task/check.sh). Trials interleave so any drift hits both agents equally.
#
# Fairness model (see FAIRNESS.md):
#   - Same model:   both target the local qwen3-coder-next weights.
#   - Same context: enforced at the Ollama daemon (OLLAMA_CONTEXT_LENGTH); the
#                   preflight refuses to run if it is unset.
#   - Same skills:  the identical shared skill in each run's ./.agents/skills is
#                   the only skill hax loads and the only *relevant* skill for
#                   the task; omp additionally carries ambient skills/MCP that
#                   are inert for this task (reported once, for transparency).
#   - Same machine: omp can silently fall back to a :cloud model ON ERROR. We do
#                   not disable that (it destabilizes omp's provider connection);
#                   instead each omp trial's log is audited and any trial that
#                   touched a cloud model is marked TAINTED and excluded.
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
TASK="$HERE/task"
SKILLS="$HERE/skills"

MODEL="qwen3-coder-next:latest"           # local weights, same for both agents
TRIALS="${TRIALS:-5}"
PER_RUN_TIMEOUT="${PER_RUN_TIMEOUT:-300}"  # seconds; caps a hung run

HAX_BIN="${HAX_BIN:-$HOME/src/tools/hax/build/hax}"
OMP_BIN="${OMP_BIN:-$HOME/.bun/bin/omp}"
OMP_CONFIG="${OMP_CONFIG:-$HOME/.omp/agent/config.local.yml}"
OMP_LOG_DIR="${OMP_LOG_DIR:-$HOME/.omp/logs}"

PROMPT="$(cat "$TASK/PROMPT.txt")"

# --- Fairness preflight: identical context length ---------------------------
# omp routes via its `helios` provider (contextWindow pinned to 131072) while
# hax asks the daemon directly. The only lever that binds both clients equally
# is the daemon's OLLAMA_CONTEXT_LENGTH. Refuse to run a misleading benchmark if
# it is unset. Read it via systemd -- the daemon runs as the `ollama` user, so
# its /proc/<pid>/environ is not readable by us.
if [ -z "${OLLAMA_CONTEXT_LENGTH_OK:-}" ]; then
    ctx="$(systemctl show ollama -p Environment 2>/dev/null \
        | tr ' ' '\n' | sed -n 's/^OLLAMA_CONTEXT_LENGTH=//p' | head -n1 || true)"
    if [ -z "$ctx" ]; then
        echo "REFUSING: the Ollama daemon has no OLLAMA_CONTEXT_LENGTH set (defaults to 4096)." >&2
        echo "omp pins 131072 via its helios provider, so the two agents would run at" >&2
        echo "different context sizes -- not the same model conditions. Set a fixed value:" >&2
        echo "  sudo systemctl edit ollama   # Environment=OLLAMA_CONTEXT_LENGTH=131072" >&2
        echo "  sudo systemctl restart ollama" >&2
        echo "or set OLLAMA_CONTEXT_LENGTH_OK=1 to acknowledge a deliberate mismatch." >&2
        exit 2
    fi
    echo "context: daemon OLLAMA_CONTEXT_LENGTH=$ctx (both agents bound to this)"
fi

# --- Warm the model into memory (excluded from timing) ----------------------
# Unload first to clear any stale KV/context cache from a prior warm session:
# accumulated cache was observed to bleed a phantom working directory into
# omp's generations, making it write files to the wrong place. A fresh load
# starts clean. (Trials still share one warm model; if you see a mid-run cache
# artifact, lower TRIALS or add a periodic unload.)
echo "clearing model cache + warming $MODEL into memory..."
curl -sf http://127.0.0.1:11434/api/generate \
    -d "{\"model\":\"$MODEL\",\"keep_alive\":0,\"prompt\":\"\"}" >/dev/null 2>&1 || true
sleep 2
curl -sf http://127.0.0.1:11434/api/generate \
    -d "{\"model\":\"$MODEL\",\"prompt\":\"ok\",\"stream\":false,\"keep_alive\":\"30m\"}" \
    >/dev/null

# --- One trial: sets PASS (1/0), TAINT (1/0), ELAPSED, LASTWORK -------------
run_one() {
    local agent="$1"
    local work; work="$(mktemp -d "${TMPDIR:-/tmp}/pibench.$agent.XXXXXX")"
    mkdir -p "$work/.agents/skills"
    cp -r "$SKILLS/." "$work/.agents/skills/"
    TAINT=0

    # Marker to find the omp log this trial creates (mtime-based).
    local t0; t0="$(date +%s)"

    local start end
    start="$(date +%s.%N)"
    case "$agent" in
    hax)
        ( cd "$work" && timeout "$PER_RUN_TIMEOUT" \
            "$HAX_BIN" -p --no-session \
            --provider ollama --model "$MODEL" \
            "$PROMPT" >run.out 2>run.err </dev/null ) || true
        ;;
    omp)
        # Use omp's built-in `ollama` provider (loopback 127.0.0.1:11434) -- the
        # identical endpoint hax uses -- NOT the `helios` provider, which points
        # at the external host helios.herlein.me and, when unreachable, silently
        # falls back to a :cloud model (different model + machine). With the
        # daemon enforcing OLLAMA_CONTEXT_LENGTH, the context-pin helios carried
        # is redundant, and both agents now share loopback discovery.
        # </dev/null: omp's `readPipedInput` startup phase blocks forever waiting
        # for stdin EOF when stdin is not a terminal (background/non-tty); closing
        # it lets omp use the positional prompt and start immediately.
        # --no-pty: without it omp runs bash in a PTY child that outlives a plain
        # `timeout` SIGTERM (observed: a trial ran 2.5h). -k/-s KILL force-kills.
        ( cd "$work" && timeout -k 15 -s KILL "$PER_RUN_TIMEOUT" \
            "$OMP_BIN" --config "$OMP_CONFIG" -p --no-session --auto-approve --no-pty \
            --cwd "$work" --model "ollama/$MODEL" \
            "$PROMPT" >run.out 2>run.err </dev/null ) || true
        # Audit: did omp touch a cloud model this trial? (fairness: same machine)
        local log
        log="$(find "$OMP_LOG_DIR" -name 'omp.*.log' -newermt "@$t0" -printf '%T@ %p\n' \
            2>/dev/null | sort -rn | head -n1 | cut -d' ' -f2- || true)"
        # Always retain the trial log for diagnosis; flag cloud fallback as taint.
        [ -n "$log" ] && cp "$log" "$work/omp.trial.log" 2>/dev/null || true
        if [ -n "$log" ] && grep -qiE '"model":"[^"]*:cloud"' "$log" 2>/dev/null; then
            TAINT=1
        fi
        ;;
    *) echo "unknown agent $agent" >&2; return 1 ;;
    esac
    end="$(date +%s.%N)"

    if sh "$TASK/check.sh" "$work" >>"$work/check.log" 2>&1; then PASS=1; else PASS=0; fi
    ELAPSED="$(awk "BEGIN{printf \"%.2f\", $end-$start}")"
    LASTWORK="$work"
}

# --- Drive interleaved trials ----------------------------------------------
declare -a hax_times omp_times
hax_pass=0; omp_pass=0; omp_tainted=0

for i in $(seq 1 "$TRIALS"); do
    for agent in hax omp; do
        run_one "$agent"
        tag="$([ "$PASS" = 1 ] && echo PASS || echo FAIL)"
        [ "$agent" = omp ] && [ "${TAINT:-0}" = 1 ] && tag="$tag TAINTED(cloud-fallback)"
        printf 'trial %d  %-3s  %6ss  %s\n' "$i" "$agent" "$ELAPSED" "$tag"

        if [ "$agent" = omp ] && [ "${TAINT:-0}" = 1 ]; then
            omp_tainted=$((omp_tainted+1))
            echo "    excluded from results; log: $LASTWORK/omp.trial.log"
            continue
        fi
        if [ "$PASS" = 1 ]; then
            if [ "$agent" = hax ]; then hax_times+=("$ELAPSED"); hax_pass=$((hax_pass+1));
            else omp_times+=("$ELAPSED"); omp_pass=$((omp_pass+1)); fi
            rm -rf "$LASTWORK"
        else
            echo "    kept failing workdir: $LASTWORK"
        fi
    done
done

median() {
    [ "$#" -eq 0 ] && { echo "-"; return; }
    printf '%s\n' "$@" | sort -n | awk '{a[NR]=$1} END{
        if (NR%2) print a[(NR+1)/2]; else printf "%.2f\n",(a[NR/2]+a[NR/2+1])/2 }'
}

echo
echo "==================== RESULTS ($TRIALS trials each) ===================="
printf "hax : %d/%d passed, median time-to-success %ss\n" \
    "$hax_pass" "$TRIALS" "$(median "${hax_times[@]:-}")"
printf "omp : %d/%d passed, median time-to-success %ss" \
    "$omp_pass" "$TRIALS" "$(median "${omp_times[@]:-}")"
[ "$omp_tainted" -gt 0 ] && printf "  (%d trial(s) excluded: cloud fallback)" "$omp_tainted"
echo
