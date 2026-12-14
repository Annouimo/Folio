"""Build one thin Folio.app in a fresh staging directory at repository root."""
import argparse
import json
import os
import plistlib
import shutil
import struct
import subprocess
from pathlib import Path


def verify_executable(exe, arch, minimum):
    data = exe.read_bytes()
    magic, cpu = struct.unpack_from("<II", data)
    expected = {"arm64": 0x100000C, "x86_64": 0x1000007}[arch]
    if magic != 0xFEEDFACF or cpu != expected:
        raise ValueError(f"Expected one {arch} Mach-O executable")
    pos = 32
    for _ in range(struct.unpack_from("<I", data, 16)[0]):
        cmd, length = struct.unpack_from("<II", data, pos)
        if cmd == 0x32:  # LC_BUILD_VERSION
            platform, target = struct.unpack_from("<II", data, pos + 8)
            if platform != 1:
                raise ValueError("Expected macOS")
        elif cmd == 0x24:  # LC_VERSION_MIN_MACOSX
            target = struct.unpack_from("<I", data, pos + 8)[0]
        else:
            pos += length
            continue
        if f"{target >> 16}.{target >> 8 & 255}" != minimum or target & 255:
            raise ValueError(f"{arch}: incompatible deployment target {target}")
        return
    raise ValueError("Missing macOS deployment target")


parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("arch", choices=["arm64", "x86_64"])
parser.add_argument("stage", type=Path)
args = parser.parse_args()
version = json.loads(Path("packaging/version.json").read_text())
app = args.stage / "Folio.app/Contents"
resources = app / "Resources"
exe = app / "MacOS/Folio"
exe.parent.mkdir(parents=True)
resources.mkdir()
shutil.copytree("markdown/licenses", resources / "Licenses")
shutil.copy("markdown/upstream.md", resources)
shutil.copy("THIRD_PARTY.md", resources)
shutil.copy("packaging/Folio.icns", resources)
info = dict(CFBundleIdentifier="io.github.annouimo.Folio", CFBundleName="Folio",
            CFBundleDisplayName="Folio", CFBundleVersion=str(version["build"]),
            CFBundleShortVersionString=version["version"].split("-")[0],
            CFBundleGetInfoString="Folio " + version["version"],
            FolioVersion=version["version"],
            CFBundleExecutable="Folio", CFBundleIconFile="Folio.icns", CFBundlePackageType="APPL",
            NSHighResolutionCapable=True, LSMinimumSystemVersion=version["minimum"],
            NSPrincipalClass="NSApplication", CFBundleDevelopmentRegion="zh_CN")
(app / "Info.plist").write_bytes(plistlib.dumps(info))

goarch = "amd64" if args.arch == "x86_64" else "arm64"
subprocess.run(
    ["go", "build", "-tags=mygo_noinspector", "-trimpath", "-ldflags=-s -w", "-o", exe, "."],
    env=dict(os.environ, GOOS="darwin", GOARCH=goarch, CGO_ENABLED="0"),
    check=True,
)
verify_executable(exe, args.arch, version["minimum"])
exe.chmod(0o755)
