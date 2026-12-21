#!/usr/bin/env bash
# Makes dist/misiv-admin_VERSION_ARCH.deb, with Go and dpkg-deb, from the page in web/dist
# (make web first, or use make deb).
#
#   scripts/build-deb.sh                        for this machine
#   ARCH=arm64 VERSION=1.2.0 scripts/build-deb.sh
#
# Without VERSION it is the tag of the commit, or a version between the last tag and the next.
set -euo pipefail
umask 022
cd "$(dirname "$0")/.."

if [ ! -e web/dist/index.html ]; then
  echo "web/dist has no page: run make web first" >&2
  exit 1
fi

ARCH=${ARCH:-$(go env GOARCH)}
if [ -z "${VERSION:-}" ] && ! VERSION=$(git describe --tags --exact-match 2>/dev/null); then
  VERSION=$(git describe --tags --abbrev=0 2>/dev/null || echo 0.0.0)+git$(git log -1 --format=%cd --date=format:%Y%m%d%H%M%S).$(git rev-parse --short HEAD)
fi

root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
chmod 755 "$root"
doc=$root/usr/share/doc/misiv-admin
mkdir -p "$root/DEBIAN" "$root/usr/bin" "$root/usr/lib/systemd/system" "$root/usr/share/misiv-admin" "$doc" dist

GOOS=linux GOARCH=$ARCH CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$root/usr/bin/misiv-admin" ./cmd/misiv-admin
install -m 0644 packaging/misiv-admin.service "$root/usr/lib/systemd/system/"
install -m 0644 packaging/misiv-admin.conf "$root/usr/share/misiv-admin/"
install -m 0644 README.md "$doc/"

# The licenses of everything in the program, which have to come along: the Go modules, and the
# packages of the page that the build took in.
{
  echo "Misiv admin, https://github.com/gsid-nl/misiv-admin"
  echo "Copyright 2026 GSID. License: AGPL-3.0-only, or a commercial license from GSID."
  echo
  cat LICENSE
  GOOS=linux GOARCH=$ARCH CGO_ENABLED=0 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/misiv-admin | sort -u |
    while read -r module version dir; do
      printf '\n%s\n\nThis program contains %s %s, https://%s, with this license:\n\n' "$(printf '=%.0s' {1..78})" "$module" "$version" "$module"
      # LICENSE, or LICENSE.md and the like (github.com/philhofer/fwd); none stops the build.
      license=
      for file in "$dir"/LICENSE "$dir"/LICENSE.* "$dir"/COPYING "$dir"/COPYING.*; do
        [ -f "$file" ] && license=$file && break
      done
      cat "${license:?$module has no license file}"
    done
  echo
  echo "The standard library of Go has the same license as golang.org/x/crypto."
  node scripts/web-licenses.mjs
} >"$doc/copyright"

size=$(du -sk --exclude=DEBIAN "$root" | cut -f1)
sed -e "s/@VERSION@/${VERSION//-/\~}/" -e "s/@ARCH@/$ARCH/" -e "s/@SIZE@/$size/" packaging/debian/control >"$root/DEBIAN/control"
install -m 0755 packaging/debian/postinst packaging/debian/prerm packaging/debian/postrm "$root/DEBIAN/"

deb=dist/misiv-admin_${VERSION}_$ARCH.deb
dpkg-deb --root-owner-group -Zxz --build "$root" "$deb" >/dev/null
echo "$deb"
