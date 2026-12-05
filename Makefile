GO ?= go
PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
ifeq ($(PREFIX),$(HOME)/.local)
DATADIR ?= $(or $(XDG_DATA_HOME),$(PREFIX)/share)
else
DATADIR ?= $(PREFIX)/share
endif

export BINDIR DATADIR DESTDIR

.PHONY: build install
build:
	$(GO) build -o stodo ./src

# Quote the final executable path for the launcher, even for staged installs.
install: build
	@set -e; \
	case "$$BINDIR" in \
		''|[!/]*|*=*) echo "BINDIR must be an absolute path without '='" >&2; exit 1 ;; \
	esac; \
	install -d "$$DESTDIR$$BINDIR" "$$DESTDIR$$DATADIR/applications" \
		"$$DESTDIR$$DATADIR/icons/hicolor/scalable/apps"; \
	install -m 0755 stodo "$$DESTDIR$$BINDIR/stodo"; \
	install -m 0644 assets/stodo.svg "$$DESTDIR$$DATADIR/icons/hicolor/scalable/apps/stodo.svg"; \
	desktop=$$(mktemp); \
	trap 'rm -f "$$desktop"' 0; \
	executable=$$(printf '%s\n' "$$BINDIR/stodo" | \
		sed -e 's/\\/\\\\\\\\/g' -e 's/["`$$]/\\\\&/g' -e 's/%/%%/g'); \
	STODO_EXEC="$$executable" awk '/^Exec=/ { print "Exec=\"" ENVIRON["STODO_EXEC"] "\""; next } { print }' \
		stodo.desktop > "$$desktop"; \
	install -m 0644 "$$desktop" "$$DESTDIR$$DATADIR/applications/stodo.desktop"
