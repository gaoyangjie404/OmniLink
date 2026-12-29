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
# Keep the Windows resource and the web, Linux and macOS artwork in sync.
logo = root.parent / 'logo.svg'
(root / 'icon.svg').write_bytes(logo.read_bytes())
if not args.preview_tray:
    for size in (256, 1024):
        cairosvg.svg2png(url=str(logo), write_to=str(root.parent / f'icon-{size}.png'),
                         output_width=size, output_height=size)
    (root.parents[3] / 'internal/traymenu/mark.png').write_bytes((root.parent / 'icon-256.png').read_bytes())
    cairosvg.svg2png(bytestring=logo.read_bytes().replace(b'#0866ff', b'#000000'),
                     write_to=str(root.parent / 'tray-template.png'), output_width=64, output_height=64)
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
