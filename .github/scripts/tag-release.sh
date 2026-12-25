#!/usr/bin/env bash
# Tags the checked-out commit as a release: tag-release.sh 0.6.4
#
# F-Droid builds the app from the release tags and reads the version from
# android/version.properties there, so when that file doesn't say this version yet, the tag points to
# one more commit that sets it. Only the tag is pushed: the rules protecting the branches don't let
# the workflow push to them, so that commit isn't on main.
# Running it again after a release that stopped halfway is fine.
set -euo pipefail

v="$1"
IFS=. read -r a b c <<< "$v"
code=$(( a * 100000 + b * 1000 + c * 10 ))
file=android/version.properties
sed -i -e "s/^versionName=.*/versionName=$v/" -e "s/^versionCode=.*/versionCode=$code/" "$file"
[[ "$(grep -E '^version(Name|Code)=' "$file")" == "versionName=$v"$'\n'"versionCode=$code" ]] || { echo "::error::Couldn't set the version in $file"; exit 1; }
if ! git diff --quiet -- "$file"; then
  git -c user.name="github-actions[bot]" -c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
    commit -q -m "CoffeeTalk $v" -- "$file"
fi

if [[ -n "$(git ls-remote origin "refs/tags/v$v")" ]]; then
  git fetch -q --no-tags --depth=1 origin "refs/tags/v$v"
  if ! git diff --quiet HEAD FETCH_HEAD; then
    echo "::error::The tag v$v is already there, with different code"; exit 1
  fi
  echo "v$v is already tagged"
else
  git push -q origin "HEAD:refs/tags/v$v"
  echo "Tagged $(git rev-parse HEAD) as v$v"
fi
