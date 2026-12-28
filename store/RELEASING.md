# Releasing CoffeeTalk, and F-Droid

## A release

1. Optional: add `fastlane/metadata/android/en-US/changelogs/<versionCode>.txt` (500 characters at
   most), which F-Droid shows as "What's new". The version code is worked out from the version:
   major × 100000 + minor × 1000 + patch × 10, so 0.6.1 is `6010` and 0.7.0 is `7000`.
2. Open **Actions → Build → Run workflow** and type the version, such as `0.6.1`.

The workflow builds everything, then writes the version into `android/version.properties` in a commit
called "CoffeeTalk 0.6.1", tags that commit `v0.6.1` and publishes the release. Only the tag is
pushed, because the rules protecting the branches refuse the workflow's pushes: the commit isn't on
`main`, where the file keeps an older version. That's fine, as every build is told its version. If a
build fails, nothing is tagged: fix it and run the workflow again. If the `release` job fails after
tagging, use **Re-run failed jobs**.

Pushing a tag yourself works too, but only if `android/version.properties` in that commit already
says the same version (the workflow stops if it doesn't).

F-Droid reads the version from `android/version.properties` in each new tag, builds the F-Droid
edition from it, and publishes it a day or two later. Nothing else is needed for updates.

## The F-Droid edition

`-Pkp.fdroid=true` builds the phone app without the parts F-Droid doesn't allow:

| GitHub edition | F-Droid edition |
| --- | --- |
| Watch link (Wear OS Data Layer, Google Play services), in `android/app/src/github` and `android/app/github.gradle` | Left out: `android/app/src/fdroid` stands in, and the start screen hides the watch buttons. The Wear OS app isn't on F-Droid; with an F-Droid phone it's installed from GitHub Releases and signed in on the watch with a link code (README, Galaxy Watch). |
| Updates itself from GitHub Releases (`REQUEST_INSTALL_PACKAGES`) | F-Droid updates it; the start screen says so. |
| ONNX Runtime and PDF.js WebAssembly in `web/static/vendor` (prebuilt) | F-Droid's recipe deletes them. The wake word then runs on `web/static/onnx-lite.js` (plain JavaScript, checked against ONNX Runtime by `web/tests/onnx-lite.test.js`), and PDF.js uses its JavaScript decoders for JPEG 2000 and JBIG2 pictures. Mermaid is unpacked from its `.gz`. |

Both editions build the CoffeeTalk server, llama.cpp and whisper.cpp from source with
`android/native/build-native.sh`, at the versions in `android/native/versions.env`. The Build
workflow checks on every push that the F-Droid edition builds and has no Google Play services code.

When you change `android/native/versions.env`, change the `llama.cpp@…` and `whisper.cpp@…` lines
under `srclibs` in the F-Droid recipe the same way (in fdroiddata once the app is listed there),
and the `go@…` line when `go.mod` needs a newer Go. Otherwise F-Droid keeps building the older
ones (the build log says so).

## Submitting to F-Droid

Files in this folder:
- `fdroid/org.coffeetalk.app.yml`: the build recipe.
- `fdroid/srclibs/llama.cpp.yml`: llama.cpp's source, which fdroiddata doesn't have yet.

Store text and the icon are in `fastlane/metadata/android/en-US/`; F-Droid reads them from the repo.

1. Make the first release after this change (for example `0.6.1`). If its version isn't 0.6.1,
   change `versionName`, `versionCode`, `commit`, `CurrentVersion` and `CurrentVersionCode` in the
   recipe to match, and rename `changelogs/6010.txt`.
2. On GitLab, fork https://gitlab.com/fdroid/fdroiddata, then copy `fdroid/org.coffeetalk.app.yml`
   to `metadata/org.coffeetalk.app.yml` and `fdroid/srclibs/llama.cpp.yml` to `srclibs/llama.cpp.yml`.
3. Commit with the message `New App: org.coffeetalk.app` and open a merge request. Its pipeline
   runs F-Droid's checks and a test build; answer the reviewers' questions in the merge request.

Things reviewers may ask about:
- The `sudo` lines install Go from Debian's trixie-backports to build Go itself (the `go` srclib);
  they may change them to suit F-Droid's build server.
- F-Droid asks for apps to have been developed in public for about six months, so a submission
  before mid-2027 may be asked to wait.
- Model downloads on the phone come from Hugging Face; reviewers decide whether that needs a
  "non-free network service" note. The phone app also works with no downloads at all, as a client
  of your own CoffeeTalk computer.
