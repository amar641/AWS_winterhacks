#!/usr/bin/env bash
# scripts/deploy/aws_autostart.sh: make the AWS host start the network on its own, on RDS.
#
#   sudo bash scripts/deploy/aws_autostart.sh
#
# Run once on the host made by deployments/aws/template.yaml, after scripts/deploy/server_setup.sh.
# It reads the RDS and gateway settings the stack wrote to /etc/vyomanaut/env and installs:
#   vyomanaut-network.service  starts scripts/deploy/aws_start.sh at every boot (and now)
#   vyomanaut-metrics.timer    sends the network's numbers to CloudWatch every minute
# The admin key is made once and kept in /etc/vyomanaut/network.env (root only), so it stays
# the same across restarts. Each start is a fresh network: devices re-join in a few minutes,
# and earlier uploads and the desk owner are not kept.
#
#   --no-start   install and enable, but do not start now
#   --remove     stop, disable and remove both units
set -euo pipefail

START=1; REMOVE=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-start) START=0; shift ;;
    --remove) REMOVE=1; shift ;;
    -h | --help) sed -n 2,16p "$0"; exit 0 ;;
    *) echo "unknown option $1" >&2; exit 2 ;;
  esac
done

say() { printf '\033[1;36m[autostart]\033[0m %s\n' "$*"; }
fail() { printf '\033[1;31m[autostart]\033[0m %s\n' "$*" >&2; exit 1; }
[[ $EUID -eq 0 ]] || fail "Run with sudo."

UNIT_DIR=/etc/systemd/system
if [[ $REMOVE -eq 1 ]]; then
  systemctl disable --now vyomanaut-metrics.timer vyomanaut-network.service 2>/dev/null || true
  rm -f "$UNIT_DIR"/vyomanaut-network.service "$UNIT_DIR"/vyomanaut-metrics.{service,timer}
  systemctl daemon-reload
  say "Removed. /etc/vyomanaut/network.env is kept."
  exit 0
fi

REPO_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
RUN_USER="${SUDO_USER:-ubuntu}"
[[ "$RUN_USER" != root ]] || fail "Run it with sudo from the normal login user (ubuntu), not as root."
[[ -f /etc/vyomanaut/env ]] || fail "/etc/vyomanaut/env is missing. It is written by the stack's UserData on first boot."
[[ -x /usr/local/go/bin/go ]] || fail "Go is not installed. Run scripts/deploy/server_setup.sh first."
command -v psql >/dev/null || fail "psql is not installed. Run scripts/deploy/server_setup.sh first."

# The stack's settings: PGHOST, PGPORT, PGUSER, PGPASSWORD (RDS master), VYOMANAUT_S3_*.
set -a; . /etc/vyomanaut/env; set +a
[[ -n "${PGHOST:-}" && -n "${PGPASSWORD:-}" ]] || fail "/etc/vyomanaut/env has no PGHOST or PGPASSWORD."

imds() {
  local token
  token="$(curl -sf -X PUT http://169.254.169.254/latest/api/token -H 'X-aws-ec2-metadata-token-ttl-seconds: 60')"
  curl -sf -H "X-aws-ec2-metadata-token: $token" "http://169.254.169.254/latest/meta-data/$1"
}
REGION="$(imds placement/region || true)"
[[ -n "$REGION" ]] || fail "Could not read the region from instance metadata."

say "Checking the RDS database at $PGHOST"
PGSSLMODE=require PGCONNECT_TIMEOUT=10 psql -h "$PGHOST" -p "${PGPORT:-5432}" -U "${PGUSER:-vyoma}" -d postgres -Atqc 'select 1' >/dev/null \
  || fail "Could not log in to RDS as ${PGUSER:-vyoma}. Check the security group and /etc/vyomanaut/env."

# Keep the admin key and app password from an earlier install, so they survive a re-run.
NET_ENV=/etc/vyomanaut/network.env
ADMIN_KEY=""; APP_PW=""
if [[ -f "$NET_ENV" ]]; then
  ADMIN_KEY="$(sed -n 's/^VYOMANAUT_DEMO_ADMIN_KEY=//p' "$NET_ENV")"
  APP_PW="$(sed -n 's/^PGAPPPASSWORD=//p' "$NET_ENV")"
