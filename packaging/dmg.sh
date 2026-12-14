#!/bin/bash
# Run from a clean checkout on macOS. Never touch an installed Folio or its profile.
set -euo pipefail
cd "$(dirname "$0")/.."
test "$(uname -s)" = Darwin
mkdir -p dist
version=$(python3 -c 'import json;print(json.load(open("packaging/version.json"))["version"])')
build_one() (
  arch=$1
  name="Folio-$version-macOS-$arch"
  work=$(mktemp -d)
  mount="$work/mount"
  mounted=no
  cleanup() {
    if [[ "$mounted" = yes ]]; then hdiutil detach "$mount" || return; fi
    rm -rf "$work"
  }
  trap cleanup EXIT
  mkdir "$work/stage" "$mount" "$work/Applications" "$work/home"
  python3 packaging/macos.py "$arch" "$work/stage"
  app="$work/stage/Folio.app"
  codesign --force --sign - --timestamp=none "$app"
  codesign --verify --strict --verbose=2 "$app"
  ln -s /Applications "$work/stage/Applications"
  hdiutil create -ov -volname Folio -fs HFS+ -srcfolder "$work/stage" -format UDZO "dist/$name.dmg"
  hdiutil verify "dist/$name.dmg"
  hdiutil attach -readonly -nobrowse -mountpoint "$mount" "dist/$name.dmg"
  mounted=yes
  test "$(readlink "$mount/Applications")" = /Applications
  installed="$work/Applications/Folio.app"
  ditto "$mount/Folio.app" "$installed"
  hdiutil detach "$mount"
  mounted=no
  codesign --verify --strict --verbose=2 "$installed"
  exe="$installed/Contents/MacOS/Folio"
  test -x "$exe"
  go version -m "$exe" > "$work/build.txt"
  grep mygo_noinspector "$work/build.txt"
  grep -F "vcs.revision=$(git rev-parse HEAD)" "$work/build.txt"
  actual=$(lipo -archs "$exe")
  echo "$name: $actual"
  test "$actual" = "$arch"
  codesign -dv --verbose=4 "$installed" 2>&1 | grep '^Signature=adhoc$'
  diff -qr markdown/licenses "$installed/Contents/Resources/Licenses"
  cmp THIRD_PARTY.md "$installed/Contents/Resources/THIRD_PARTY.md"
  cmp markdown/upstream.md "$installed/Contents/Resources/upstream.md"
  plutil -lint "$installed/Contents/Info.plist"
  python3 - "$installed" <<'PY'
import json, plistlib, sys, pathlib
p = plistlib.loads((pathlib.Path(sys.argv[1]) / 'Contents/Info.plist').read_bytes())
v = json.load(open('packaging/version.json'))
assert p['CFBundleExecutable'] == 'Folio'
assert p['CFBundleIdentifier'] == 'io.github.annouimo.Folio'
assert p['FolioVersion'] == v['version']
assert p['CFBundleShortVersionString'] == v['version'].split('-')[0]
assert p['CFBundleVersion'] == str(v['build'])
assert p['LSMinimumSystemVersion'] == v['minimum']
PY
  host=$(uname -m)
  if [[ "$host" == "$arch" ]]; then
    mode=native
  elif [[ "$host" == arm64 && "$arch" == x86_64 ]] && /usr/bin/arch -x86_64 /usr/bin/true 2>/dev/null; then
    mode=Rosetta
  else
    echo "$arch on $host: static checks only, no compatible runtime"
    exit 0
  fi
  HOME="$work/home" CFFIXED_USER_HOME="$work/home" "$exe" &
  pid=$!
  sleep 5
  kill -0 "$pid"
  kill -TERM "$pid"
  wait "$pid" || test "$?" = 143
  echo "$arch on $host: $mode launch passed (5s)"
)

build_one arm64
build_one x86_64
# Publish only after both independent installations have been checked.
cd dist
shasum -a 256 "Folio-$version-macOS-arm64.dmg" "Folio-$version-macOS-x86_64.dmg" > SHA256SUMS
shasum -a 256 -c SHA256SUMS
cat SHA256SUMS
wc -c "Folio-$version-macOS-arm64.dmg" "Folio-$version-macOS-x86_64.dmg"
