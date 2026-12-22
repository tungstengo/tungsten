#!/bin/sh
# The panel version a demo built from this repository shows: the newest one
# in CHANGELOG.md, with +main when something unreleased came after it. Run
# in the repository root; the demo images pass it to the linker.
awk '
	{ sub(/\r$/, "") }
	/^## Unreleased/ { unreleased = 1; next }
	/^## / { unreleased = 0 }
	/^## admin\// { sub(/^admin\//, "", $2); print $2 (more ? "+main" : ""); exit }
	unreleased && NF { more = 1 }
' CHANGELOG.md