fi
[[ "$ADMIN_KEY" =~ ^[0-9a-f]{64}$ ]] || ADMIN_KEY="$(openssl rand -hex 32)"
[[ -n "$APP_PW" ]] || APP_PW="$(openssl rand -hex 16)"

umask 077
cat >"$NET_ENV" <<ENV
PGHOST=$PGHOST
PGPORT=${PGPORT:-5432}
PGSSLMODE=require
PGMIGRATORUSER=${PGUSER:-vyoma}
PGMIGRATORPASSWORD=$PGPASSWORD
PGAPPPASSWORD=$APP_PW
VYOMANAUT_DEMO_DATABASE=vyomanaut_demo
VYOMANAUT_DEMO_ADMIN_KEY=$ADMIN_KEY
VYOMANAUT_S3_ADDR=${VYOMANAUT_S3_ADDR:-:9000}
VYOMANAUT_S3_ACCESS_KEY=${VYOMANAUT_S3_ACCESS_KEY:-}
VYOMANAUT_S3_SECRET_KEY=${VYOMANAUT_S3_SECRET_KEY:-}
VYOMANAUT_NETWORK_NAME=Winter on my device
AWS_REGION=$REGION
ENV
chmod 600 "$NET_ENV"
umask 022

if ! command -v aws >/dev/null 2>&1; then
  say "Installing the AWS CLI (for the CloudWatch metrics job)"
  snap install aws-cli --classic >/dev/null || fail "Could not install the AWS CLI with snap."
fi
AWS_BIN="$(command -v aws || echo /snap/bin/aws)"

say "Stopping a network started by hand, and the Docker Postgres it used"
sudo -u "$RUN_USER" "$REPO_ROOT/scripts/demo/host.sh" --stop >/dev/null 2>&1 || true
if command -v docker >/dev/null 2>&1; then
  docker compose -f "$REPO_ROOT/deployments/server/docker-compose.yml" down >/dev/null 2>&1 || true
fi

LOG=/var/log/vyomanaut-network.log
touch "$LOG"; chmod 600 "$LOG"   # it prints the admin key

cat >"$UNIT_DIR/vyomanaut-network.service" <<UNIT
[Unit]
Description=Winter on my device: Vyomanaut coordinator, relay, S3 gateway and demo providers (on RDS)
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
User=$RUN_USER
WorkingDirectory=$REPO_ROOT
EnvironmentFile=$NET_ENV
ExecStart=$REPO_ROOT/scripts/deploy/aws_start.sh
ExecStop=$REPO_ROOT/scripts/demo/host.sh --stop
TimeoutStartSec=30min
StandardOutput=append:$LOG
StandardError=append:$LOG

[Install]
WantedBy=multi-user.target
UNIT

cat >"$UNIT_DIR/vyomanaut-metrics.service" <<UNIT
[Unit]
Description=Send Winter on my device network numbers to CloudWatch

[Service]
Type=oneshot
EnvironmentFile=$NET_ENV
Environment=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin:$(dirname "$AWS_BIN")
ExecStart=$REPO_ROOT/scripts/deploy/aws_metrics.sh
UNIT

cat >"$UNIT_DIR/vyomanaut-metrics.timer" <<UNIT
[Unit]
Description=Every minute, send network numbers to CloudWatch

[Timer]
OnBootSec=2min
OnUnitActiveSec=60s
AccuracySec=5s

[Install]
WantedBy=timers.target
UNIT

systemctl daemon-reload
systemctl enable vyomanaut-network.service vyomanaut-metrics.timer >/dev/null
systemctl start vyomanaut-metrics.timer
if [[ $START -eq 1 ]]; then
  say "Starting the network now (it builds and joins 7 providers, about 5 minutes)"
  systemctl start --no-block vyomanaut-network.service
fi

cat <<EOF

  Installed. The network now starts by itself at every boot, on RDS.

  Watch it start:   sudo tail -f $LOG
  Is it up:         systemctl status vyomanaut-network
  Admin key:        sudo grep ADMIN_KEY $NET_ENV
  CloudWatch job:   journalctl -u vyomanaut-metrics -n 5
  Restart network:  sudo systemctl restart vyomanaut-network
  Undo:             sudo bash scripts/deploy/aws_autostart.sh --remove
EOF
