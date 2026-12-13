"""Build a universal macOS bundle with Go and Python 3. Run at repository root."""
import json, os, plistlib, shutil, struct, subprocess, tempfile, zipfile
from pathlib import Path

version = json.loads(Path("packaging/version.json").read_text())
name = f"Folio-{version['version']}-macOS-universal"
out = Path("dist")
out.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory() as tmp:
    app = Path(tmp) / "Folio.app/Contents"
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
    # Keep the Go linker's Mach-O slices intact, including its arm64 ad hoc signature.
    with exe.open("wb") as fat:
        fat.write(struct.pack(">II", 0xcafebabe, 2))
        offset = 16384
        for index, arch in enumerate(("arm64", "amd64")):
            target = Path(tmp) / arch
            subprocess.run(["go","build","-trimpath","-ldflags=-s -w","-o",target,"."],
                           env=dict(os.environ, GOOS="darwin", GOARCH=arch, CGO_ENABLED="0"), check=True)
            data = target.read_bytes()
            magic, cpu, subtype = struct.unpack_from("<III", data)
            assert magic == 0xfeedfacf and cpu == (0x100000c,0x1000007)[index]
            # The deployment target in each executable must agree with the plist.
            pos = 32
            minimum = None
            for _ in range(struct.unpack_from("<I", data, 16)[0]):
                cmd, length = struct.unpack_from("<II", data, pos)
                if cmd == 0x32:  # LC_BUILD_VERSION
                    platform, minimum = struct.unpack_from("<II", data, pos+8)
                    assert platform == 1
                elif cmd == 0x24:  # LC_VERSION_MIN_MACOSX
                    minimum = struct.unpack_from("<I", data, pos+8)[0]
                pos += length
            if minimum is None or f"{minimum >> 16}.{minimum >> 8 & 255}" != version["minimum"]:
                raise ValueError(f"{arch}: incompatible macOS deployment target {minimum}")
            fat.seek(8+index*20)
            fat.write(struct.pack(">IIIII",cpu,subtype,offset,len(data),14))
            fat.seek(offset)
            fat.write(data)
            offset = (fat.tell()+16383) & ~16383
    exe.chmod(0o755)
    with zipfile.ZipFile(out / (name + ".zip"),"w",zipfile.ZIP_DEFLATED) as archive:
        for f in sorted(app.rglob("*")):
            if f.is_file():
                if f != exe:
                    f.chmod(0o644)
                archive.write(f, f.relative_to(tmp))
