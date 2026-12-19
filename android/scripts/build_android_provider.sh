#!/usr/bin/env bash
# Builds the Go provider (cmd/provider) for Android arm64 and puts it where the app expects it,
# as app/src/main/jniLibs/arm64-v8a/libprovider.so. Run from anywhere; needs only Go.
#
#   android/scripts/build_android_provider.sh
#
# GOOS=linux with CGO off gives a static binary Android can run. The vyoandroid tag turns on the
# provider's Android DNS fallback (cmd/provider/dns_vyoandroid.go).
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd -- "$SCRIPT_DIR/../.." && pwd)"
OUT="${1:-$SCRIPT_DIR/../app/src/main/jniLibs/arm64-v8a/libprovider.so}"
mkdir -p "$(dirname "$OUT")"
cd "$REPO"
echo "Building provider for Android arm64 ..."
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -tags vyoandroid -trimpath -ldflags '-s -w' -o "$OUT" ./cmd/provider
echo "Built $OUT"
