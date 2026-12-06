#!/usr/bin/env bash
# Prints "TAG URL" for the newest llama.cpp release that has a file whose name ends in $1,
# e.g. ./llama-asset.sh -bin-win-vulkan-x64.zip
# (Not every llama.cpp release carries every build, so the newest one isn't always enough.)
set -euo pipefail
suffix="$1"
gh api "repos/ggml-org/llama.cpp/releases?per_page=30" --jq "
  [ .[] | select(.draft | not)
    | { tag: .tag_name, url: ([ .assets[] | select(.name | endswith(\"$suffix\")) | .browser_download_url ][0]) }
    | select(.url != null) ][0] | \"\(.tag) \(.url)\""
