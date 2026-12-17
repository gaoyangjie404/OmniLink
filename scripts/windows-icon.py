#!/usr/bin/env python3
"""Render the Windows vector icon (dev-only: pip install cairosvg).

Release builds consume the committed ICO/PNG and need no SVG renderer.
"""
from pathlib import Path
import argparse
import struct
import cairosvg

parser = argparse.ArgumentParser()
parser.add_argument('--preview-tray', action='store_true',
                    help='create a tray fallback from the existing app logo if missing')
args = parser.parse_args()
root = Path(__file__).resolve().parent.parent / 'cmd/linker-app/build/windows-icon'
if args.preview_tray:
    tray = root.parent / 'tray-template.png'
    if not tray.exists():
        cairosvg.svg2png(url=str(root.parent / 'logo.svg'), write_to=str(tray),
                         output_width=32, output_height=32)
sizes = (16, 20, 24, 32, 40, 48, 64, 256)
frames = []
for size in sizes:
    data = cairosvg.svg2png(url=str(root / 'icon.svg'), output_width=size, output_height=size)
    (root / f'{size}.png').write_bytes(data)
    frames.append(data)
offset = 6 + 16 * len(sizes)
entries = []
for size, data in zip(sizes, frames):
    entries.append(struct.pack('<BBBBHHII', size % 256, size % 256, 0, 0, 1, 32, len(data), offset))
    offset += len(data)
(root / 'icon.ico').write_bytes(struct.pack('<HHH', 0, 1, len(sizes)) + b''.join(entries) + b''.join(frames))
