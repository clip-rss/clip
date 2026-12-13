#!/usr/bin/env bash
#
# Build a macOS release of Clip: signed (optionally notarized) .app and .dmg,
# the update ZIP the in-app updater expects, SHA256SUMS and metadata-macos.json.
#
# Run this on macOS. Signing and disk images need a Mac; cross-compiling from
# Windows only proves that the Go code builds.
#
#   ./scripts/build-release-macos.sh
#   ./scripts/build-release-macos.sh --arch universal
#   ./scripts/build-release-macos.sh --sign "Developer ID Application: Jane Doe (TEAMID)" \
#       --notarize clip-notary
#
# Notarization needs a Developer ID identity and notarytool credentials stored
# in the keychain first:
#
#   xcrun notarytool store-credentials clip-notary --apple-id ... \
#       --team-id ... --password ...
#
# Without --notarize the app is signed with mygo.json's macos.signingIdentity
# (ad hoc when unset), and Gatekeeper blocks it on other Macs.
#
# Output defaults to bin/dist. SHA256SUMS is merged with any existing file so
# Windows and macOS artifacts can be collected in one directory; the update ZIP
# is named Clip-darwin-<arch>.zip because internal/nativeupdate selects assets
# by the platform and architecture in the name.

set -euo pipefail

usage() {
    cat <<'EOF'
Build a macOS release of Clip: signed (optionally notarized) .app and .dmg,
the update ZIP the in-app updater expects, SHA256SUMS and metadata-macos.json.

Run this on macOS. Without --notarize the app is signed with mygo.json's
macos.signingIdentity (ad hoc when unset), and Gatekeeper blocks it on other
Macs. Notarization needs notarytool credentials stored in the keychain first:

  xcrun notarytool store-credentials clip-notary --apple-id ... \
      --team-id ... --password ...

Output defaults to bin/dist. SHA256SUMS is merged with any existing file so
Windows and macOS artifacts can be collected in one directory.

Options:
  -a, --arch ARCH         arm64 (default), amd64 or universal
  -s, --sign IDENTITY     codesign identity; defaults to $SIGN_IDENTITY,
                          then mygo.json's macos.signingIdentity, then ad hoc
  -n, --notarize PROFILE  notarize with this notarytool keychain profile;
                          defaults to $NOTARY_PROFILE
  -o, --output DIR        output directory (default: bin/dist)
      --skip-vet          skip "go tool mygo vet"
  -h, --help              show this help
EOF
}

die() {
    printf 'error: %s\n' "$*" >&2
    exit 1
}

note() {
    printf '==> %s\n' "$*"
}

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

ARCH="arm64"
SIGN_OVERRIDE="${SIGN_IDENTITY:-}"
NOTARY_PROFILE="${NOTARY_PROFILE:-}"
OUTPUT="bin/dist"
SKIP_VET=0

while [ $# -gt 0 ]; do
    case "$1" in
        -a|--arch)
            [ $# -ge 2 ] || die "$1 needs a value"
            ARCH="$2"; shift 2 ;;
        -s|--sign)
            [ $# -ge 2 ] || die "$1 needs a value"
            SIGN_OVERRIDE="$2"; shift 2 ;;
        -n|--notarize)
            [ $# -ge 2 ] || die "$1 needs a value"
            NOTARY_PROFILE="$2"; shift 2 ;;
        -o|--output)
            [ $# -ge 2 ] || die "$1 needs a value"
            OUTPUT="$2"; shift 2 ;;
        --skip-vet)
            SKIP_VET=1; shift ;;
        -h|--help)
            usage; exit 0 ;;
        *)
            die "unknown option: $1 (try --help)" ;;
    esac
done

case "$ARCH" in
    arm64|amd64|universal) ;;
    *) die "unsupported arch: $ARCH (use arm64, amd64 or universal)" ;;
esac

[ "$(uname -s)" = "Darwin" ] || die "macOS release builds must run on macOS"

for tool in go plutil ditto codesign shasum hdiutil unzip; do
    command -v "$tool" >/dev/null 2>&1 || die "missing required tool: $tool"
done
if [ -n "$NOTARY_PROFILE" ]; then
    command -v xcrun >/dev/null 2>&1 || die "notarization needs xcrun (install Xcode)"
    xcrun --find notarytool >/dev/null 2>&1 || die "xcrun cannot find notarytool (install Xcode)"
    xcrun --find stapler >/dev/null 2>&1 || die "xcrun cannot find stapler (install Xcode)"
fi

config_value() {
    # plutil prints an error for a missing key; callers treat that as empty.
    plutil -extract "$1" raw -o - mygo.json 2>/dev/null || true
}

