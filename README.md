# fedora-update

A Fedora updater written in Go, with a system tray icon and interactive updates for RPM packages and Flatpak applications and runtimes.

<p>
  <img src="assets/fedora-update.svg" alt="fedora-update icon" width="48" height="48" align="middle">
  &nbsp;|&nbsp;
  <img src="assets/fedora-update-updates.svg" alt="Updates available" width="48" height="48" align="middle">
</p>

- Detects the Fedora version and edition from `/etc/os-release`.
- Queries enabled DNF repositories, including Fedora, RPM Fusion, COPR, and other configured repositories. Respects DNF priorities, exclusions, and other settings.
- Displays a red downward arrow when updates are available.
- Opens a terminal on click, showing packages, available versions, and source repositories. The context menu lets you open the updater, check again, or quit.
- Checks Flatpak applications and runtimes in the user installation, the system installation, and additional installations defined in `/etc/flatpak/installations.d/`.
- Checks for updates at startup and every hour, with a configurable interval. Sends a notification when the result changes.
- Uses English or Spanish based on the system locale, with English as the fallback for other languages. The language can also be set manually.
- Asks for confirmation before starting updates. DNF and Flatpak then display their final transactions and ask for their own confirmation.
- Reports network, repository, and output parsing errors. An incomplete check is never reported as an up-to-date system.

## Requirements

A traditional Fedora installation with DNF5 supporting `check-upgrade --json` and `repo list --json`, such as Workstation, KDE, Xfce, or a window manager setup; a user D-Bus session; `sudo`; and a terminal. A compatibility path for DNF4 text output is also available and returns an error for unexpected formats. The main implementation and integration tests use DNF5.

The tray uses the **StatusNotifierItem / DBusMenu** protocol, supported by KDE Plasma and panels with AppIndicator support, including those used with Sway and Hyprland. GNOME Shell requires an AppIndicator/KStatusNotifierItem extension. Without a tray host, you can use `fedora-update open` or `fedora-update update`. The tray process waits for a host to appear and registers again if the host restarts.

**Fedora Atomic is not supported.** Silverblue, Kinoite, and other installations booted with OSTree are rejected to avoid treating their base system as a DNF installation. Fedora release upgrades are also outside the scope of this application.

Flatpak is optional. RPM packages without an enabled repository cannot be updated through DNF. The application does not add repositories or enable disabled ones.

## Install

### COPR

