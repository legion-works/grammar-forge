#!/usr/bin/env bash
# Build the native bridge package for macOS on Apple Silicon:
#   dist/macos/grammarforge-bridge-<version>-macos-arm64.tar.gz
# Go, Rust, and the Xcode command line tools are necessary.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NATIVE_DIR="$ROOT/bridge/native"
OUT_DIR="$ROOT/dist/macos"
DOWNLOAD_DIR="$OUT_DIR/downloads"
# Keep these versions equal to the versions in bridge/Dockerfile and bridge/go.mod.
# macos-libs.sha256 contains the digests of the two archives.
ORT_VERSION="1.26.0"
ORT_DIR="$DOWNLOAD_DIR/onnxruntime-osx-arm64-$ORT_VERSION"
ORT_URL="https://github.com/microsoft/onnxruntime/releases/download/v$ORT_VERSION/onnxruntime-osx-arm64-$ORT_VERSION.tgz"
TOKENIZERS_VERSION="v1.27.0"
TOKENIZERS_URL="https://github.com/daulet/tokenizers/releases/download/$TOKENIZERS_VERSION/libtokenizers.darwin-arm64.tar.gz"
# The prebuilt tokenizers archive contains objects for macOS 15.
export MACOSX_DEPLOYMENT_TARGET="15.0"

fail() {
  echo "build-macos-bridge: $*" >&2
  exit 1
}

fetch() { # URL
  local file="$DOWNLOAD_DIR/${1##*/}"
  if [ ! -f "$file" ]; then
    curl -fsSL --retry 5 -o "$file.partial" "$1"
    mv "$file.partial" "$file"
  fi
}

build_native_libs() {
  mkdir -p "$DOWNLOAD_DIR" "$NATIVE_DIR"
  fetch "$ORT_URL"
  fetch "$TOKENIZERS_URL"
  (cd "$DOWNLOAD_DIR" && shasum -a 256 -c "$ROOT/scripts/macos-libs.sha256") ||
    fail "wrong digest: delete $DOWNLOAD_DIR and run the script again"
  tar -xzf "$DOWNLOAD_DIR/${ORT_URL##*/}" -C "$DOWNLOAD_DIR"
  tar -xzf "$DOWNLOAD_DIR/${TOKENIZERS_URL##*/}" -C "$NATIVE_DIR" libtokenizers.a
  # hugot opens the library by this name.
  cp -L "$ORT_DIR/lib/libonnxruntime.dylib" "$NATIVE_DIR/libonnxruntime.dylib"

  # Rust puts source paths into panic messages. The remap removes the home directory.
  (cd "$NATIVE_DIR/harper-c" &&
    RUSTFLAGS="--remap-path-prefix=$HOME=/build" cargo build --release --locked)
  cp "$NATIVE_DIR/harper-c/target/release/libharper_c.dylib" "$NATIVE_DIR/harper-c/src/harper.h" "$NATIVE_DIR/"

  # The linker copies the library ID into the program. Cargo sets an absolute build path as the ID.
  install_name_tool -id @rpath/libharper_c.dylib "$NATIVE_DIR/libharper_c.dylib"
  install_name_tool -id @rpath/libonnxruntime.dylib "$NATIVE_DIR/libonnxruntime.dylib"
  codesign --force --sign - "$NATIVE_DIR/libharper_c.dylib" "$NATIVE_DIR/libonnxruntime.dylib"
}

list_rpaths() {
  otool -l "$1" | awk '$1 == "cmd" { rpath = $2 == "LC_RPATH" } rpath && $1 == "path" { print $2 }'
}

build_program() { # FILE
  (cd "$ROOT/bridge" &&
    CGO_ENABLED=1 CGO_CFLAGS="-I$NATIVE_DIR" CGO_LDFLAGS="-L$NATIVE_DIR" \
      go build -tags ORT -trimpath -ldflags='-s -w' -o "$1" ./cmd/grammarforge)
  # The cgo flags of harperffi add the build path. The package must use its own lib directory.
  local rpath
  while IFS= read -r rpath; do
    install_name_tool -delete_rpath "$rpath" "$1"
  done < <(list_rpaths "$1")
  install_name_tool -add_rpath @executable_path/../lib "$1"
  codesign --force --sign - "$1"
}

