from pathlib import Path
from PIL import Image, ImageDraw

size = 1024
img = Image.new("RGBA", (size, size), (0, 0, 0, 0))
d = ImageDraw.Draw(img)
d.rounded_rectangle((28, 28, size - 28, size - 28), radius=220, fill=(20, 22, 27, 255))
# Paper-plane mark with a single vermilion fold.
d.polygon([(250, 330), (790, 220), (636, 790), (500, 585), (250, 330)], fill=(246, 245, 241, 255))
d.line([(500, 585), (636, 404)], fill=(211, 76, 37, 255), width=38)
img.save("assets/icon-1024.png")
img.resize((256, 256), Image.LANCZOS).save("assets/icon-256.png")
img.save("cmd/mailpilot/mailpilot.ico", sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])
print("icons written")
