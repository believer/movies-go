#!/bin/sh
# Screenshots for a PR: each page in SHOTS at desktop and narrow widths, before
# (a worktree of BASE) and after (this checkout), then a Markdown table of the
# pairs to post with gh pr create|edit --body-file <file> --attach <png>...
# make shots runs it from the checkout root with SHOTS, BASE and E2E_PORT set.
#
# BASE= (empty) skips the before shots, for something new. When BASE's schema
# matches this checkout's, the before shots use this checkout's seed, so rows a
# change adds to show it off appear on both sides.
set -e

: "${SHOTS:?Set SHOTS, e.g. SHOTS='/movie/the-dark-knight-2#Cast, /stats'}"

dir="$PWD/tmp/shots/$(date +%Y%m%d-%H%M%S)"
mkdir -p "$dir"

shoot() {
	make -s -C "$2" e2e-db E2E_PORT="$E2E_PORT" >"$dir/$1.log" 2>&1 ||
		{ cat "$dir/$1.log"; exit 1; }
	SHOTS_LABEL=$1 SHOTS_CHECKOUT=$2 SHOTS_DIR=$dir \
		pnpm exec playwright test -c playwright.shots.config.ts >"$dir/$1.log" 2>&1 ||
		{ cat "$dir/$1.log"; exit 1; }
}

if [ -n "$BASE" ]; then
	git fetch -q
	base=$(mktemp -d)
	trap 'git worktree remove --force "$base"' EXIT
	git worktree add -q --detach "$base" "$BASE"

	if git diff --quiet "$BASE" -- db/schema.sql; then
		cp db/seed.sql "$base/db/seed.sql"
	else
		echo "The schema differs from $BASE: before shots use $BASE's seed" >&2
	fi

	shoot before "$base"
fi

shoot after .

if [ -n "$BASE" ]; then
	echo "| | Before | After |"
	echo "| --- | --- | --- |"
else
	echo "| | After |"
	echo "| --- | --- |"
fi

for after in "$dir"/after-*.png; do
	name=${after#"$dir"/after-}
	name=${name%.png}

	if [ -n "$BASE" ]; then
		echo "| $name | ![Before]($dir/before-$name.png) | ![After]($after) |"
	else
		echo "| $name | ![After]($after) |"
	fi
done
