#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Kabifff and the CoffeeTalk contributors
#
# Builds the programs the Android app runs, from source, into app/src/main/jniLibs/arm64-v8a:
#   libcoffeetalk.so      the CoffeeTalk server (Go)
#   libllama_server.so    llama.cpp's server, with the lib*.so files it loads (one CPU library per
#                         generation of ARM processor; llama.cpp picks the best one at run time)
#   libwhisper_server.so  whisper.cpp's server, for speech recognition
# GitHub Actions and F-Droid both build the app with this script, from the versions pinned in
# versions.env, so their APKs hold the same programs.
#
# Usage:  android/native/build-native.sh [go] [llama] [whisper]     (no names: all three)
#
# Needs Go (the version in go.mod), CMake, make, git and the Android NDK, found from
# ANDROID_NDK_HOME, ANDROID_NDK_ROOT or ANDROID_NDK, or the newest one in $ANDROID_HOME/ndk.
# LLAMA_CPP_DIR and WHISPER_CPP_DIR can point at source checkouts that are already there (F-Droid
# passes its srclibs). Without them, the pinned versions are cloned into android/native/build/src.
# KP_VERSION sets the version the server reports; it defaults to the one in android/version.properties.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
android="$(dirname "$here")"
root="$(dirname "$android")"
work="$here/build"
out="$android/app/src/main/jniLibs/arm64-v8a"
api=28 # llama.cpp's Android build needs Android 9 or newer (the app's minSdk)
jobs="${JOBS:-$(nproc 2>/dev/null || echo 2)}"

# shellcheck source=versions.env
source "$here/versions.env"

