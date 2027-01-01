#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C
unset TAR_OPTIONS GZIP

fail() {
  printf 'awtc: %s\n' "$*" >&2
  exit 1
}

main() {
  local version='' dir='' os arch part path='' file base expected actual
  while (( $# )); do
    [[ $# -ge 2 && -n $2 ]] || fail 'expected --version vX.Y.Z [--bin-dir /absolute/path]'
    case $1 in
      --version) [[ -z $version ]] || fail 'duplicate version'; version=$2 ;;
      --bin-dir) [[ -z $dir ]] || fail 'duplicate bin directory'; dir=$2 ;;
      *) fail "unknown option: $1" ;;
    esac
    shift 2
  done
  [[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail 'expected --version vX.Y.Z'
  case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail 'expected macOS or Linux' ;;
  esac
  case $(uname -m) in
    x86_64|amd64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) fail 'expected amd64 or arm64' ;;
  esac

  dir=${dir:-${HOME:?}/.local/bin}
  [[ $dir == /* && $dir != *$'\n'* ]] || fail 'use an absolute --bin-dir'
  local -a parts
  IFS=/ read -r -a parts <<< "$dir"
  for part in "${parts[@]}"; do
    [[ $part != .. ]] || fail "unsafe --bin-dir"
    path=$path/$part
    [[ ! -L $path ]] || fail "symlink in destination: $path"
  done
  mkdir -p "$dir"
  [[ ! -e $dir/awtc && ! -L $dir/awtc ]] ||
    fail "$dir/awtc already exists. Choose a fresh --bin-dir for upgrades."

  stage=$(mktemp -d "$dir/.awtc-XXXXXXXX")
  trap 'rm -rf "$stage"' EXIT
  trap 'exit 1' HUP INT TERM
  file=awtc_${os}_${arch}.tar.gz
  base=https://github.com/k4zy/android-worktree-cache/releases/download/$version
  curl -q -fsSL --proto '=https' --proto-redir '=https' -o "$stage/sums" "$base/SHA256SUMS"
  expected=$(awk -v file="$file" '
    length($1) != 64 || $1 !~ /^[0-9a-f]+$/ || $2 !~ /^[A-Za-z0-9_.-]+$/ ||
      $0 != ($1 "  " $2) || seen[$2]++ { exit 1 }
    $2 == file { print $1 }
    END { if (seen[file] != 1) exit 1 }
  ' "$stage/sums") || fail 'invalid, missing or duplicate checksum'
  curl -q -fsSL --proto '=https' --proto-redir '=https' -o "$stage/archive" "$base/$file"
  if command -v sha256sum >/dev/null; then
    actual=$(sha256sum < "$stage/archive")
  else
    actual=$(shasum -a 256 < "$stage/archive")
  fi
  [[ ${actual%% *} == "$expected" ]] || fail 'archive checksum mismatch'

  # Check names separately from verbose output, whose metadata varies by tar.
  tar -tzf "$stage/archive" > "$stage/names" 2> "$stage/warnings"
  [[ ! -s $stage/warnings ]] || fail 'tar reported an unsafe or invalid archive'
  awk 'NR > 2 || ($0 != "awtc" && $0 != "LICENSE") || seen[$0]++ { exit 1 }
       END { if (NR != 2) exit 1 }' "$stage/names" || fail 'expected only awtc and LICENSE'
  tar -tvzf "$stage/archive" | awk '
    !/^-/ || / link to / { exit 1 }
    END { if (NR != 2) exit 1 }
  ' || fail 'expected two regular files'
  tar -xOzf "$stage/archive" awtc > "$stage/awtc"
  [[ -s $stage/awtc ]] || fail 'empty binary'
  chmod 755 "$stage/awtc"
  # Linking into the directory publishes atomically without replacing awtc.
  ln "$stage/awtc" "$dir/"
  printf 'Installed awtc %s at %s/awtc\n' "$version" "$dir"
}

main "$@"
