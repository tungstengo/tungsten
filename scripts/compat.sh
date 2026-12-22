#!/usr/bin/env bash
# Moves every module to one Laravel for Go version, to see whether Tungsten
# still builds and passes on it: the nightly compatibility job runs it, and
# so can you before upgrading (it edits go.mod and go.sum; git checkout to undo).
#
#   scripts/compat.sh            # the newest published version, betas included
#   scripts/compat.sh v0.4.0     # a given one
set -euo pipefail
cd "$(dirname "$0")/.."

version="${1:-}"
if [ -z "$version" ]; then
	# Outside the workspace, so the answer is the proxy's, not a module's.
	version="$(cd "$(mktemp -d)" && GOWORK=off go list -m -versions go.laravel.com | tr ' ' '\n' | tail -n 1)"
fi
pinned="$(cd admin && go list -m -f '{{.Version}}' go.laravel.com)"
echo "Laravel for Go: pinned ${pinned}, testing ${version}"
if [ -n "${GITHUB_OUTPUT:-}" ]; then
	{ echo "version=${version}"; echo "pinned=${pinned}"; } >> "$GITHUB_OUTPUT"
fi

for m in admin demo-app examples/shop examples/gallery examples/hotel examples/plugin-starter plugins/*; do
	(cd "$m" && go mod edit -require="go.laravel.com@${version}" && GOWORK=off go mod tidy)
done
