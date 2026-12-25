"""Render the checked-in transfer logs. Requires Pillow: python -m pip install Pillow."""
import re
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parent


def load(path):
    phases = {"upload": [], "download": []}
    results = {}
    phase = None
    for line in path.read_text().splitlines():
        if line.startswith("PHASE "):
            phase = line.split()[1]
        elif line.startswith("SAMPLE ") and phase in phases:
            _, t, rss = line.split()
            phases[phase].append((float(t), float(rss)))
        elif line.startswith("RESULT "):
            fields = line.split()
            results[fields[1]] = dict(item.split("=", 1) for item in fields[2:])
    return phases, results


runs = {4: load(ROOT / "transfer-memory.log"), 8: load(ROOT / "transfer-memory-8.log")}
image = Image.new("RGB", (1500, 1170), "#f7f9fc")
draw = ImageDraw.Draw(image)
try:
    title = ImageFont.truetype("arialbd.ttf", 34)
    heading = ImageFont.truetype("arialbd.ttf", 23)
    text = ImageFont.truetype("arial.ttf", 19)
    small = ImageFont.truetype("arial.ttf", 16)
except OSError:
    title = heading = text = small = ImageFont.load_default()

draw.text((80, 25), "500 MiB Telegram transfers", fill="#17253b", font=title)
draw.text((80, 72), "One live run per worker count · 4 CPU Codespace · verified downloads", fill="#536579", font=text)
colors = {4: "#2563eb", 8: "#0c9e80"}
draw.text((80, 125), "Throughput (MiB/s)", fill="#17253b", font=heading)
left, right = 320, 1350
bar_max = max(float(runs[w][1][p]["MiBps"]) for w in runs for p in ("upload", "download"))
bar_max = ((int(bar_max) + 4) // 5) * 5
for i in range(6):
    x = left + (right - left) * i / 5
    draw.line((x, 165, x, 358), fill="#dce4ed")
    draw.text((x - 8, 363), f"{bar_max*i/5:g}", fill="#536579", font=small)
for idx, (phase, workers) in enumerate([("upload", 4), ("upload", 8), ("download", 4), ("download", 8)]):
    y = 175 + idx * 44
    speed = float(runs[workers][1][phase]["MiBps"])
    end = left + (right - left) * speed / bar_max
    draw.text((80, y + 3), f"{phase.title()} · {workers} workers", fill="#34465b", font=text)
    draw.rounded_rectangle((left, y, end, y + 29), 5, fill=colors[workers])
    draw.text((end + 10, y + 4), f"{speed:.2f}", fill="#17253b", font=small)

max_rss = max(value for phases, _ in runs.values() for series in phases.values() for _, value in series)
ymax = ((int(max_rss) + 4) // 5) * 5
for idx, phase in enumerate(("upload", "download")):
    top, bottom = 455 + idx * 305, 670 + idx * 305
    left, right = 130, 1390
    duration = max(x for phases, _ in runs.values() for x, _ in phases[phase])
    draw.text((80, top - 42), f"{phase.title()} process RSS (MiB)", fill="#17253b", font=heading)
    for i in range(6):
        y = bottom - (bottom - top) * i / 5
        draw.line((left, y, right, y), fill="#dce4ed")
        draw.text((80, y - 9), f"{ymax*i/5:g}", fill="#536579", font=small)
    for i in range(6):
        x = left + (right - left) * i / 5
        draw.text((x - 8, bottom + 10), f"{duration*i/5:.0f}", fill="#536579", font=small)
    for workers in (4, 8):
        series = runs[workers][0][phase]
        points = [(left + (right-left)*x/duration, bottom-(bottom-top)*rss/ymax) for x, rss in series]
        if len(points) > 1:
            draw.line(points, fill=colors[workers], width=3)
    if idx == 1:
        draw.text((left, bottom + 37), "Seconds", fill="#536579", font=small)
draw.text((80, 1085), "4 workers", fill=colors[4], font=text)
draw.text((220, 1085), "8 workers", fill=colors[8], font=text)
draw.text((80, 1120), "RSS sampled every 250 ms; download follows upload in the same process. Results are single runs.", fill="#536579", font=small)
image.save(ROOT / "transfer-comparison.png")
