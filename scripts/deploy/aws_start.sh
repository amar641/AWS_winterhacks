#!/usr/bin/env bash
# scripts/deploy/aws_start.sh: start the network on the AWS host, against RDS.
#
# Run by the vyomanaut-network systemd service (scripts/deploy/aws_autostart.sh installs it),
# with /etc/vyomanaut/network.env loaded. It asks the instance metadata service for this
# host's public address on every start, so it works with or without an Elastic IP.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
export PATH="$PATH:/usr/local/go/bin"

imds() {
  local token
  token="$(curl -sf -X PUT http://169.254.169.254/latest/api/token -H 'X-aws-ec2-metadata-token-ttl-seconds: 60')"
  curl -sf -H "X-aws-ec2-metadata-token: $token" "http://169.254.169.254/latest/meta-data/$1"
}

IP="${VYOMANAUT_PUBLIC_IP:-}"
for _ in $(seq 1 30); do
  [[ -n "$IP" ]] && break
  IP="$(imds public-ipv4 || true)"
  [[ -n "$IP" ]] || sleep 2
done
[[ -n "$IP" ]] || { echo "[aws_start] no public IPv4 from instance metadata" >&2; exit 1; }

# Every start resets the database, so the desk owner and the S3 gateway's bucket index from the
# last run point at nothing. Clear them, so the desk asks for a fresh owner setup straight away.
rm -rf "${VYOMANAUT_DESK_OWNER_DIR:-${TMPDIR:-/tmp}/vyomanaut-desk-owner}"

exec scripts/demo/host.sh --external-db --server "$IP" \
  --name "${VYOMANAUT_NETWORK_NAME:-Winter on my device}" --providers "${VYOMANAUT_PROVIDERS:-7}"
