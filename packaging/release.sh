#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 2 || ! $1 =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "Usage: $0 VERSION OUTPUT_DIR (e.g. 0.1.0 dist)" >&2
  exit 2
fi

version=$1
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
mkdir -p -- "$2"
out=$(cd -- "$2" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
export CGO_ENABLED=0 GOTOOLCHAIN=local

cd "$repo/cli"
# Generate the shell scripts with a host binary so cross builds never have to run.
GOOS=$(go env GOHOSTOS) GOARCH=$(go env GOHOSTARCH) \
  go build -mod=readonly -trimpath -buildvcs=false -o "$work/odn-host" .
"$work/odn-host" completions bash > "$work/odn.bash"
"$work/odn-host" completions zsh > "$work/_odn"

for target in x86_64:amd64 aarch64:arm64; do
  arch=${target%:*}
  goarch=${target#*:}
  bundle="$work/$arch"
  mkdir "$bundle"
  GOOS=linux GOARCH="$goarch" \
    go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w' -o "$bundle/odn" .
  install -m644 "$work/odn.bash" "$work/_odn" "$repo/README.md" "$repo/LICENSE" "$bundle/"

  archive="odn-$version-linux-$arch.tar.gz"
  tar -C "$bundle" -czf "$out/$archive" odn odn.bash _odn README.md LICENSE
  (cd "$out" && sha256sum "$archive" > "$archive.sha256")
done
