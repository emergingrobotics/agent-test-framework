#!/usr/bin/env bash
# Build a botbrig image whose itsy comes from a local git ref instead of upstream.
#
#   scripts/build-itsy-image.sh [REF] [TAG]
#
# REF  git ref in $ITSY_DIR to build (default: HEAD)
# TAG  image tag (default: localhost/botbrig:itsy-<ref-slug>)
#
# ITSY_DIR is an itsy checkout (default: ../itsy next to this repo). BASE is the
# botbrig image to build on (default: ghcr.io/gherlein/botbrig:latest).
#
# The build context is a clean `git archive` of REF, so uncommitted edits and the
# multi-GB target/ dir are never sent. itsy is compiled inside the image (matching
# its glibc) as the developer user and replaces the upstream binary in place.
set -euo pipefail

ITSY_DIR=${ITSY_DIR:-$(cd "$(dirname "$0")/../.." && pwd)/itsy}
git -C "$ITSY_DIR" rev-parse --git-dir >/dev/null 2>&1 ||
    { echo "no itsy git checkout at $ITSY_DIR: clone itsy there or set ITSY_DIR" >&2; exit 1; }
BASE=${BASE:-ghcr.io/gherlein/botbrig:latest}
REF=${1:-HEAD}
TAG=${2:-localhost/botbrig:itsy-$(printf '%s' "$REF" | tr -c 'a-zA-Z0-9.-' '-')}

commit=$(git -C "$ITSY_DIR" rev-parse --short "$REF^{commit}")
ctx=$(mktemp -d)
trap 'rm -rf "$ctx"' EXIT

git -C "$ITSY_DIR" archive --format=tar --prefix=src/ "$REF" | tar -x -C "$ctx"

cat > "$ctx/Containerfile" <<EOF
FROM $BASE
USER developer
COPY --chown=developer:developer src /tmp/itsy-src
RUN cd /tmp/itsy-src \\
 && cargo build --release --locked -p itsy \\
 && install -m755 target/release/itsy /home/developer/.local/bin/itsy \\
 && rm -rf /tmp/itsy-src "\${CARGO_HOME}/registry" "\${CARGO_HOME}/git" \\
 && /home/developer/.local/bin/itsy --version
USER root
LABEL org.botbrig.itsy.ref="$REF" org.botbrig.itsy.commit="$commit"
EOF

echo ">> building $TAG from $REF ($commit) on $BASE"
podman build --format docker -t "$TAG" "$ctx"

echo ">> verify: itsy on the agent's PATH is the new build"
podman run --rm --entrypoint bash "$TAG" -lc \
  'command -v itsy; ls -l "$(command -v itsy)"; itsy --version'
podman image inspect "$TAG" --format 'image id: {{.Id}}  commit label: {{index .Labels "org.botbrig.itsy.commit"}}'
