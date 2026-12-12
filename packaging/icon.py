"""Optional icon regeneration on Linux with librsvg and Cairo."""
import ctypes as c
import struct
from pathlib import Path
import tempfile

rsvg = c.CDLL("librsvg-2.so.2")
cairo = c.CDLL("libcairo.so.2")
for fn in (rsvg.rsvg_handle_new_from_file, cairo.cairo_image_surface_create, cairo.cairo_create):
    fn.restype = c.c_void_p
svg = c.c_void_p(rsvg.rsvg_handle_new_from_file(b"packaging/leaf.svg", None))
data = b""
with tempfile.TemporaryDirectory() as tmp:
    path = Path(tmp) / "leaf.png"
    for tag, size in zip("icp4 icp5 icp6 ic07 ic08 ic09 ic10".split(), [16,32,64,128,256,512,1024]):
        surface = c.c_void_p(cairo.cairo_image_surface_create(0, size, size))
        ctx = c.c_void_p(cairo.cairo_create(surface))
        scale = c.c_double(size / 1024)
        cairo.cairo_scale(ctx, scale, scale)
        if not rsvg.rsvg_handle_render_cairo(svg, ctx):
            raise RuntimeError("SVG")
        if cairo.cairo_surface_write_to_png(surface, bytes(path)):
            raise RuntimeError("PNG")
        png = path.read_bytes()
        data += struct.pack(">4sI",tag.encode(),8+len(png))+png
        cairo.cairo_destroy(ctx)
        cairo.cairo_surface_destroy(surface)
Path("packaging/Folio.icns").write_bytes(struct.pack(">4sI",b"icns",8+len(data))+data)
