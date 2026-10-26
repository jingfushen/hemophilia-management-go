#!/usr/bin/env bash
# Builds the deployment binaries for the Go service.
#
# The primary target is a static linux/amd64 binary used by scripts/deploy-start.sh
# (the WSL launcher command). Windows binaries are rebuilt as well so the
# existing bin/*.exe files stay in sync with the source tree.
#
# This machine's Go toolchain is the Windows build at
# <project-start>/.tooling/go/bin/go.exe, so cross-compilation is driven
# through cmd.exe. Set HEMOPHILIA_GO_WIN to point at another go.exe.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RUNTIME_BIN="$ROOT/.runtime/bin"
WINDOWS_BIN="$ROOT/bin"
mkdir -p "$RUNTIME_BIN" "$WINDOWS_BIN"

COMMANDS=(
  "server:./cmd/server"
  "migrate:./cmd/migrate"
  "seed:./cmd/seed"
)

build_with_native_go() {
  local name=$1 pkg=$2 goos=$3 out=$4
  echo "building $goos/$name -> $out"
  ( cd "$ROOT" && CGO_ENABLED=0 GOOS="$goos" GOARCH=amd64 go build -trimpath -o "$out" "$pkg" )
}

if command -v go >/dev/null 2>&1 && [ "$(go env GOOS 2>/dev/null || true)" != "windows" ]; then
  for entry in "${COMMANDS[@]}"; do
    name="${entry%%:*}"
    pkg="${entry#*:}"
    build_with_native_go "$name" "$pkg" linux "$RUNTIME_BIN/hemophilia-$name"
  done
  exit 0
fi

GO_WIN="${HEMOPHILIA_GO_WIN:-/mnt/d/project-start/.tooling/go/bin/go.exe}"
if [ ! -f "$GO_WIN" ]; then
  echo "Go toolchain not found: $GO_WIN" >&2
  echo "Set HEMOPHILIA_GO_WIN to a go.exe path, or install Go in PATH." >&2
  exit 1
fi
CMD_EXE="/mnt/c/Windows/System32/cmd.exe"
if [ ! -x "$CMD_EXE" ]; then
  CMD_EXE="cmd.exe"
fi
GO_WIN_NATIVE="$(wslpath -w "$GO_WIN")"

run_win_go() {
  local goos=$1 out=$2 pkg=$3
  # Pass a project-relative output path: the project directory contains
  # Chinese characters and quoting a Windows absolute path through cmd /c is
  # both unnecessary and fragile here.
  local out_rel="${out#"$ROOT"/}"
  ( cd "$ROOT" && "$CMD_EXE" /c "set GOOS=$goos&& set GOARCH=amd64&& set CGO_ENABLED=0&& $GO_WIN_NATIVE build -trimpath -o $out_rel $pkg" )
}

for entry in "${COMMANDS[@]}"; do
  name="${entry%%:*}"
  pkg="${entry#*:}"
  echo "building linux/$name -> $RUNTIME_BIN/hemophilia-$name"
  run_win_go linux "$RUNTIME_BIN/hemophilia-$name" "$pkg"
  echo "building windows/$name -> $WINDOWS_BIN/hemophilia-$name.exe"
  run_win_go windows "$WINDOWS_BIN/hemophilia-$name.exe" "$pkg"
done

chmod +x "$RUNTIME_BIN"/hemophilia-*
echo "build complete"