parts=("$@")
[ ${#parts[@]} -eq 0 ] && parts=(go llama whisper)
wants() { local p; for p in "${parts[@]}"; do [ "$p" = "$1" ] && return 0; done; return 1; }

find_ndk() {
  local d
  for d in "${ANDROID_NDK_HOME:-}" "${ANDROID_NDK_ROOT:-}" "${ANDROID_NDK:-}"; do
    if [ -n "$d" ] && [ -f "$d/build/cmake/android.toolchain.cmake" ]; then echo "$d"; return; fi
  done
  for d in "${ANDROID_HOME:-}" "${ANDROID_SDK_ROOT:-}"; do
    if [ -n "$d" ] && [ -d "$d/ndk" ]; then
      d="$(ls -d "$d"/ndk/*/ 2>/dev/null | sort -V | tail -1)"
      if [ -n "$d" ] && [ -f "$d/build/cmake/android.toolchain.cmake" ]; then echo "${d%/}"; return; fi
    fi
  done
  echo "Couldn't find the Android NDK. Set ANDROID_NDK_HOME to its folder." >&2
  exit 1
}

# Uses the checkout in $1 if given, else clones the pinned tag. Either way, checks its commit.
source_dir() {
  local given="$1" name="$2" url="$3" tag="$4" commit="$5" dir
  if [ -n "$given" ]; then
    dir="$given"
  else
    dir="$work/src/$name-$tag"
    if [ ! -d "$dir/.git" ]; then
      rm -rf "$dir"
      git clone --quiet --depth 1 --branch "$tag" "$url" "$dir" >&2
    fi
  fi
  local head
  head="$(git -C "$dir" rev-parse HEAD 2>/dev/null || echo unknown)"
  if [ "$head" != "$commit" ]; then
    if [ -n "$given" ]; then
      echo "Note: $name in $dir is at $head, not $tag ($commit) from versions.env." >&2
    else
      echo "$name $tag should be commit $commit, but the clone is $head. Stopping." >&2
      exit 1
    fi
  fi
  echo "$dir"
}

version() {
  if [ -n "${KP_VERSION:-}" ]; then echo "${KP_VERSION#v}"; return; fi
  sed -n 's/^versionName=//p' "$android/version.properties"
}

mkdir -p "$out" "$work"

if wants go; then
  v="$(version)"
  echo "Building the CoffeeTalk server $v (Go)"
  (cd "$root" && CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -tags notailscale -trimpath -buildvcs=false \
    -ldflags "-s -w -buildid= -X github.com/Kabifff/CoffeeTalk/internal/config.Version=$v" \
    -o "$out/libcoffeetalk.so" ./cmd/coffeetalk)
fi

if wants llama || wants whisper; then
  ndk="$(find_ndk)"
  toolchain="$ndk/build/cmake/android.toolchain.cmake"
  strip="$(ls "$ndk"/toolchains/llvm/prebuilt/*/bin/llvm-strip | head -1)"
  android_args=(-DCMAKE_TOOLCHAIN_FILE="$toolchain" -DANDROID_ABI=arm64-v8a -DANDROID_PLATFORM="android-$api"
    -DCMAKE_BUILD_TYPE=Release)
fi

if wants llama; then
  src="$(source_dir "${LLAMA_CPP_DIR:-}" llama.cpp https://github.com/ggml-org/llama.cpp "$LLAMA_CPP_VERSION" "$LLAMA_CPP_COMMIT")"
  b="$work/llama"
  echo "Building llama.cpp $LLAMA_CPP_VERSION from $src"
  # The same switches as llama.cpp's own Android release, without the parts CoffeeTalk doesn't use
  # (llama-server's built-in web page, HTTPS, RPC and llama-connect), so nothing is downloaded.
  cmake -S "$src" -B "$b" "${android_args[@]}" \
    -DCMAKE_INSTALL_RPATH='$ORIGIN' -DCMAKE_BUILD_WITH_INSTALL_RPATH=ON \
    -DGGML_BACKEND_DL=ON -DGGML_NATIVE=OFF -DGGML_CPU_ALL_VARIANTS=ON -DGGML_OPENMP=OFF \
    -DLLAMA_BUILD_TESTS=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_TOOLS=ON -DLLAMA_BUILD_SERVER=ON \
    -DLLAMA_BUILD_APP=OFF -DLLAMA_BUILD_UI=OFF -DLLAMA_USE_PREBUILT_UI=OFF -DLLAMA_OPENSSL=OFF \
    -DLLAMA_CONNECT=OFF -DGGML_RPC=OFF >/dev/null
  # The CPU libraries are loaded at run time, so the server target doesn't pull them in by itself.
  mapfile -t cpus < <(cmake --build "$b" --target help | sed -n 's/^\.\.\. \(ggml-cpu-[^ ]*\).*/\1/p')
  cmake --build "$b" -j "$jobs" --target llama-server "${cpus[@]}"
  bin="$b/bin"
  test -f "$bin/llama-server"
  rm -f "$out"/libllama*.so "$out"/libggml*.so "$out"/libmtmd*.so
  cp "$bin/llama-server" "$out/libllama_server.so"
  libs=("$out/libllama_server.so")
  for f in "$bin"/lib*.so; do cp "$f" "$out/"; libs+=("$out/$(basename "$f")"); done
  "$strip" --strip-unneeded "${libs[@]}"
fi

if wants whisper; then
  src="$(source_dir "${WHISPER_CPP_DIR:-}" whisper.cpp https://github.com/ggml-org/whisper.cpp "$WHISPER_CPP_VERSION" "$WHISPER_CPP_COMMIT")"
  b="$work/whisper"
  echo "Building whisper.cpp $WHISPER_CPP_VERSION from $src"
  cmake -S "$src" -B "$b" "${android_args[@]}" \
    -DBUILD_SHARED_LIBS=OFF -DGGML_OPENMP=OFF -DGGML_NATIVE=OFF \
    -DWHISPER_BUILD_EXAMPLES=ON -DWHISPER_BUILD_SERVER=ON -DWHISPER_BUILD_TESTS=OFF -DWHISPER_SDL2=OFF >/dev/null
  cmake --build "$b" -j "$jobs" --target whisper-server
  bin="$(find "$b" -name whisper-server -type f | head -1)"
  test -n "$bin"
  "$strip" --strip-unneeded -o "$out/libwhisper_server.so" "$bin"
fi

ls -la "$out"
