#!/bin/bash
# Run from a clean checkout on macOS. Never touch an installed Folio or its profile.
set -euo pipefail
cd "$(dirname "$0")/.."
test "$(uname -s)" = Darwin
python3 packaging/macos.py
version=$(python3 -c 'import json;print(json.load(open("packaging/version.json"))["version"])')
name="Folio-$version-macOS-universal"
work=$(mktemp -d)
mount="$work/mount"
mounted=no
cleanup() {
  if [[ "$mounted" = yes ]]; then hdiutil detach "$mount" || return; fi
  rm -rf "$work"
}
trap cleanup EXIT
mkdir "$work/stage" "$mount" "$work/Applications" "$work/home"
ditto -x -k "dist/$name.zip" "$work/stage"
app="$work/stage/Folio.app"
codesign --force --sign - --timestamp=none "$app"
codesign --verify --strict --all-architectures --verbose=2 "$app"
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
codesign --verify --strict --all-architectures --verbose=2 "$installed"
exe="$installed/Contents/MacOS/Folio"
test -x "$exe"
lipo "$exe" -archs
lipo "$exe" -verify_arch arm64 x86_64
plutil -lint "$installed/Contents/Info.plist"
python3 - "$installed" <<'PY'
import json, plistlib, sys, pathlib
p = plistlib.loads((pathlib.Path(sys.argv[1]) / 'Contents/Info.plist').read_bytes())
v = json.load(open('packaging/version.json'))
assert p['CFBundleIdentifier'] == 'io.github.annouimo.Folio'
assert p['FolioVersion'] == v['version']
assert p['CFBundleShortVersionString'] == v['version'].split('-')[0]
assert p['CFBundleVersion'] == str(v['build'])
assert p['LSMinimumSystemVersion'] == v['minimum']
PY
# Smoke test the copied executable, using an isolated profile.
HOME="$work/home" "$exe" &
pid=$!
sleep 5
kill -0 "$pid"
kill -TERM "$pid"
wait "$pid" || test "$?" = 143
(cd dist && shasum -a 256 "$name.dmg" > SHA256SUMS && shasum -a 256 -c SHA256SUMS)
