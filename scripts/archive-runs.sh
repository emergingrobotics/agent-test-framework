#!/usr/bin/env bash
# Copy the shareable part of finished runs into results/, for committing.
#
#   scripts/archive-runs.sh DEST RUN_DIR...
#   scripts/archive-runs.sh results/2027-01-my-experiment runs/r1-local runs/r2-local
#
# For each run folder it copies results.jsonl and report.md, plus manifest.json with
# the machine's hostname removed and any host named in HIDE_HOSTS (space-separated)
# replaced by "model-host". Trial folders (transcripts, workspaces, agent state)
# stay behind: they are large and may hold anything the agent printed.
# `agentbench report DEST/*/` regenerates a comparison from the archive.
set -euo pipefail

dest=${1:?usage: archive-runs.sh DEST RUN_DIR...}
shift
[ $# -gt 0 ] || { echo "usage: archive-runs.sh DEST RUN_DIR..." >&2; exit 1; }

hide=$(printf '%s\n' ${HIDE_HOSTS:-} | jq -R . | jq -s .)
for run in "$@"; do
    [ -f "$run/results.jsonl" ] || { echo "$run: no results.jsonl, skipped" >&2; continue; }
    out=$dest/$(basename "$run")
    mkdir -p "$out"
    cp "$run/results.jsonl" "$out/"
    [ -f "$run/report.md" ] && cp "$run/report.md" "$out/"
    jq --argjson hide "$hide" '
        del(.host)
        | .botbrig |= (tostring | sub("^.*/"; ""))
        | walk(if type == "string"
               then reduce $hide[] as $h (.; gsub($h | gsub("\\."; "\\."); "model-host"))
               else . end)
    ' "$run/manifest.json" > "$out/manifest.json"
    echo "archived $run -> $out"
done

if grep -rlE '/home/|/Users/|sk-ant-|OAUTH_TOKEN=' "$dest" 2>/dev/null; then
    echo "check the files above before committing: they mention a home path or a token" >&2
    exit 1
fi
