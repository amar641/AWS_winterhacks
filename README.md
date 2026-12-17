# Winter on my device

Over the winter holidays, phones, laptops and college lab desktops sit idle with spare disk.
**Winter on my device** turns that spare space into storage that ordinary AWS tools can use:
a file sent with the stock AWS CLI is encrypted, split into pieces and spread across devices in
different cities, and it still comes back whole when some of those devices go dark.

On AWS it plays the role a storage fleet plays behind Amazon S3's front end: an S3-compatible
gateway on AWS in front, desktops and phones in India behind it.

Built for **AWS Winter Hacks** (WeMakeDevs and AWS Builder Center, 17 to 20 December 2026).

> Status: under construction during the event. The sections below grow with each commit.

## Background

This project builds on Vyomanaut, the decentralised storage network the author, Amaresh Singh,
wrote before the event. The storage network itself (encryption, erasure coding, the provider
daemon, the coordinator, the owner client and the join desk) comes from that earlier work and
makes up the first commits of this repository. The Android provider app and the blockchain layer
(payout escrow and public audit records) of that earlier work are not part of this repository yet.
Everything listed under "Built during the event" was written between 17 and 20 December 2026.

## Built during the event

Updated with every commit.

| What | Status |
| --- | --- |
| Storage engine defaults to the pure-Go engine on Linux, macOS and Windows, so the network builds without a C toolchain or RocksDB | Done |
| Coordinator and join desk run without any blockchain dependency | Done |
| S3-compatible gateway (SigV4, PUT/GET/HEAD/DELETE/list), checked with the AWS CLI against an in-memory backend; live-network run pending | Done |
| AWS deployment (EC2, RDS, SAM template) | Written, not yet deployed |
| S3 intake bucket with a Lambda that tiers new objects onto the network, CloudWatch dashboard and alarm | Written, not yet deployed |
| Chain confirmation layer for payouts and audit logs | Planned |

## Layout

| Path | What |
| --- | --- |
| `cmd/provider` | Provider daemon that stores pieces and answers audits |
| `cmd/relay` | Relay so devices behind home routers and college firewalls can connect |
| `cmd/microservice` | Coordinator: placement, audits, repair, ledger, join desk |
| `cmd/client` | Command-line data owner |
| `cmd/operator` | Operator tool for the coordinator |
| `internal/` | Libraries: crypto, erasure, storage, p2p, audit, repair, client, API, join desk |
| `internal/s3gw` | S3-compatible gateway in front of the network |
| `migrations/`, `deployments/` | Postgres schema, compose files, AWS template and Lambda (`deployments/aws`) |
| `scripts/demo/` | One-command scripts to host a network and join devices |

## Build and test

Needs Go 1.26 or newer.

```bash
go build ./...
go test ./...
```

## AI tools used

Listed in the final write-up, as the event rules ask.

## Licence

Apache License 2.0, see [LICENSE](LICENSE).
