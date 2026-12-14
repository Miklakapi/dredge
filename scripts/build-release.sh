#!/usr/bin/env bash
# Builds the packages of dredge-probe. The image of dredge is built by the Dockerfile.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

tag="${1:?Usage: build-release.sh vX.Y.Z}"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Use a stable vX.Y.Z tag.' >&2; exit 1; }
test "$(git rev-parse "refs/tags/$tag^{commit}")" = "$(git rev-parse HEAD)"
version="${tag#v}"
export CGO_ENABLED=0 GOOS=linux
export SOURCE_DATE_EPOCH="$(git show -s --format=%ct HEAD)"
rm -rf dist
mkdir -p dist

# The same Syft as in the image of dredge.
syft_image="$(awk '/ AS syft$/ { print $2 }' Dockerfile)"

bash scripts/third-party-notices.sh ./cmd/dredge-probe Syft > dist/THIRD_PARTY_NOTICES.txt

for arch in amd64 arm64; do
  binary="dist/dredge-probe-linux-$arch"
  GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=true \
    -ldflags="-s -w -X github.com/Miklakapi/dredge/internal/version.releaseVersion=$tag" \
    -o "$binary" ./cmd/dredge-probe

  docker pull --quiet --platform "linux/$arch" "$syft_image"
  container="$(docker create --platform "linux/$arch" "$syft_image")"
  docker cp "$container:/syft" "dist/syft-$arch"
  docker rm "$container" >/dev/null

  bash scripts/build-deb.sh "$version" "$arch" "$binary" "dist/syft-$arch"
  rm "$binary" "dist/syft-$arch"
done
cd dist
sha256sum dredge-probe_*.deb > SHA256SUMS
