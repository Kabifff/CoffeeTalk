#!/usr/bin/env bash
# Prints "TAG URL" for the newest release of GitHub repo $1 that has a file whose name ends in $2,
# e.g. ./release-asset.sh ggml-org/llama.cpp -bin-win-vulkan-x64.zip
# (Not every release carries every build, so the newest one isn't always enough.)
set -euo pipefail
repo="$1"
suffix="$2"
gh api "repos/$repo/releases?per_page=30" --jq "
  [ .[] | select(.draft | not) | select(.prerelease | not)
    | { tag: .tag_name, url: ([ .assets[] | select(.name | endswith(\"$suffix\")) | .browser_download_url ][0]) }
    | select(.url != null) ][0] | \"\(.tag) \(.url)\""
