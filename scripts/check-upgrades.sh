#!/bin/sh
# Run on disposable containers with two unsigned, locally built packages.
# No host package installation, bind mount, container network or signing key.
set -eu
dir=${1:?usage: sh scripts/check-upgrades.sh path-to-starter-dist/linux}
cd "$dir"
for format in deb rpm; do
    set -- *-1-amd64."$format" *-2-amd64."$format"
    test "$#" -eq 2
    test -f "$1"
    test -f "$2"
    if [ "$format" = deb ]; then
        images="debian:bookworm-slim ubuntu:24.04"
        commands='dpkg -i first.deb; test -x "/usr/bin/$pkg"; dpkg -i second.deb; "/usr/bin/$pkg" -help; dpkg -r "$pkg"'
    else
        images="fedora:latest opensuse/tumbleweed:latest"
        commands='rpm --nosignature -i first.rpm; test -x "/usr/bin/$pkg"; rpm --nosignature -U second.rpm; "/usr/bin/$pkg" -help; rpm -e "$pkg"'
    fi
    for image in $images; do
      tar cf - "$1" "$2" | docker run --rm --network none -i "$image" sh -ec '
        mkdir /packages
        cd /packages
        tar xf -
        mv "$1" "first.$3"
        mv "$2" "second.$3"
        if [ "$3" = deb ]; then
            pkg=$(dpkg-deb -f first.deb Package)
        else
            pkg=$(rpm -qp --qf "%{NAME}" first.rpm)
        fi
        mkdir -p "/root/.config/$pkg"
        echo preserved >"/root/.config/$pkg/test"
        '"$commands"'
        test ! -e "/usr/bin/$pkg"
        grep -q preserved "/root/.config/$pkg/test"
    ' check "$1" "$2" "$format"
    done
done
