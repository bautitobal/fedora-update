#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
if ! command -v rpmbuild >/dev/null; then
    echo 'rpmbuild was not found. Install rpm-build.' >&2
    exit 1
fi
version=$(awk '$1 == "Version:" {print $2; exit}' packaging/fedora-update.spec)
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo 'Invalid version in packaging/fedora-update.spec' >&2
    exit 1
fi
topdir="$PWD/build/rpmbuild"
mkdir -p -- "$topdir"/{BUILD,BUILDROOT,RPMS,SOURCES,SPECS,SRPMS}
# A whitelist prevents build output, private metadata and Git internals from
# entering the source archive. The SRPM works without a public Git repository.
tar --sort=name --owner=0 --group=0 --numeric-owner \
    --transform "s,^,fedora-update-$version/," \
    -czf "$topdir/SOURCES/fedora-update-$version.tar.gz" \
    cmd internal assets packaging scripts tests .github .copr \
    README.md LICENSE Makefile go.mod .gitignore
install -m644 packaging/fedora-update.spec "$topdir/SPECS/fedora-update.spec"
rpmbuild -bs --define "_topdir $topdir" "$topdir/SPECS/fedora-update.spec"
if [[ -n ${1:-} ]]; then
    mkdir -p -- "$1"
    cp -- "$topdir"/SRPMS/fedora-update-"$version"-*.src.rpm "$1/"
fi
