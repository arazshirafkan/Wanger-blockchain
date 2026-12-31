#!/bin/sh
# wangerd with the keys of the test users alice and bob, on the inner network of the rehearsal.
cd "$(dirname "$0")"
exec docker compose --progress quiet --profile cli run --rm -T ${WANGER_DIR:+-v "$WANGER_DIR:$WANGER_DIR:ro"} cli "$@"
