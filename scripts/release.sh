#!/usr/bin/env bash
set -euo pipefail
export CGO_ENABLED=0 GOTOOLCHAIN=local LC_ALL=C COPYFILE_DISABLE=1
version=${1:?expected vX.Y.Z}
out=${2:?expected a new output directory}
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
mkdir "$out"
out=$(cd "$out" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
native=$(go env GOOS)_$(go env GOARCH)
cp LICENSE "$stage/"
chmod 644 "$stage/LICENSE"
for target in {darwin,linux}_{amd64,arm64}; do
  archive="$out/awtc_$target.tar.gz"
  GOOS=${target%_*} GOARCH=${target#*_} go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X main.version=$version" -o "$stage/awtc" .
  chmod 755 "$stage/awtc"
  TZ=UTC touch -t 200001010000 "$stage/awtc" "$stage/LICENSE"
  set --
  if [[ $(uname) == Linux ]]; then
    set -- --owner=0 --group=0 --numeric-owner
  fi
  tar -cf - "$@" -C "$stage" awtc LICENSE | gzip -n > "$archive"
  [[ $(tar -tzf "$archive") == $'awtc\nLICENSE' ]]
  mkdir "$stage/$target"
  tar -xzf "$archive" -C "$stage/$target"
  cmp "$stage/$target/LICENSE" LICENSE
  cmp "$stage/$target/awtc" "$stage/awtc"
  test -x "$stage/$target/awtc"
done
"$stage/$native/awtc" --help
test "$("$stage/$native/awtc" --version)" = "$version"
cp install.sh "$out/"
cd "$out"
shasum -a 256 install.sh *.tar.gz > SHA256SUMS
shasum -a 256 -c SHA256SUMS
