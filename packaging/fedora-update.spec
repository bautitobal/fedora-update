Name:           fedora-update
Version:        0.1.0
Release:        5%{?dist}
Summary:        Interactive DNF and Flatpak updater with a system tray applet
License:        MIT
URL:            https://github.com/bautitobal/fedora-update
Source0:        %{name}-%{version}.tar.gz

BuildRequires:  golang >= 1.23
BuildRequires:  gcc
BuildRequires:  make
BuildRequires:  pkgconfig(gio-2.0)
BuildRequires:  pkgconfig(gio-unix-2.0)
BuildRequires:  desktop-file-utils
Requires:       dnf5
Requires:       sudo
Recommends:     flatpak
Recommends:     xdg-terminal-exec

# Go's runtime data is embedded in the executable; the standalone application
# is built without a separate DWARF/debuginfo package.
%global debug_package %{nil}

%description
Fedora Update checks enabled DNF repositories and Flatpak installations for
updates. A StatusNotifierItem tray applet displays available updates and opens
an interactive terminal to review and apply them. Written by bautitobal.

%prep
%autosetup

%build
export GOCACHE="%{_builddir}/go-cache"
export GOPROXY=off
export CGO_ENABLED=1
%make_build build VERSION=%{version}

%install
export GOCACHE="%{_builddir}/go-cache"
export GOPROXY=off
export CGO_ENABLED=1
%make_install PREFIX=%{_prefix} VERSION=%{version}
install -Dm644 packaging/fedora-update-autostart.desktop \
    %{buildroot}%{_sysconfdir}/xdg/autostart/fedora-update.desktop

%check
export GOCACHE="%{_builddir}/go-cache"
export GOPROXY=off
%make_build check
desktop-file-validate %{buildroot}%{_datadir}/applications/fedora-update.desktop
desktop-file-validate %{buildroot}%{_sysconfdir}/xdg/autostart/fedora-update.desktop

%files
%{_bindir}/fedora-update
%{_datadir}/applications/fedora-update.desktop
%{_datadir}/icons/hicolor/scalable/apps/fedora-update.svg
%{_datadir}/icons/hicolor/scalable/apps/fedora-update-updates.svg
%doc %{_datadir}/doc/fedora-update
%license %{_datadir}/licenses/fedora-update
%config(noreplace) %{_sysconfdir}/xdg/autostart/fedora-update.desktop

%changelog
* Mon Dec 07 2026 bautitobal <bautitobal11@gmail.com> - 0.1.0-5
- Keep the tray application title separate from the update status.
- Refresh tray status when updates finish, even while the terminal stays open.

* Tue Dec 01 2026 bautitobal <bautitobal11@gmail.com> - 0.1.0-4
- Flush pending D-Bus replies before exiting the tray applet.
- Test menu shutdown over pipe-based D-Bus peer connections.

* Tue Dec 01 2026 bautitobal <bautitobal11@gmail.com> - 0.1.0-3
- Recognize missing metadata signing keys when DNF suppresses the import prompt.

* Tue Dec 01 2026 bautitobal <bautitobal11@gmail.com> - 0.1.0-2
- Cancel tray checks before opening the updater and wait for discovery locks.
- Allow interactive approval of repository metadata keys in the user cache.
- Respect configured terminal preferences instead of an arbitrary fallback.

* Tue Dec 01 2026 bautitobal <bautitobal11@gmail.com> - 0.1.0-1
- Initial release.
