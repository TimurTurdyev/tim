# Окно tim. На Mac - приложение в ~/Applications, на Linux - программа в ~/.local/bin с ярлыком в меню.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
# По номеру сборки macOS понимает, что значок пора перечитать.
BUILD   := $(shell git rev-list --count HEAD 2>/dev/null || echo 1)
TSC     := npx -y -p typescript@5.9 tsc
# Папку .noindex не видит Spotlight: в поиске остается одна установленная программа.
APP     := build/app.noindex/tim.app
SYSTEM  := $(shell uname -s)

ifeq ($(SYSTEM),Darwin)
export MACOSX_DEPLOYMENT_TARGET := 13.0
export CGO_CFLAGS  := -mmacosx-version-min=13.0
export CGO_LDFLAGS := -mmacosx-version-min=13.0
endif

.PHONY: build install check types

build:
	mkdir -p build
	go build -tags production -trimpath -ldflags "-s -w" -o build/tim-desktop .
ifeq ($(SYSTEM),Darwin)
	rm -rf build/app.iconset
	mkdir -p $(APP)/Contents/MacOS $(APP)/Contents/Resources build/app.iconset
	cp build/tim-desktop $(APP)/Contents/MacOS/
	sed -e 's/@VERSION@/$(VERSION)/' -e 's/@BUILD@/$(BUILD)/' Info.plist > $(APP)/Contents/Info.plist
# Без размеров 16 и 32: такие картинки macOS кладет на серую подложку, а крупные уменьшает сама.
	for s in 128 256 512; do \
		sips -z $$s $$s icon/app.png --out build/app.iconset/icon_$${s}x$$s.png >/dev/null; \
		sips -z $$((s*2)) $$((s*2)) icon/app.png --out build/app.iconset/icon_$${s}x$$s@2x.png >/dev/null; \
	done
	iconutil -c icns build/app.iconset -o $(APP)/Contents/Resources/app.icns
	codesign --force --sign - $(APP)
endif

# Запущенную программу не трогает: новая версия откроется после выхода из старой.
install: build
ifeq ($(SYSTEM),Darwin)
	mkdir -p $(HOME)/Applications
	ditto $(APP) $(HOME)/Applications/tim.app
# По дате папки система замечает новый значок.
	touch $(HOME)/Applications/tim.app
	@echo "окно: $(HOME)/Applications/tim.app"
else
	install -D build/tim-desktop $(HOME)/.local/bin/tim-desktop
	install -D -m 644 icon/app.png $(HOME)/.local/share/icons/hicolor/1024x1024/apps/tim-desktop.png
	install -D -m 644 tim-desktop.desktop $(HOME)/.local/share/applications/tim-desktop.desktop
endif

# Типы страницы и сценарий в скрытом окне: сборка с тегом mcp сама нажимает и читает страницу.
check: types
	go vet ./...
	go vet -tags mcp ./...
	go test ./...
	go build -tags mcp -o build/tim-desktop-check .
	python3 check.py
	python3 check.py --sites
	python3 check.py --once
	python3 check.py --web
	python3 check.py --domain
	python3 check.py --overview
	python3 check.py --servers
	python3 check.py --requests

types:
	$(TSC) -p ui/jsconfig.json