Enable the [COPR repository](https://copr.fedorainfracloud.org/coprs/bautitobal/fedora-update/) and install the package:

```sh
sudo dnf copr enable bautitobal/fedora-update
sudo dnf install fedora-update
```

The tray applet starts at login in desktop sessions that support XDG Autostart. Window manager sessions may need `fedora-update tray` added to their startup configuration. To start it immediately:

```sh
fedora-update tray
```

### Build from source

Install the build dependencies, clone the repository, and compile:

```sh
sudo dnf install git golang gcc glib2-devel pkgconf-pkg-config make python3
git clone https://github.com/bautitobal/fedora-update.git
cd fedora-update
make build
```

Go 1.23 or later is required. The application logic is written in Go; a small C bridge uses GLib's GIO to handle the tray protocol over D-Bus. There are no external Go module dependencies or downloads during compilation. The binary requires GLib/GIO at runtime.

Install for your user account, **without sudo**:

```sh
./scripts/install.sh
```

This installs the executable in `~/.local/bin`, the application menu entry, icons, and the autostart entry at `~/.config/autostart/fedora-update.desktop`. It preserves existing configuration and uses absolute paths in desktop entries, even if `~/.local/bin` is not in `PATH`. You can change the installation locations with `PREFIX` and `XDG_CONFIG_HOME`.

Start the tray applet now:

```sh
~/.local/bin/fedora-update tray
```

To try it without installing:

```sh
./build/fedora-update tray
./build/fedora-update open
```

The installer does not start an update. The application runs as your regular user; only `sudo dnf upgrade --refresh` requests administrator privileges to update RPM packages. Flatpak uses its user permissions and system helper authorization.

## Usage

```sh
fedora-update                       # Start the tray applet
fedora-update open                  # Open the updater in a terminal
fedora-update check                 # Check and list updates without installing
fedora-update check --json          # Generate a report for scripts
fedora-update update                # Update interactively in the current terminal
fedora-update --config /path/to/config.json tray
fedora-update version
```

`check` returns `0` when no updates are available, `100` when updates are available, and `1` on error, even if other sources were checked successfully. The JSON report includes system information, enabled RPM repositories, the check timestamp, packages, their scope (`rpm`, `user`, `system`, or an additional installation), and errors. The list is a preview: dependencies, replacements, and changes between the check and the update are resolved in each package manager's final transaction.

`update` checks again before asking for confirmation. An empty, negative, or unrecognized response cancels the operation. If a repository needs a signing key, the updater offers an interactive metadata refresh so you can review and approve the fingerprint in DNF. This refresh uses your user cache, keeps signature verification enabled, and does not install packages. The updater checks again afterward; any remaining source error must be resolved before proceeding. The application does not use `--assumeyes`, automatically remove orphaned packages, or apply updates from the tray process. Opening the updater from the tray cancels an active background check and waits for its lock to be released. Updates started separately wait for active checks to finish; a second updater is rejected. An operating system lock prevents overlapping update operations; an unexpected exit does not leave a permanent lock. If a transaction fails, the error is reported and subsequent transactions are stopped.

The tray checks again when a fedora-update operation finishes, even if the terminal is still waiting for Enter. It switches back to the normal icon once the check confirms that no updates remain. If updates remain or the operation fails, the result of the new check is displayed instead. Updates performed with other tools are reflected in the next scheduled or manual check.

## Configuration

Configuration file: `${XDG_CONFIG_HOME:-~/.config}/fedora-update/config.json`. If the file does not exist, these defaults are used:

```json
{
  "interval": "1h",
  "timeout": "5m",
  "language": "auto",
  "terminal": [],
  "flatpak": true,
  "notifications": true
}
```

`timeout` limits the entire update check, never an installation transaction. `language` accepts `auto`, `es`, or `en`. Restart the tray applet after changing these settings.

With an empty `terminal` array, the application uses `$TERMINAL`, explicit XDG terminal preferences (`xdg-terminals.list` or desktop-specific variants), and the desktop's terminal settings. KDE's saved `TerminalApplication` preference is respected, including in window manager sessions that share that configuration. GNOME and MATE preferences are read through GSettings; Xfce delegates to its preferred terminal launcher. When no preference is set, KDE uses Konsole and GNOME uses an installed desktop terminal (Ptyxis, Console, or GNOME Terminal). An unconfigured window manager session reports an error rather than selecting an arbitrary terminal such as xterm.

You can also set an explicit application override with the executable and arguments that precede the command:

```json
{
  "terminal": ["konsole", "--separate", "--nofork", "-e"]
}
```

```json
{
  "terminal": ["foot", "--"]
}
```

The argument array is executed directly without a shell. Variables and `~` in this array are not expanded; use absolute paths where needed. Choose options that keep the terminal process waiting until the command finishes. Application messages use the catalog in `internal/i18n/i18n.go`; DNF, sudo, and Flatpak use their own installed translations.

Metadata and the operation lock are stored in `${XDG_CACHE_HOME:-~/.cache}/fedora-update/`. Each check refreshes DNF metadata and queries Flatpak remotes, so an Internet connection is required. Background checks are noninteractive and decline new signing-key imports; open the updater to review a key when approval is needed. Signature verification and authorization are handled by the package managers.

## Tests

```sh
make check
go test -buildvcs=false -race ./...
python3 tests/tray_smoke.py build/fedora-update --cli-only
dbus-run-session -- python3 tests/tray_smoke.py build/fedora-update
```

The `--cli-only` mode tests checks and confirmations through a PTY without D-Bus. The full integration test requires Fedora, an unprivileged user, and `python3-gobject-base`. It creates a private D-Bus session with a simulated tray host and notification server. It checks host registration and reappearance, icons, menus, notifications, terminal launching, PTY confirmation, and exit codes. DNF, Flatpak, sudo, and the terminal are simulated executables: no real packages are installed.

## Uninstall

Quit the application from the tray menu before uninstalling.

For the COPR package:

```sh
sudo dnf remove fedora-update
```

For an installation from source, run these commands from the source directory:

```sh
make uninstall
rm -f ~/.config/autostart/fedora-update.desktop
```

You can keep your configuration and cache for a future installation. If you changed `PREFIX` or `XDG_CONFIG_HOME`, use the same locations when uninstalling.

## References

The user experience is inspired by [cachy-update](https://github.com/CachyOS/cachy-update). This is an independent implementation. An Arch/AUR news reader is not required: RPM packages and Flatpak applications are updated through their native package managers.

Protocols and commands: [DNF5 check-upgrade](https://dnf5.readthedocs.io/en/latest/commands/check-upgrade.8.html), [DNF5 repositories](https://dnf5.readthedocs.io/en/latest/commands/repo.8.html), [Flatpak command reference](https://docs.flatpak.org/en/latest/flatpak-command-reference.html), [StatusNotifierItem](https://www.freedesktop.org/wiki/Specifications/StatusNotifierItem/StatusNotifierItem/).
