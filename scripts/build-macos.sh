#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
[ "$(uname -s)" = Darwin ] || { echo 'Ejecuta este script en macOS.' >&2; exit 1; }
version=${1:-}
linker_flags='-s -w'
if [ -n "$version" ]; then
    if ! printf '%s\n' "$version" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then
        echo 'La versión debe tener el formato vX.Y.Z.' >&2
        exit 1
    fi
    linker_flags="$linker_flags -X github.com/adelylria/animenow/backend/updater.version=$version"
fi

pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend build

bundle=dist/animenow.app/Contents
mkdir -p "$bundle/MacOS" "$bundle/Resources"
export MACOSX_DEPLOYMENT_TARGET=13.0
CGO_ENABLED=1 go build -buildvcs=false -mod=readonly -tags production -trimpath -ldflags="$linker_flags" -o "$bundle/MacOS/animenow" .
cp packaging/macos/Info.plist "$bundle/Info.plist"
cp packaging/macos/animenow.icns "$bundle/Resources/animenow.icns"
if [ -n "$version" ]; then
    /usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString ${version#v}" "$bundle/Info.plist"
    /usr/libexec/PlistBuddy -c "Set :CFBundleVersion ${version#v}" "$bundle/Info.plist"
fi
codesign --force --sign - dist/animenow.app
codesign --verify --strict dist/animenow.app
echo 'dist/animenow.app'

if [ -n "$version" ]; then
    archive="dist/animenow-macos-$(go env GOARCH).zip"
    ditto -c -k --norsrc --keepParent dist/animenow.app "$archive"
    echo "$archive"
fi
