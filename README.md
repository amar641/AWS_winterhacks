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
wrote before the event. The storage building blocks (encryption, erasure coding and network
profiles) were brought into this repository from that earlier work and are the first commits.
Everything else listed under "Built during the event" was written between 17 and 20 December 2026.

## Built during the event

Updated with every commit.

| What | Status |
| --- | --- |
| Repository set up around the storage building blocks | Done |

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
