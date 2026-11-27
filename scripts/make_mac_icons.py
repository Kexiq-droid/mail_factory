from pathlib import Path
from PIL import Image

src = Image.open("assets/icon-1024.png")
out = Path("assets/MailPilot.iconset")
out.mkdir(parents=True, exist_ok=True)
for name, size in [
    ("icon_16x16.png", 16), ("icon_16x16@2x.png", 32),
    ("icon_32x32.png", 32), ("icon_32x32@2x.png", 64),
    ("icon_128x128.png", 128), ("icon_128x128@2x.png", 256),
    ("icon_256x256.png", 256), ("icon_256x256@2x.png", 512),
    ("icon_512x512.png", 512), ("icon_512x512@2x.png", 1024),
]:
    src.resize((size, size), Image.LANCZOS).save(out / name)
src.save("assets/MailPilot.icns", format="ICNS")
print("macOS iconset written")
