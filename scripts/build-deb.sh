#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

usage='Usage: build-deb.sh VERSION ARCH BINARY SYFT'
version="${1:?$usage}"
arch="${2:?$usage}"
binary="${3:?$usage}"
syft="${4:?$usage}"

root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
chmod 755 "$root"

install -d "$root/DEBIAN"
install -D -m 0755 "$binary" "$root/usr/bin/dredge-probe"
install -D -m 0755 "$syft" "$root/usr/lib/dredge-probe/syft"
install -D -m 0644 packaging/apt/52dredge-probe "$root/etc/apt/apt.conf.d/52dredge-probe"
for timer in apt-daily apt-daily-upgrade; do
  install -D -m 0644 "packaging/systemd/$timer.conf" "$root/usr/lib/systemd/system/$timer.timer.d/dredge-probe.conf"
done
install -D -m 0644 packaging/completions/dredge-probe.bash "$root/usr/share/bash-completion/completions/dredge-probe"
install -D -m 0644 packaging/completions/_dredge-probe "$root/usr/share/zsh/vendor-completions/_dredge-probe"
install -D -m 0644 LICENSE "$root/usr/share/doc/dredge-probe/copyright"
[ ! -f dist/THIRD_PARTY_NOTICES.txt ] || cat dist/THIRD_PARTY_NOTICES.txt >> "$root/usr/share/doc/dredge-probe/copyright"
install -m 0755 packaging/debian/postinst packaging/debian/postrm "$root/DEBIAN/"
printf '/etc/apt/apt.conf.d/52dredge-probe\n' > "$root/DEBIAN/conffiles"

cat > "$root/DEBIAN/control" <<CONTROL
Package: dredge-probe
Version: $version
Architecture: $arch
Maintainer: Kacper Miklaszewski <Miklakapi@users.noreply.github.com>
Section: admin
Priority: optional
Depends: openssh-server, passwd, unattended-upgrades
Recommends: bash-completion
Homepage: https://github.com/Miklakapi/dredge
Description: Lets dredge check this server for vulnerabilities
 Lists the installed packages with Syft, over SSH and without root, and installs
 the security updates at night.
CONTROL

mkdir -p dist
dpkg-deb --root-owner-group --build "$root" "dist/dredge-probe_${version}_${arch}.deb"
