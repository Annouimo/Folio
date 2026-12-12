"""Build a universal macOS bundle with Go and Python 3. Run at repository root."""
import os, pathlib, plistlib, shutil, struct, subprocess, tempfile, zipfile
from pathlib import Path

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
    shutil.copy("packaging/Folio.icns", resources)
    info = dict(CFBundleIdentifier="io.github.annouimo.Folio", CFBundleName="Folio",
                CFBundleDisplayName="Folio", CFBundleVersion="2", CFBundleShortVersionString="0.2.0",
                CFBundleExecutable="Folio", CFBundleIconFile="Folio.icns", CFBundlePackageType="APPL",
                NSHighResolutionCapable=True, LSMinimumSystemVersion="13.0",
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
            fat.seek(8+index*20)
            fat.write(struct.pack(">IIIII",cpu,subtype,offset,len(data),14))
            fat.seek(offset)
            fat.write(data)
            offset = (fat.tell()+16383) & ~16383
    exe.chmod(0o755)
    with zipfile.ZipFile(out / "Folio-macOS-universal.zip","w",zipfile.ZIP_DEFLATED) as archive:
        for f in sorted(app.rglob("*")):
            if f.is_file():
                if f != exe:
                    f.chmod(0o644)
                archive.write(f, f.relative_to(tmp))
