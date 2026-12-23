GO ?= go
GOOS ?= $(shell $(GO) env GOOS)
GOARCH ?= $(shell $(GO) env GOARCH)
DIST ?= dist
MYGO = $(GO) run github.com/egoist/mygo/cmd/mygo@$(shell $(GO) list -m -f '{{.Version}}' github.com/egoist/mygo)

OUT = $(DIST)/$(GOOS)-$(GOARCH)
EXE = $(if $(filter windows,$(GOOS)),.exe)
MACOS_CONTENTS = $(OUT)/HakoLink.app/Contents
LINUX_SHARE = $(OUT)/share
LINUX_ICONS = $(LINUX_SHARE)/icons/hicolor
PLATFORMS = darwin-amd64 darwin-arm64 linux-amd64 linux-arm64 windows-amd64 windows-arm64

.PHONY: build cli desktop darwin linux windows all $(PLATFORMS)

build: cli desktop

.PHONY: i18n i18n-check

i18n:
	$(MYGO) generate

i18n-check:
	$(MYGO) i18n check
	$(GO) test ./internal/desktop/locales

cli:
	mkdir -p "$(OUT)"
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build -trimpath -o "$(OUT)/hakolink$(EXE)" ./cmd/hakolink

desktop:
ifeq ($(GOOS),darwin)
	mkdir -p "$(MACOS_CONTENTS)/MacOS" "$(MACOS_CONTENTS)/Resources"
	read -r version build < internal/buildinfo/VERSION && \
		sed -e "s/@VERSION@/$${version%%-*}/" -e "s/@BUNDLE_BUILD@/$$build/" \
			packaging/macos/Info.plist > "$(MACOS_CONTENTS)/Info.plist"
	cp -R packaging/macos/*.lproj "$(MACOS_CONTENTS)/Resources/"
	cp assets/App/Desktop/HakoLink-App-Light.icns "$(MACOS_CONTENTS)/Resources/HakoLink.icns"
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build -trimpath -o "$(MACOS_CONTENTS)/MacOS/hakolink" .
else ifeq ($(GOOS),linux)
	mkdir -p "$(LINUX_SHARE)/applications" "$(LINUX_ICONS)/scalable/apps" "$(LINUX_ICONS)/48x48/apps"
	cp packaging/linux/hakolink-desktop.desktop "$(LINUX_SHARE)/applications/"
	cp assets/App/Desktop/HakoLink-App-Light-Desktop.svg "$(LINUX_ICONS)/scalable/apps/hakolink-desktop.svg"
	cp assets/App/Desktop/HakoLink-App-Light-Desktop-48.png "$(LINUX_ICONS)/48x48/apps/hakolink-desktop.png"
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build -trimpath -o "$(OUT)/hakolink-desktop" .
else ifeq ($(GOOS),windows)
	mkdir -p "$(OUT)"
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build -trimpath -ldflags="-H=windowsgui" -o "$(OUT)/hakolink-desktop.exe" .
else
	@echo "Desktop builds support GOOS=darwin, linux, or windows" >&2; exit 1
endif

darwin: darwin-amd64 darwin-arm64
linux: linux-amd64 linux-arm64
windows: windows-amd64 windows-arm64
all: darwin linux windows

$(PLATFORMS):
	$(MAKE) build GOOS=$(word 1,$(subst -, ,$@)) GOARCH=$(word 2,$(subst -, ,$@))
