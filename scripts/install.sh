#!/usr/bin/env bash
# Per-user installation; DNF itself requests privilege only during updates.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
if [[ $(id -u) == 0 ]]; then
    echo 'Run this installer as your regular user, without sudo.' >&2
    exit 1
fi
prefix=${PREFIX:-"$HOME/.local"}
config_dir=${XDG_CONFIG_HOME:-"$HOME/.config"}
export PREFIX="$prefix"
make install
mkdir -p -- "$config_dir/autostart" "$config_dir/fedora-update"
if [[ ! -f "$config_dir/fedora-update/config.json" ]]; then
    install -m644 packaging/config.json "$config_dir/fedora-update/config.json"
fi
# Quote Desktop Entry Exec arguments according to the desktop-entry spec.
# Both desktop files use the absolute path, even when ~/.local/bin is not in PATH.
python3 - "$prefix" "$config_dir" <<'PY'
from pathlib import Path
import sys
prefix, config = map(Path, sys.argv[1:])
binary = str(prefix / 'bin/fedora-update')
def desktop_arg(value):
    # Backslashes are decoded once as a Desktop Entry value and once by Exec.
    value = value.replace('\\', '\\\\').replace('"', '\\"').replace('`', '\\`').replace('$', '\\$')
    value = value.replace('\\', '\\\\').replace('%', '%%')
    return '"' + value + '"'
for source, target, command in [
    (Path('packaging/fedora-update.desktop'), prefix / 'share/applications/fedora-update.desktop', 'open'),
    (Path('packaging/fedora-update-autostart.desktop'), config / 'autostart/fedora-update.desktop', 'tray'),
]:
    lines = source.read_text().splitlines()
    target.write_text('\n'.join('Exec=' + desktop_arg(binary) + ' ' + command if line.startswith('Exec=') else line for line in lines) + '\n')
PY
if command -v update-desktop-database >/dev/null; then
    update-desktop-database "$prefix/share/applications" || true
fi
printf 'Installed to %s/bin/fedora-update\nThe tray applet will start at your next login. To start it now:\n  "%s/bin/fedora-update" tray\n' "$prefix" "$prefix"
