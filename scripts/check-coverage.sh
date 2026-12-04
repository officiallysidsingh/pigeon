#!/bin/sh
# The coverage gate: fails unless every statement of the profile was run.
#
# It reads the profile itself rather than `go tool cover -func`, which
# counts only the statements of named functions and so never sees a
# function literal held in a package-level variable. A profile made with
# -coverpkg lists each block once for every test binary, so the counts of
# a block are added up first. A block is "file:start,end statements count".
set -eu

profile="${1:-coverage.out}"
if [ ! -f "$profile" ]; then
    echo "coverage profile not found: $profile" >&2
    exit 2
fi

# The header line and the test-support packages are not counted.
awk '
    NR == 1 { next }
    /\/internal\/rpc\/rpctest\// || /\.pb\.go:/ { next }
    {
        statements[$1] = $2
        hits[$1] += $3
    }
    END {
        for (block in statements) {
            total += statements[block]
            if (hits[block] > 0) {
                covered += statements[block]
            } else if (statements[block] > 0) {
                where = block
                sub(/\.[0-9]+,[0-9]+\.[0-9]+$/, "", where) # file:line of file:line.col,line.col
                sub(/^.*\/internal\//, "internal/", where)
                missed[where] += statements[block]
            }
        }
        if (total == 0) {
            print "no statements in the coverage profile" > "/dev/stderr"
            exit 2
        }
        for (where in missed) {
            printf "%s\t%d statement(s) never run\n", where, missed[where] | "sort -t: -k1,1 -k2,2n >&2"
        }
        close("sort -t: -k1,1 -k2,2n >&2")
        # Rounded down, so that it reads 100.0% only when nothing is missed.
        percent = int(covered * 1000 / total) / 10
        printf "total:\t(statements)\t%.1f%%\n", percent
        if (covered != total) {
            printf "\n%d of %d statements never run (want 100.0%%)\n", total - covered, total > "/dev/stderr"
            exit 1
        }
    }
' "$profile"
