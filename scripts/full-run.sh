#!/usr/bin/env bash
# Run the full comparison, one trial at a time, with every agent time limit doubled:
#   1. Claude Code on Sonnet and Opus, on your Claude subscription (matrices/subscription.json)
#   2. pi and itsy on a local model under Ollama                    (matrices/ollama-qwen4.json)
# then write one merged report.
#
# Usage: scripts/full-run.sh [tag]
#   tag defaults to full-YYYYMMDD. Run folders are runs/<tag>-claude and runs/<tag>-local.
#   Running again with the same tag resumes: scored trials are skipped.
#
# Needs CLAUDE_CODE_OAUTH_TOKEN (from `claude setup-token`) unless SKIP_CLAUDE=1, and
# OLLAMA_URL (e.g. http://gpu-box.lan:11434) unless SKIP_LOCAL=1.
# Env overrides: SCALE (default 2), TRIALS (default: each matrix's own),
#   CASES (comma-separated case ids; default the matrix's),
#   LOCAL_MATRIX (default matrices/ollama-qwen4.json), SKIP_CLAUDE=1, SKIP_LOCAL=1.
#   HELIOS_MATRIX and SKIP_HELIOS are accepted as older names for the last two.
set -uo pipefail

cd "$(dirname "$0")/.."

tag=${1:-full-$(date +%Y%m%d)}
scale=${SCALE:-2}
local_matrix=${LOCAL_MATRIX:-${HELIOS_MATRIX:-matrices/ollama-qwen4.json}}
skip_local=${SKIP_LOCAL:-${SKIP_HELIOS:-}}
log=runs/$tag.log
mkdir -p runs

say() { printf '%s  %s\n' "$(date +%H:%M:%S)" "$*" | tee -a "$log"; }

# --- preflight: fail before hours of work, not during them -----------------------
if [ -z "${SKIP_CLAUDE:-}" ] && [ -z "${CLAUDE_CODE_OAUTH_TOKEN:-}" ]; then
    echo "CLAUDE_CODE_OAUTH_TOKEN is not set: run 'claude setup-token' and export the token (or SKIP_CLAUDE=1)" >&2
    exit 1
fi
if [ -z "$skip_local" ]; then
    if [ -z "${OLLAMA_URL:-}" ]; then
        echo "OLLAMA_URL is not set: point it at your Ollama server, e.g. http://gpu-box.lan:11434 (or SKIP_LOCAL=1)" >&2
        exit 1
    fi
    ollama=${OLLAMA_URL%/}
    local_model=$(jq -r '.models[].id' "$local_matrix")
    if ! curl -fsS -m 10 "$ollama/api/tags" | jq -e --arg m "$local_model" '.models[] | select(.name == $m)' >/dev/null; then
        echo "Ollama at $ollama is unreachable or does not serve $local_model (or SKIP_LOCAL=1)" >&2
        exit 1
    fi
fi
make build >/dev/null || exit 1

trials_arg=()
[ -n "${TRIALS:-}" ] && trials_arg=(--trials "$TRIALS")
[ -n "${CASES:-}" ] && trials_arg+=(--cases "$CASES")

# run_matrix <matrix> <run id>: resumes if the run folder already exists.
run_matrix() {
    local matrix=$1 id=$2 resume=()
    [ -d "runs/$id" ] && resume=(--resume)
    say "start $id ($matrix, timeout scale $scale${resume:+, resuming})"
    ./bin/agentbench run -m "$matrix" --id "$id" -j 1 --timeout-scale "$scale" \
        "${trials_arg[@]}" "${resume[@]}" 2>&1 | tee -a "$log"
    local rc=${PIPESTATUS[0]}
    say "end   $id (exit $rc)"
    return "$rc"
}

failed=0
runs=()
started=$(date +%s)

if [ -z "${SKIP_CLAUDE:-}" ]; then
    run_matrix matrices/subscription.json "$tag-claude" || failed=1
    runs+=("runs/$tag-claude")
fi

if [ -z "$skip_local" ]; then
    # Load the model before the first trial, so loading it is not charged to whichever
    # agent happens to go first.
    say "warming $local_model on $ollama"
    curl -fsS -m 600 "$ollama/api/generate" \
        -d "$(jq -n --arg m "$local_model" '{model:$m, prompt:"ok", stream:false, options:{num_predict:1}}')" \
        >/dev/null || say "warm-up failed; continuing (the first trial will include the model load)"
    run_matrix "$local_matrix" "$tag-local" || failed=1
    runs+=("runs/$tag-local")
fi

if [ ${#runs[@]} -gt 0 ]; then
    ./bin/agentbench report -o "runs/$tag-report.md" --title "agentbench $tag" "${runs[@]}"
    say "merged report: runs/$tag-report.md"
fi
say "total $(( ($(date +%s) - started) / 60 )) min, log: $log"
exit "$failed"
