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

bash scripts/third-party-notices.sh ./cmd/dredge-probe Syft > dist/THIRD_PARTY_NOTICES.txt

for arch in amd64 arm64; do
  binary="dist/dredge-probe-linux-$arch"
  GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=true \
    -ldflags="-s -w -X github.com/Miklakapi/dredge/internal/version.releaseVersion=$tag" \
    -o "$binary" ./cmd/dredge-probe

  # The stage of the Dockerfile, so it is the same Syft as in the image of dredge.
  docker buildx build --quiet --platform "linux/$arch" --target syft --output "dist/syft-$arch" .

  bash scripts/build-deb.sh "$version" "$arch" "$binary" "dist/syft-$arch/syft"
  rm -r "$binary" "dist/syft-$arch"
done
cd dist
sha256sum dredge-probe_*.deb > SHA256SUMS
