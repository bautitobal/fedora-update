PREFIX ?= $(HOME)/.local
DESTDIR ?=
GO ?= go
VERSION ?= 0.1.0
BINARY = build/fedora-update

.PHONY: all build test check install uninstall clean
all: build
build:
	mkdir -p build
	$(GO) build -buildvcs=false -trimpath -ldflags '-s -w -X main.version=$(VERSION)' -o $(BINARY) ./cmd/fedora-update

test:
	$(GO) test -buildvcs=false ./...

check: test
	$(GO) vet -buildvcs=false ./...
	mkdir -p build
	$(CC) tests/bridge_smoke.c $$(pkg-config --cflags --libs gio-2.0) -o build/bridge-smoke
	G_DEBUG=fatal-warnings ./build/bridge-smoke
	$(CC) tests/tray_shutdown.c $$(pkg-config --cflags --libs gio-unix-2.0) -o build/tray-shutdown
	G_DEBUG=fatal-warnings ./build/tray-shutdown
	G_DEBUG=fatal-warnings ./build/tray-shutdown group

install: build
	install -Dm755 $(BINARY) "$(DESTDIR)$(PREFIX)/bin/fedora-update"
	install -Dm644 packaging/fedora-update.desktop "$(DESTDIR)$(PREFIX)/share/applications/fedora-update.desktop"
	install -Dm644 assets/fedora-update.svg "$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/fedora-update.svg"
	install -Dm644 assets/fedora-update-updates.svg "$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/fedora-update-updates.svg"
	install -Dm644 packaging/config.json "$(DESTDIR)$(PREFIX)/share/doc/fedora-update/config.json"
	install -Dm644 README.md "$(DESTDIR)$(PREFIX)/share/doc/fedora-update/README.md"
	install -Dm644 LICENSE "$(DESTDIR)$(PREFIX)/share/licenses/fedora-update/LICENSE"

uninstall:
	rm -f "$(DESTDIR)$(PREFIX)/bin/fedora-update"
	rm -f "$(DESTDIR)$(PREFIX)/share/applications/fedora-update.desktop"
	rm -f "$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/fedora-update.svg"
	rm -f "$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/fedora-update-updates.svg"
	rm -f "$(DESTDIR)$(PREFIX)/share/doc/fedora-update/config.json" "$(DESTDIR)$(PREFIX)/share/doc/fedora-update/README.md"
	rm -f "$(DESTDIR)$(PREFIX)/share/licenses/fedora-update/LICENSE"

clean:
	rm -rf build

.PHONY: srpm
srpm:
	./scripts/make-srpm.sh
