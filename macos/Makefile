# Builds .build/toe.app. Needs go, zig 0.17 and the Command Line Tools, not full Xcode

GHOSTTY_TAG = v1.4.0
GHOSTTY_COMMIT = 83fb95624b0439ee660c2679b43b38c8b63769cd

# Relative, as the recipes would split a path with spaces in it
BUILD = .build
GHOSTTY = $(BUILD)/ghostty
# Named after what Ghostty is built from, as switching branches changes the patch's date
GHOSTTY_BUILT = $(GHOSTTY)-$(GHOSTTY_COMMIT)-$(shell cksum <ghostty.patch | cut -d' ' -f1).stamp
APP = $(BUILD)/toe.app
BIN = $(APP)/Contents/MacOS
RES = $(APP)/Contents/Resources

GO ?= go

.PHONY: all build test clean

all: build

build: $(GHOSTTY_BUILT)
	rm -rf $(APP)
	mkdir -p $(BIN) $(RES)
	cp resources/Info.plist $(APP)/Contents/
	plutil -replace CFBundleShortVersionString \
		-string "$$(git describe --tags --always | sed 's/^v//')" $(APP)/Contents/Info.plist
	cp -R resources/*.lproj resources/toe-app $(RES)/
	cp -R $(GHOSTTY)/zig-out/share/ghostty $(GHOSTTY)/zig-out/share/terminfo $(RES)/
	swift icon.swift ../docs/img/logo.png $(BUILD)/toe.iconset
	iconutil -c icns -o $(RES)/toe.icns $(BUILD)/toe.iconset
	cd .. && $(GO) build -o macos/$(BIN)/toe ./cmd/toe
	swift build -c release --product toe-host
	cp "$$(swift build -c release --show-bin-path)/toe-host" $(BIN)/
	codesign --force --sign - $(BIN)/toe
	codesign --force --sign - $(APP)

# Opens windows for a few seconds; swift test --skip Integration runs only the unit tests
test: build
	swift test

# Removes Ghostty as well, which takes minutes to build again
clean:
	rm -rf $(BUILD)

# Ghostty's include directory also holds libghostty-vt headers that its module map rejects, so
# only the two needed files are copied
$(GHOSTTY_BUILT):
	rm -rf $(GHOSTTY) $(GHOSTTY)-*.stamp
	mkdir -p $(BUILD)/include
	git clone --depth 1 --branch $(GHOSTTY_TAG) https://github.com/ghostty-org/ghostty $(GHOSTTY)
	test "$$(git -C $(GHOSTTY) rev-parse HEAD)" = $(GHOSTTY_COMMIT)
	git -C $(GHOSTTY) apply ../../ghostty.patch
	cd $(GHOSTTY) && zig build -Doptimize=ReleaseFast -Dapp-runtime=none \
		-Demit-xcframework=false -Demit-macos-app=false -Demit-docs=false \
		-Dsentry=false -Di18n=false
	cp $(GHOSTTY)/include/ghostty.h $(GHOSTTY)/include/module.modulemap $(BUILD)/include/
	touch $@