NAME="$(config_value name)"
VERSION="$(config_value version)"
IDENTIFIER="$(config_value identifier)"
OUT_ROOT="$(config_value out)"
[ -n "$NAME" ] || die "mygo.json is missing name"
[ -n "$VERSION" ] || die "mygo.json is missing version"
[ -n "$OUT_ROOT" ] || OUT_ROOT="dist"
SLUG="$(config_value slug)"
[ -n "$SLUG" ] || SLUG="$(printf '%s' "$NAME" | tr '[:upper:]' '[:lower:]')"

BUILD_DIR="$OUT_ROOT/darwin-$ARCH"
APP="$BUILD_DIR/$NAME.app"

# The identity mygo will sign with: -sign/--sign, then $SIGN_IDENTITY, then the
# config file, then mygo's ad hoc default.
IDENTITY="${SIGN_OVERRIDE:-$(config_value macos.signingIdentity)}"
[ -n "$IDENTITY" ] || IDENTITY="-"

SIGN_ARGS=()
if [ -n "$SIGN_OVERRIDE" ]; then
    SIGN_ARGS=(-sign "$SIGN_OVERRIDE")
fi

mygo_build() {
    go tool mygo build "$@"
}

if [ -n "$NOTARY_PROFILE" ] && [ "$IDENTITY" = "-" ]; then
    die "notarization needs a Developer ID identity: pass --sign or set macos.signingIdentity"
fi

export GOTOOLCHAIN="go1.27.3"
# mygo_nowebview is a Windows-only framework tag; macOS needs production only.
export GOFLAGS="-tags=production"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/clip-macos-release.XXXXXX")"
cleanup() {
    rm -rf "$WORK"
}
trap cleanup EXIT

mkdir -p "$OUTPUT"

DMG=""

if [ "$SKIP_VET" -eq 0 ]; then
    note "Checking native UI lifetimes"
    go tool mygo vet ./cmd
fi

if [ -n "$NOTARY_PROFILE" ]; then
    note "Building $NAME.app for darwin/$ARCH (signed, notarized below)"
    mygo_build -platform "darwin/$ARCH" -skip-dmg -skip-notarize ${SIGN_ARGS[@]+"${SIGN_ARGS[@]}"}

    [ -d "$APP" ] || die "build did not produce $APP"

    note "Notarizing and stapling $NAME.app"
    app_zip="$WORK/$NAME-notarize.zip"
    ditto -c -k --keepParent "$APP" "$app_zip"
    xcrun notarytool submit "$app_zip" --keychain-profile "$NOTARY_PROFILE" --wait --timeout 30m
    xcrun stapler staple "$APP"
    xcrun stapler validate "$APP"

    note "Creating and notarizing the disk image"
    stage="$WORK/dmg-stage"
    mkdir -p "$stage"
    ditto "$APP" "$stage/$NAME.app"
    ln -s /Applications "$stage/Applications"
    DMG_TITLE="$(config_value macos.dmgTitle)"
    [ -n "$DMG_TITLE" ] || DMG_TITLE="$NAME"
    if [ "$ARCH" = "universal" ]; then
        DMG_NAME="$SLUG-$VERSION.dmg"
    else
        DMG_NAME="$SLUG-$VERSION-$ARCH.dmg"
    fi
    DMG="$WORK/$DMG_NAME"
    hdiutil create -volname "$DMG_TITLE" -srcfolder "$stage" -ov -format UDZO "$DMG"
    codesign --force --timestamp --sign "$IDENTITY" "$DMG"
    xcrun notarytool submit "$DMG" --keychain-profile "$NOTARY_PROFILE" --wait --timeout 30m
    xcrun stapler staple "$DMG"
    xcrun stapler validate "$DMG"
else
    note "Building $NAME.app and .dmg for darwin/$ARCH"
    mygo_build -platform "darwin/$ARCH" -skip-notarize ${SIGN_ARGS[@]+"${SIGN_ARGS[@]}"}

    [ -d "$APP" ] || die "build did not produce $APP"
    if [ "$ARCH" = "universal" ]; then
        DMG="$BUILD_DIR/$SLUG-$VERSION.dmg"
    else
        DMG="$BUILD_DIR/$SLUG-$VERSION-$ARCH.dmg"
    fi
    [ -f "$DMG" ] || die "build did not produce $DMG"
fi

note "Verifying the code signature"
codesign --verify --deep --strict --verbose=2 "$APP"

if [ -n "$NOTARY_PROFILE" ]; then
    note "Assessing Gatekeeper acceptance"
    spctl --assess --type execute --verbose=4 "$APP"
