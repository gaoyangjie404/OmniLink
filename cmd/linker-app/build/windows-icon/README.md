The desktop application uses the blue interlocking loops in ../logo.svg.
Run python3 scripts/windows-icon.py from the repository root with cairosvg
installed to rebuild the Windows ICO and PNGs, desktop PNGs, tray mask and
macOS template. The web app imports the vector directly.

The ICO contains 16/20/24/32/40/48/64/256 px PNG frames. Wails loads it
as resource #3. Release builds consume the checked-in files.
