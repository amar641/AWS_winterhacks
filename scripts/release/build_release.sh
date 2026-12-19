#!/usr/bin/env bash
# Builds everything the join page offers for download, into dist/ (the folder the coordinator
# serves at /join/download/<file>):
#
#   provider-<os>-<arch>[.exe]      PC provider: windows-amd64, linux-amd64, linux-arm64, macos-amd64, macos-arm64
#   client-<os>-<arch>[.exe]        data owner CLI
#   relay-<os>-<arch>[.exe]         relay node, for people running their own network
#   vyomanaut-provider-android.apk  the phone app, with --apk (needs the Android SDK and a JDK)
#   SHA256SUMS.txt
#
#   scripts/release/build_release.sh            # Go binaries only (needs only Go)
#   scripts/release/build_release.sh --apk      # also the Android app
#
# Every binary is pure Go (CGO off), so nobody needs a C toolchain. Keep these file names: the
# install scripts and the join page ask for them by name.
set -euo pipefail
REPO="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
DIST="${DIST:-$REPO/dist}"
APK=0
[[ "${1:-}" == "--apk" ]] && APK=1
mkdir -p "$DIST"
cd "$REPO"

targets=(windows/amd64/windows-amd64/.exe linux/amd64/linux-amd64/ linux/arm64/linux-arm64/
         darwin/amd64/macos-amd64/ darwin/arm64/macos-arm64/)
for t in "${targets[@]}"; do
  IFS=/ read -r os arch name ext <<<"$t"
  for cmd in provider client relay; do
    echo "building $cmd for $name"
    GOOS=$os GOARCH=$arch CGO_ENABLED=0 go build -trimpath -ldflags '-s -w' -o "$DIST/$cmd-$name$ext" "./cmd/$cmd"
  done
done

if [[ $APK -eq 1 ]]; then
  echo "building the Android app"
  android/scripts/build_android_provider.sh
  (cd android && ./gradlew --no-daemon --quiet assembleDebug)
  cp android/app/build/outputs/apk/debug/app-debug.apk "$DIST/vyomanaut-provider-android.apk"
fi

(cd "$DIST" && rm -f SHA256SUMS.txt && sha256sum -- * > SHA256SUMS.txt)
echo "Done: $(ls "$DIST" | wc -l) files in $DIST"
