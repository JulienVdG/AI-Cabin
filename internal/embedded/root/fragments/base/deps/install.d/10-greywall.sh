#!/bin/sh
set -e

# Install the greywall sandbox binary, the greyproxy CA certificate (HTTPS
# inspection) and the greybash wrapper. install is used instead of cp so the
# executable bit is set explicitly: Materialize writes fragments as 0644.
# The greywall binary is picked by the image arch (dpkg), never by uname:
# uname reports the host kernel arch, wrong for cross-arch images (an amd64
# image on an arm64 host), so the slot selection must happen here where the
# image arch is knowable.
ROOT=/opt/ai-cabin-deps
HOST_DEPS=$ROOT/host-deps

ARCH=$(dpkg --print-architecture)

if [ ! -f "$HOST_DEPS/$ARCH/greywall" ]; then
  echo "ERROR: no greywall staged for image arch $ARCH (host-deps/$ARCH empty)" >&2
  echo "       stage it: cabin setup --var AI_CABIN_GREYWALL_ARCHES=$ARCH" >&2
  exit 1
fi

install -m 0755 "$HOST_DEPS/$ARCH/greywall" /usr/local/bin/greywall
install -m 0755 "$ROOT/greybash" /usr/local/bin/greybash
install -m 0644 "$HOST_DEPS/greyproxy-ca.crt" /usr/local/share/ca-certificates/greyproxy.crt
update-ca-certificates