check_package() { # DIRECTORY
  local file bad
  for file in "$1/bin/grammarforge" "$1/bin/map-weights" "$1"/lib/*.dylib; do
    codesign --verify --strict "$file"
    otool -L "$file"
    bad=$( { otool -L "$file" | tail -n +2 | awk '{ print $1 }'; list_rpaths "$file"; } |
      grep -Ev '^(@rpath/|@executable_path/\.\./lib$|@loader_path/?$|/usr/lib/|/System/Library/)' || true)
    [ -z "$bad" ] || fail "$file refers to a path outside the package: $bad"
    if grep -aqF "$ROOT/" "$file"; then
      fail "$file contains the source directory of the build machine"
    fi
  done
  [ "$(list_rpaths "$1/bin/grammarforge")" = "@executable_path/../lib" ] || fail "wrong rpath in the program"
}

[ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || fail "a Mac with Apple Silicon is necessary"

build_native_libs
if [ "${1:-}" = --native-only ]; then
  exit
fi

version=$(git -C "$ROOT" describe --tags --match 'grammar-forge-v*' --dirty) ||
  fail "no release tag found: fetch the Git tags"
version=${version#grammar-forge-v}
name="grammarforge-bridge-$version-macos-arm64"
package="$OUT_DIR/$name"
rm -rf "$package"
mkdir -p "$package/bin" "$package/lib" "$package/share/gector" "$package/licenses"

build_program "$package/bin/grammarforge"
(cd "$ROOT/bridge" && CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$package/bin/map-weights" ./cmd/map-weights)
codesign --force --sign - "$package/bin/map-weights"
cp "$NATIVE_DIR/libharper_c.dylib" "$NATIVE_DIR/libonnxruntime.dylib" "$package/lib/"
install -m 755 "$ROOT/scripts/macos-launch.sh" "$package/bin/grammarforge-launch"
install -m 755 "$ROOT/scripts/macos-install.sh" "$package/install.sh"
cp "$ROOT/config/macos-settings.env" "$package/share/settings.env"
printf '%s\n' "$version" > "$package/VERSION"

# The merge of config.json needs python3 or jq, which a clean Mac does not have.
# Thus the package contains the merged file.
"$ROOT/scripts/fetch-models.sh" --gector-config
"$ROOT/scripts/fetch-models.sh" --gector-sources > "$package/share/gector/SOURCES"
"$ROOT/scripts/fetch-models.sh" --gector-revision > "$package/share/gector/REVISION"
# The bridge does not read id2label.json, because config.json contains the labels.
grep -Ev '^#|  id2label.json$' "$ROOT/scripts/gector-ci.sha256" > "$package/share/gector/SHA256SUMS"
cp "$ROOT/bridge/models/gector/config.json" "$package/share/gector/config.json"
(cd "$package/share/gector" && grep '  config.json$' SHA256SUMS | shasum -a 256 -c -)

cp "$ROOT/LICENSE" "$ROOT/THIRD_PARTY_NOTICES.md" "$ROOT/bridge/licenses/LGPL-2.1.txt" "$package/licenses/"
cp "$ORT_DIR/LICENSE" "$package/licenses/onnxruntime-LICENSE"
cp "$ORT_DIR/ThirdPartyNotices.txt" "$package/licenses/onnxruntime-ThirdPartyNotices.txt"

check_package "$package"
# macOS tar adds "._" files for extended attributes if this variable is not set.
COPYFILE_DISABLE=1 tar -czf "$OUT_DIR/$name.tar.gz" -C "$OUT_DIR" "$name"
echo "$OUT_DIR/$name.tar.gz"
