# Winter on my device on AWS

`template.yaml` (SAM / CloudFormation) creates:

| Piece | What it does |
|---|---|
| EC2 host | Runs the coordinator, relay, join desk and the S3 gateway (port 9000) |
| RDS Postgres | The coordinator's database |
| S3 intake bucket + Lambda `tier.py` | Any object dropped in the bucket is copied onto the network through the gateway |
| CloudWatch | Dashboard and an alarm: the Lambda's metrics and the network's own numbers (`WinterOnMyDevice` namespace), EC2 CPU and RDS |
| Elastic IP | A fixed address for the host |

## Deploy

```
cd deployments/aws
sam build
sam deploy --guided      # asks for the key pair, VPC, two subnets and the passwords
```

Then on the host (SSH in), once:

```
git clone https://github.com/amar641/AWS_winterhacks && cd AWS_winterhacks
sudo bash scripts/deploy/server_setup.sh --ip HOST_IP --no-firewall
sudo bash scripts/deploy/aws_autostart.sh
```

`aws_autostart.sh` installs two systemd units:

- `vyomanaut-network` runs `scripts/deploy/aws_start.sh` at every boot. It starts the
  coordinator, relay, join desk, S3 gateway and 7 demo providers, with the database on
  **RDS** (`host.sh --external-db`, settings from `/etc/vyomanaut/env`). The admin key is
  kept in `/etc/vyomanaut/network.env`, so it stays the same across restarts.
- `vyomanaut-metrics.timer` sends active, vetting and departed providers, files, bytes
  and owners to CloudWatch every minute (`scripts/deploy/aws_metrics.sh`).

Each start is a fresh network: the providers vet again (about 5 to 10 minutes) and the
desk owner is set up again from the join desk. Uploads need 5 ACTIVE providers.

| What | How |
|---|---|
| Watch it start | `sudo tail -f /var/log/vyomanaut-network.log` |
| Admin key | `sudo grep ADMIN_KEY /etc/vyomanaut/network.env` |
| Restart the network | `sudo systemctl restart vyomanaut-network` |
| Provider states | `source /tmp/vyomanaut-demo/env; $BIN_DIR/operator watch --mode=demo --microservice-url=$MICROSERVICE_URL --admin-api-key=$ADMIN_API_KEY` |
| Undo | `sudo bash scripts/deploy/aws_autostart.sh --remove` |

The host has an Elastic IP (`HostAddress`), so the join page, the gateway URL and the
Lambda's target survive a stop and start.

## Use it like S3

```
aws --endpoint-url http://HOST:9000 s3 mb s3://winter
aws --endpoint-url http://HOST:9000 s3 cp photo.jpg s3://winter/photo.jpg
aws --endpoint-url http://HOST:9000 s3 ls s3://winter
```

Objects up to 25 MB for now; the whole object is held in memory while it is
encoded. The gateway holds one owner key for everyone who uses its access key.

## Demo: AWS services feeding the network

1. **Intake bucket and Lambda.** Drop a file in the intake bucket:
   `aws s3 cp photo.jpg s3://INTAKE_BUCKET/photo.jpg --profile PROFILE --region REGION`
   The Lambda copies it onto the network through the gateway and tags the S3 copy
   `tiered=true`, and the bucket's lifecycle rule removes that copy after a day.
2. **See it on the network.** `aws --endpoint-url http://HOST_IP:9000 s3 ls s3://winter`
   lists `photo.jpg`. Download it back and compare hashes.
3. **See it in CloudWatch.** The dashboard (`DashboardUrl` output) shows the object in
   "Objects and bytes moved onto the network". "Files kept on devices" and "Devices on the
   network" come from the coordinator's database on RDS.
4. **Lambda logs.** `sam logs -n TierFunction --stack-name STACK --tail` shows each object
   it moved.