else
    if [ "$IDENTITY" = "-" ]; then
        printf 'warning: ad hoc signature: Gatekeeper blocks this build on other Macs\n' >&2
    else
        printf 'warning: not notarized: Gatekeeper may block this build on other Macs\n' >&2
    fi
fi

# The updater installs a ZIP holding exactly one .app; ditto keeps the bundle
# layout, symlinks and permissions the signature seals.
UPDATE_ZIP="$WORK/$NAME-darwin-$ARCH.zip"
note "Creating update archive $NAME-darwin-$ARCH.zip"
# --norsrc --noextattr keep extended attributes out of the archive. Without
# them ditto stores each xattr as an AppleDouble "._name" sibling file; a plain
# ZIP extractor (the Go updaters, unzip) writes those back into the bundle as
# regular files, which breaks the code signature seal ("a sealed resource is
# missing or invalid") and makes macOS refuse notifications and launch.
COPYFILE_DISABLE=1 ditto -c -k --keepParent --norsrc --noextattr "$APP" "$UPDATE_ZIP"

if unzip -Z1 "$UPDATE_ZIP" | grep -qE '(^|/)\._'; then
    die "update archive contains AppleDouble metadata; the signature would break after extraction"
fi

count="$(unzip -Z1 "$UPDATE_ZIP" | awk -F/ '$1 ~ /\.app$/{print $1}' | sort -u | wc -l | tr -d ' ')"
[ "$count" = "1" ] || die "update archive must contain exactly one .app, found $count"

cp -f "$UPDATE_ZIP" "$OUTPUT/"
cp -f "$DMG" "$OUTPUT/"
ZIP_OUT="$OUTPUT/$(basename "$UPDATE_ZIP")"
DMG_OUT="$OUTPUT/$(basename "$DMG")"

note "Writing SHA256SUMS"
ours="$WORK/sha256-ours"
: > "$ours"
for file in "$ZIP_OUT" "$DMG_OUT"; do
    printf '%s  %s\n' "$(shasum -a 256 "$file" | awk '{print $1}')" "$(basename "$file")" >> "$ours"
done
if [ -f "$OUTPUT/SHA256SUMS" ]; then
    # Keep entries for other platforms, replace ours by asset name.
    awk 'FNR==NR { if (NF >= 2) skip[$2] = 1; next }
         !(NF >= 2 && ($2 in skip))' "$ours" "$OUTPUT/SHA256SUMS" > "$WORK/sha256-merged"
    cat "$ours" >> "$WORK/sha256-merged"
    sort -k2 "$WORK/sha256-merged" > "$OUTPUT/SHA256SUMS"
else
    cp "$ours" "$OUTPUT/SHA256SUMS"
fi
chmod 644 "$OUTPUT/SHA256SUMS"

note "Writing metadata-macos.json"
app_binary="$(find "$APP/Contents/MacOS" -maxdepth 1 -type f -perm -111 -print -quit)"
[ -n "$app_binary" ] || die "cannot find the executable inside $APP"
notarized=false
[ -n "$NOTARY_PROFILE" ] && notarized=true
cat > "$OUTPUT/metadata-macos.json" <<EOF
{
  "builtAt": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "goVersion": "$(go version)",
  "goToolchain": "$GOTOOLCHAIN",
  "buildTags": "$GOFLAGS",
  "productName": "$NAME",
  "identifier": "$IDENTIFIER",
  "version": "$VERSION",
  "arch": "$ARCH",
  "executable": "$(basename "$app_binary")",
  "executableSHA256": "$(shasum -a 256 "$app_binary" | awk '{print $1}')",
  "updateAsset": "$(basename "$ZIP_OUT")",
  "updateAssetSHA256": "$(shasum -a 256 "$ZIP_OUT" | awk '{print $1}')",
  "dmg": "$(basename "$DMG_OUT")",
  "dmgSHA256": "$(shasum -a 256 "$DMG_OUT" | awk '{print $1}')",
  "signing": "$IDENTITY",
  "notarized": $notarized,
  "os": "macOS $(sw_vers -productVersion)",
  "archName": "$(uname -m)",
  "host": "$(hostname)"
}
EOF

note "Artifacts in $OUTPUT"
ls -l "$ZIP_OUT" "$DMG_OUT" "$OUTPUT/SHA256SUMS" "$OUTPUT/metadata-macos.json"
printf '\nUpdate asset: %s\nSHA256: %s\n' \
    "$(basename "$ZIP_OUT")" \
    "$(shasum -a 256 "$ZIP_OUT" | awk '{print $1}')"
