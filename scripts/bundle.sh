#!/bin/sh
# Bundles Lilt as a .app, which is what makes it a Mac app rather than a
# binary that opens a terminal window: a bundle is what gives the process a
# name in the Dock, a menu bar, and permission to speak.
#
#   ./scripts/bundle.sh            # builds ./dist/Lilt.app
#   ./scripts/bundle.sh --install  # and copies it to /Applications
set -eu

cd "$(dirname "$0")/.."
name="Lilt"
dist="dist"
app="$dist/$name.app"

# The bundle's version is the app's own version, read from the one place it
# is written, so 「关于」 and Finder never disagree.
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/domain/release.go)
version=${version:-0.0.0}
build=$(printf '%s' "$version" | awk -F. '{printf "%d%02d%02d", $1, $2, $3}')

# A universal binary, so the same bundle runs on Intel and Apple silicon.
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath \
	-ldflags "-s -w" -o "$dist/$name.arm64" .
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath \
	-ldflags "-s -w" -o "$dist/$name.amd64" .
lipo -create -output "$dist/$name" "$dist/$name.arm64" "$dist/$name.amd64"
rm -f "$dist/$name.arm64" "$dist/$name.amd64"

rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
mv "$dist/$name" "$app/Contents/MacOS/$name"
cp assets/Lilt.icns "$app/Contents/Resources/Lilt.icns"

cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Lilt</string>
	<key>CFBundleDisplayName</key><string>Lilt</string>
	<key>CFBundleIdentifier</key><string>com.lilt.app</string>
	<key>CFBundleExecutable</key><string>Lilt</string>
	<key>CFBundleIconFile</key><string>Lilt</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>$version</string>
	<key>CFBundleVersion</key><string>$build</string>
	<key>LSMinimumSystemVersion</key><string>12.0</string>
	<key>NSHighResolutionCapable</key><true/>
	<key>NSMicrophoneUsageDescription</key><string>检查发音时需要使用麦克风录下你的朗读，以标出读错或漏读的单词。录音只在本机临时处理，检查完即删除。</string>
	<key>NSSupportsAutomaticGraphicsSwitching</key><true/>
</dict>
</plist>
PLIST

# An ad-hoc signature is enough for local use and keeps Gatekeeper quiet
# about a bundle it has never seen.
codesign --force --sign - "$app" >/dev/null 2>&1 || \
	echo "bundle.sh: unsigned; right click, Open, once." >&2

echo "$app"

if [ "${1:-}" = "--install" ]; then
	rm -rf "/Applications/$name.app"
	cp -R "$app" "/Applications/$name.app"
	echo "/Applications/$name.app"
fi
