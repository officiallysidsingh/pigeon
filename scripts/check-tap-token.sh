#!/usr/bin/env bash
# Checks that HOMEBREW_TAP_TOKEN may push to a repository on GitHub.
# It makes the request that `git push` starts with, and pushes nothing.
# Usage: HOMEBREW_TAP_TOKEN=... scripts/check-tap-token.sh <repository URL>
set -euo pipefail

repo="${1:?usage: check-tap-token.sh <repository URL>}"
token="${HOMEBREW_TAP_TOKEN:-}"

fail() {
    echo "::error::$1"
    exit 1
}

renew="Create or renew the token, update the secret, then re-run this workflow (see docs/development.md, Releasing)."

if [ -z "$token" ]; then
    fail "The HOMEBREW_TAP_TOKEN secret is empty or missing. $renew"
fi
# Anything else would also break the curl configuration below.
if [[ ! "$token" =~ ^[A-Za-z0-9_]+$ ]]; then
    fail "The HOMEBREW_TAP_TOKEN secret has a space, a line break or another character that no token has. $renew"
fi

# The token goes in on standard input: a command line can be seen by other
# processes. --disable keeps a .curlrc out of it.
status="$(printf 'user = "x-access-token:%s"\n' "$token" |
    curl --disable --config - --silent --output /dev/null --write-out '%{http_code}' \
        --max-time 20 --retry 3 --retry-connrefused \
        "$repo/info/refs?service=git-receive-pack")" || true

case "$status" in
    200) echo "HOMEBREW_TAP_TOKEN may push to $repo." ;;
    401) fail "GitHub does not accept HOMEBREW_TAP_TOKEN (401): it has expired or was revoked. $renew" ;;
    403 | 404) fail "HOMEBREW_TAP_TOKEN may not push to $repo ($status): it needs Contents read and write access to it. $renew" ;;
    000) fail "GitHub did not answer, so HOMEBREW_TAP_TOKEN could not be checked. Re-run this workflow." ;;
    *) fail "GitHub answered $status, so HOMEBREW_TAP_TOKEN could not be checked. Re-run this workflow." ;;
esac
