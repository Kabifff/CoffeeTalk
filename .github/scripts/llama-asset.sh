#!/usr/bin/env bash
# Prints "TAG URL" for the newest llama.cpp release that has a file whose name ends in $1,
# e.g. ./llama-asset.sh -bin-win-vulkan-x64.zip
set -euo pipefail
exec bash "$(dirname "$0")/release-asset.sh" ggml-org/llama.cpp "$1"
