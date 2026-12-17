# Winter on my device on AWS

`template.yaml` (SAM / CloudFormation) creates:

| Piece | What it does |
|---|---|
| EC2 host | Runs the coordinator, relay, join desk and the S3 gateway (port 9000) |
| RDS Postgres | The coordinator's database |
| S3 intake bucket + Lambda `tier.py` | Any object dropped in the bucket is copied onto the network through the gateway |
| CloudWatch | Dashboard and an alarm fed by the Lambda's metrics (`WinterOnMyDevice` namespace) and EC2 CPU |

## Deploy

```
cd deployments/aws
sam build
sam deploy --guided      # asks for the key pair, VPC, two subnets and the passwords
```

Then on the host (SSH in), clone this repo, run `scripts/deploy/server_setup.sh`,
and start the coordinator with `set -a; . /etc/vyomanaut/env; set +a` first so it
picks up the database URL and the gateway keys. Join devices, set up the desk
owner once from the join desk, and the gateway starts serving.

## Use it like S3

```
aws --endpoint-url http://HOST:9000 s3 mb s3://winter
aws --endpoint-url http://HOST:9000 s3 cp photo.jpg s3://winter/photo.jpg
aws --endpoint-url http://HOST:9000 s3 ls s3://winter
```

Objects up to 25 MB for now; the whole object is held in memory while it is
encoded. The gateway holds one owner key for everyone who uses its access key.
