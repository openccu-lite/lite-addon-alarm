#!/bin/sh
#
#   Builds the addon packages: dist/alarm-<arch>-<version>.tar.gz and .sha256 for aarch64, x86_64
#   and armv7l (the asset names openccu-lite's catalogue resolves by uname -m).
#
#     VERSION=0.1.0 scripts/build.sh            # all three
#     ARCHES=x86_64 scripts/build.sh            # one
#
#     SKIP_UI=1 scripts/build.sh                # keep addon/alarm/app as it is
#
#   The page is built with npm in ui/ and copied to addon/alarm/app (the daemon serves it at
#   /addons/alarm/); the manifest's icons, the 503 page and the proxy rule are tracked in
#   addon/alarm/www and addon/alarm/etc. The daemon is a static Go binary (CGO_ENABLED=0) per
#   architecture.
#
set -e
cd "$(dirname "$0")/.."
VERSION=${VERSION:-0.0.0-dev}
ARCHES=${ARCHES:-aarch64 x86_64 armv7l}
GO=${GO:-go}

if [ -z "$SKIP_UI" ]; then
    (cd ui && npm ci --no-audit --no-fund && npm run build)
    rm -rf addon/alarm/app
    mkdir -p addon/alarm/app
    cp -a ui/dist/. addon/alarm/app/
fi
cp -a addon/static/. addon/alarm/www/
printf 'VERSION_ADDON=%s\n' "$VERSION" > addon/alarm/versions

mkdir -p dist
for arch in $ARCHES; do
    case $arch in
        aarch64) goarch=arm64; goarm= ;;
        x86_64) goarch=amd64; goarm= ;;
        armv7l) goarch=arm; goarm=7 ;;
        *) echo "unknown architecture $arch" >&2; exit 1 ;;
    esac
    mkdir -p addon/alarm/bin
    rm -f addon/alarm/bin/alarm
    CGO_ENABLED=0 GOOS=linux GOARCH=$goarch GOARM=$goarm $GO build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o addon/alarm/bin/alarm ./cmd/alarm

    out=dist/alarm-$arch-$VERSION.tar.gz
    stage=$(mktemp -d)
    cp -a addon/update_script addon/openccu-lite.json addon/alarm "$stage/"
    rm -rf "$stage/alarm/var"
    find "$stage" \( -name '._*' -o -name '.DS_Store' \) -exec rm -f {} +
    chmod 755 "$stage/update_script" "$stage/alarm/rc.d" "$stage/alarm/bin/alarm"
    test -f "$stage/alarm/etc/lighttpd.conf"
    test -f "$stage/alarm/app/index.html"
    COPYFILE_DISABLE=1 tar --owner=root --group=root --sort=name --mtime='2026-01-01 00:00Z' -czf "$out" -C "$stage" .
    rm -rf "$stage"
    (cd dist && sha256sum "$(basename "$out")" > "$(basename "$out").sha256")
    echo "built $out"
done
