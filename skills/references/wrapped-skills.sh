#!/usr/bin/env bash
# Print a read-only folder that holds <repository> at its pinned revision.
# Usage: bash wrapped-skills.sh <repository>
set -euo pipefail

here=$(cd -- "$(dirname -- "$0")" && pwd)
repository=${1:?Usage: wrapped-skills.sh <repository>}
revision=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get(sys.argv[2], ""))' \
  "$here/upstream-pins.json" "$repository")
if [ -z "$revision" ]; then
  printf 'No pin for %s in upstream-pins.json\n' "$repository" >&2
  exit 1
fi

target="${XDG_CACHE_HOME:-$HOME/.cache}/wrapped-skills/$repository@$revision"
if [ -d "$target" ]; then
  printf '%s\n' "$target"
  exit 0
fi

checkout=$(bash "$here/../librarian/checkout.sh" "$repository" --path-only | tail -n 1)
if ! git -C "$checkout" cat-file -e "$revision^{commit}" 2>/dev/null; then
  git -C "$checkout" fetch --quiet origin "$revision"
fi

# Extract beside the target and rename, so an interrupted run never leaves a partial folder.
mkdir -p "$(dirname -- "$target")"
staging=$(mktemp -d "$target.partial.XXXXXX")
trap 'rm -rf -- "$staging"' EXIT
git -C "$checkout" archive "$revision" | tar -x -C "$staging"
mv -- "$staging" "$target"
trap - EXIT
chmod -R a-w "$target"
printf '%s\n' "$target"
