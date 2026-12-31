#!/bin/sh
# Validate all monitoring files with the same images that the stack uses.
set -eu
cd "$(dirname "$0")"
image() { sed -n "s|^ *image: \(.*$1.*\)|\1|p" docker-compose.yml; }
run() { entry=$1; name=$2; shift 2; docker run --rm --network none -v "$PWD:/m:ro" -w /m --entrypoint "$entry" "$(image "$name")" "$@"; }

docker compose --project-directory . -f ../devnet/docker-compose.yml -f docker-compose.yml config --quiet
# Every published port must be local.
if grep -E '^ *ports:' docker-compose.yml ../devnet/docker-compose.yml | grep -oE '"[0-9.:]+"' | grep -v '^"127\.0\.0\.1:'; then
  echo "these ports are published on all addresses" >&2; exit 1
fi
run /bin/promtool prom/prometheus check config --syntax-only prometheus.yml
run /bin/promtool prom/prometheus check rules --lint=all --lint-fatal alerts.yml
run /bin/promtool prom/prometheus test rules alerts.test.yml
run /bin/amtool prom/alertmanager check-config alertmanager.yml
run /bin/blackbox_exporter prom/blackbox --config.file=blackbox.yml --config.check
python3 - <<'PY'
import json, re, pathlib
rules = pathlib.Path("alerts.yml").read_text()
names = re.findall(r"- alert: (\w+)", rules)
tests = pathlib.Path("alerts.test.yml").read_text()
untested = [n for n in names if n not in tests]
assert not untested, f"alerts without a test: {untested}"
page = pathlib.Path("../docs/operations/INCIDENT_RESPONSE.md").read_text()
anchors = {"#" + re.sub(r"[^a-z0-9 -]", "", h.lower()).replace(" ", "-") for h in re.findall(r"^#+ (.*)$", page, re.M)}
missing = set(re.findall(r'runbook: "(#[^"]+)"', rules)) - anchors
assert not missing, f"alerts point to missing sections: {missing}"
panels = json.loads(pathlib.Path("grafana/dashboards/devnet.json").read_text())["panels"]
print(f"{len(names)} alerts have tests and runbook sections, {len(panels)} panels")
PY
