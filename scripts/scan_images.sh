#!/bin/sh
# Known vulnerabilities with an available fix, and secrets, in the images that a network would run. Usage: scripts/scan_images.sh <image>...
set -eu
TRIVY=aquasec/trivy:0.69.3@sha256:bcc376de8d77cfe086a917230e818dc9f8528e3c852f7b1aff648949b6258d1c
cache=${TRIVY_CACHE:-$HOME/.cache/trivy}
mkdir -p "$cache"
bad=0
for image in "$@"; do
  # shellcheck disable=SC2086
  docker run --rm -v /var/run/docker.sock:/var/run/docker.sock:ro -v "$cache:/root/.cache/trivy" ${SCAN_FLAGS:-} "$TRIVY" image \
    --quiet --ignore-unfixed --severity HIGH,CRITICAL --scanners vuln,secret --exit-code 1 "$image" || { bad=1; echo "FAILED: $image" >&2; }
done
[ $bad = 0 ] && echo "ok: no fixable high or critical finding in: $*"
exit $bad
