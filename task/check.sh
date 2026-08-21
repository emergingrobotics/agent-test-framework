#!/bin/sh
# Success oracle. Argument: the working directory an agent ran in.
# Exit 0 (pass) iff `python3 pi.py` prints pi to 50 decimal places matching the
# reference. Both truncation and correct round-half-up of the 50th digit are
# accepted, so a mathematically correct program is not failed on a rounding
# convention.
set -eu

workdir=$1
prog="$workdir/pi.py"

# Truncated and rounded 50-decimal references. Pi's 51st digit is 5, so a
# program that rounds at 50 places ends in ...11 rather than ...10.
ref_trunc="3.14159265358979323846264338327950288419716939937510"
ref_round="3.14159265358979323846264338327950288419716939937511"

if [ ! -f "$prog" ]; then
    echo "FAIL: pi.py not created" >&2
    exit 1
fi

# Run the produced program hermetically; capture only stdout, first line only.
out=$(cd "$workdir" && python3 pi.py 2>/dev/null | head -n1 | tr -d '[:space:]') || {
    echo "FAIL: pi.py did not run cleanly" >&2
    exit 1
}

if [ "$out" = "$ref_trunc" ] || [ "$out" = "$ref_round" ]; then
    exit 0
fi

echo "FAIL: got [$out]" >&2
echo "  want [$ref_trunc] (or rounded ...11)" >&2
exit 1
