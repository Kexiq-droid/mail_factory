#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
VERSION="${VERSION:-0.1.0-dev}"
APP_NAME="MailPilot"
BUNDLE_ID="app.mailpilot.local"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"

if ! command -v go >/dev/null 2>&1; then
  echo "Go is required to build the macOS app" >&2
  exit 1
fi
if [ ! -d frontend/node_modules ]; then
  (cd frontend && npm ci --no-audit --no-fund)
fi
(cd frontend && npm run build)

LDFLAGS="-s -w -X github.com/mailpilot-app/mailpilot/internal/config.Version=${VERSION} -X github.com/mailpilot-app/mailpilot/internal/config.Commit=${COMMIT}"
mkdir -p dist
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags "$LDFLAGS" -o "dist/${APP_NAME}-arm64" ./cmd/mailpilot
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "$LDFLAGS" -o "dist/${APP_NAME}-amd64" ./cmd/mailpilot
if command -v lipo >/dev/null 2>&1; then
  lipo -create "dist/${APP_NAME}-arm64" "dist/${APP_NAME}-amd64" -output "dist/${APP_NAME}-universal"
fi

make_bundle() {
  local arch="$1"
  local binary="$2"
  local app="dist/${APP_NAME}-${arch}.app"
  rm -rf "$app"
  mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
  cp "$binary" "$app/Contents/MacOS/${APP_NAME}"
  chmod +x "$app/Contents/MacOS/${APP_NAME}"
  cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key><string>${APP_NAME}</string>
  <key>CFBundleIdentifier</key><string>${BUNDLE_ID}</string>
  <key>CFBundleVersion</key><string>${VERSION}</string>
  <key>CFBundleShortVersionString</key><string>${VERSION}</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleExecutable</key><string>${APP_NAME}</string>
  <key>LSMinimumSystemVersion</key><string>11.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>LSApplicationCategoryType</key><string>public.app-category.productivity</string>
</dict></plist>
PLIST
  if command -v iconutil >/dev/null 2>&1 && [ -d assets/${APP_NAME}.iconset ]; then
    iconutil -c icns "assets/${APP_NAME}.iconset" -o "$app/Contents/Resources/${APP_NAME}.icns"
    /usr/libexec/PlistBuddy -c "Add :CFBundleIconFile string ${APP_NAME}" "$app/Contents/Info.plist" || true
  fi
  if [ -n "${CODESIGN_IDENTITY:-}" ]; then
    codesign --deep --force --options runtime --sign "$CODESIGN_IDENTITY" "$app"
  else
    echo "Codesign skipped: set CODESIGN_IDENTITY to sign ${app}."
  fi
  if [ -n "${NOTARY_PROFILE:-}" ] && [ -n "${CODESIGN_IDENTITY:-}" ]; then
    ditto -c -k --keepParent "$app" "dist/${APP_NAME}-${arch}.zip"
    xcrun notarytool submit "dist/${APP_NAME}-${arch}.zip" --keychain-profile "$NOTARY_PROFILE" --wait
    xcrun stapler staple "$app"
  fi
  ditto -c -k --keepParent "$app" "dist/${APP_NAME}-${VERSION}-${arch}.zip"
}
make_bundle "arm64" "dist/${APP_NAME}-arm64"
make_bundle "amd64" "dist/${APP_NAME}-amd64"
if [ -f "dist/${APP_NAME}-universal" ]; then
  make_bundle "universal" "dist/${APP_NAME}-universal"
fi
echo "macOS builds are in dist/"
echo "Signing and notarization are only performed when CODESIGN_IDENTITY and NOTARY_PROFILE are set."
