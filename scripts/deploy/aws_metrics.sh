#!/usr/bin/env bash
# scripts/deploy/aws_metrics.sh: send the network's numbers to CloudWatch (namespace
# WinterOnMyDevice), read straight from the coordinator's database on RDS.
#
# Run every minute by the vyomanaut-metrics timer (scripts/deploy/aws_autostart.sh), with
# /etc/vyomanaut/network.env loaded. The host's IAM role allows cloudwatch:PutMetricData.
# Prints what it sent; exits quietly with 0 while the network is still starting.
set -uo pipefail

DB="${VYOMANAUT_DEMO_DATABASE:-vyomanaut_demo}"
q() { PGPASSWORD="$PGMIGRATORPASSWORD" PGCONNECT_TIMEOUT=5 psql -h "$PGHOST" -p "${PGPORT:-5432}" \
        -U "$PGMIGRATORUSER" -d "$DB" -Atqc "$1" 2>/dev/null; }

# A file counts once its fragments sit on devices; an upload that failed part way
# leaves a files row with no fragments, which is not counted.
row="$(q "WITH stored AS (
  SELECT f.original_size_bytes FROM files f
  WHERE f.status = 'ACTIVE' AND EXISTS (
    SELECT 1 FROM segments s JOIN chunk_assignments ca ON ca.segment_id = s.segment_id
    WHERE s.file_id = f.file_id AND ca.status = 'ACTIVE'))
SELECT
  (SELECT count(*) FROM providers WHERE status = 'ACTIVE'),
  (SELECT count(*) FROM providers WHERE status = 'VETTING'),
  (SELECT count(*) FROM providers WHERE status = 'DEPARTED'),
  (SELECT count(*) FROM stored),
  (SELECT coalesce(sum(original_size_bytes), 0) FROM stored),
  (SELECT count(*) FROM owners)")" || true
if [[ -z "$row" ]]; then echo "[metrics] network database not ready yet"; exit 0; fi
IFS='|' read -r active vetting departed files bytes owners <<<"$row"

data="MetricName=ActiveProviders,Value=$active,Unit=Count"
data+=" MetricName=VettingProviders,Value=$vetting,Unit=Count"
data+=" MetricName=DepartedProviders,Value=$departed,Unit=Count"
data+=" MetricName=FilesStored,Value=$files,Unit=Count"
data+=" MetricName=BytesStored,Value=$bytes,Unit=Bytes"
data+=" MetricName=Owners,Value=$owners,Unit=Count"

if [[ "${1:-}" == "--print" ]]; then echo "$data" | tr ' ' '\n'; exit 0; fi
# shellcheck disable=SC2086 # one argument per metric
aws cloudwatch put-metric-data --namespace WinterOnMyDevice --region "${AWS_REGION:?}" --metric-data $data \
  && echo "[metrics] sent: active=$active vetting=$vetting departed=$departed files=$files bytes=$bytes owners=$owners"
