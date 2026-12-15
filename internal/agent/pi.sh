#!/bin/sh
set -eu

exec "${KPLR_PI_EXECUTABLE:-/usr/local/bin/pi}" "$@"
