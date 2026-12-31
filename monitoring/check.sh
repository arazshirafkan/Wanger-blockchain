#!/bin/sh
# Validate all monitoring files with the same images that the stack uses.
set -eu
cd "$(dirname "$0")"
image() { sed -n "s|^ *image: \(.*$1.*\)|\1|p" docker-compose.yml; }
run() { entry=$1; name=$2; shift 2; docker run --rm --network none -v "$PWD:/m:ro" -w /m --entrypoint "$entry" "$(image "$name")" "$@"; }

docker compose --project-directory . -f ../devnet/docker-compose.yml -f docker-compose.yml config --quiet
# Every published port must be local.
if grep -E '^ *ports:' docker-compose.yml ../devnet/docker-compose.yml ../deploy/testnet/compose.yml | grep -oE '"[0-9.:]+"' | grep -v '^"127\.0\.0\.1:'; then
  echo "these ports are published on all addresses" >&2; exit 1
fi
run /bin/promtool prom/prometheus check config --syntax-only prometheus.yml
run /bin/promtool prom/prometheus check rules --lint=all --lint-fatal alerts.yml alerts.services.yml
run /bin/promtool prom/prometheus test rules alerts.test.yml alerts.services.test.yml
run /bin/amtool prom/alertmanager check-config alertmanager.yml alertmanager.example.yml
docker compose -f ../deploy/testnet/compose.yml -f ../deploy/testnet/monitoring.yml config --quiet
python3 grafana/build.py --check
run /bin/blackbox_exporter prom/blackbox --config.file=blackbox.yml --config.check
python3 - <<'PY'
import json, re, pathlib
rules = "".join(pathlib.Path(f"alerts{x}.yml").read_text() for x in ("", ".services"))
names = re.findall(r"- alert: (\w+)", rules)
tests = "".join(pathlib.Path(f"alerts{x}.test.yml").read_text() for x in ("", ".services"))
untested = [n for n in names if n not in tests]
assert not untested, f"alerts without a test: {untested}"
page = pathlib.Path("../docs/operations/INCIDENT_RESPONSE.md").read_text()
anchors = {"#" + re.sub(r"[^a-z0-9 -]", "", h.lower()).replace(" ", "-") for h in re.findall(r"^#+ (.*)$", page, re.M)}
missing = set(re.findall(r'runbook: "(#[^"]+)"', rules)) - anchors
assert not missing, f"alerts point to missing sections: {missing}"
boards = [json.loads(p.read_text())["panels"] for p in pathlib.Path("grafana/dashboards").iterdir()]
print(f"{len(names)} alerts have tests and runbook sections, {len(boards)} dashboards with {sum(map(len, boards))} panels")
PY
