# Winter on my device

Over the winter holidays, phones, laptops and college lab desktops sit idle with spare disk.
**Winter on my device** turns that spare space into storage that ordinary AWS tools can use:
a file sent with the stock AWS CLI is encrypted, split into pieces and spread across devices in
different cities, and it still comes back whole when some of those devices go dark.

On AWS it plays the role a storage fleet plays behind Amazon S3's front end: an S3-compatible
gateway on AWS in front, desktops and phones in India behind it.

Built for **AWS Winter Hacks** (WeMakeDevs and AWS Builder Center, 17 to 20 December 2026).

> Status: under construction during the event. The sections below grow with each commit.

## Prior work

This project builds on the Vyomanaut storage network that the same team wrote before the event,
published as [Vyomanaut_For_ETH](https://github.com/vyomanaut-labs/Vyomanaut_For_ETH)
(MIT licence, copyright Aryan Singh and Amaresh Singh, Vyomanaut Labs). Parts of it are imported
here one piece at a time, with the Go module path changed to this repository's and nothing else
changed unless a line below says so. Its licence text is in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

**Imported so far**

| Package | What it does |
| --- | --- |
| `internal/crypto` | Encryption, key derivation and the recovery phrase |
| `internal/erasure` | Splits data into pieces so that a subset rebuilds it |
| `internal/config` | Network profiles: the demo and production settings the other packages read |

**Not imported:** the blockchain layer of Vyomanaut_For_ETH (escrow contracts, chain settlement,
audit anchoring and its tools). A confirmation layer for payouts and audit logs is planned for
later in the event.

**Written during the event:** listed here as it lands.

## Build and test

Needs Go 1.26 or newer.

```bash
go build ./...
go test ./...
```

## AI tools used

Listed in the final write-up, as the event rules ask.

## Licence

This repository is under the Apache License 2.0 ([LICENSE](LICENSE)). Imported code keeps its
MIT licence notice ([THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)).
