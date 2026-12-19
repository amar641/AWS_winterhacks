# Winter on my device

Over the winter holidays, phones, laptops and college lab desktops sit idle with spare disk.
**Winter on my device** turns that spare space into storage that ordinary AWS tools can use:
a file sent with the stock AWS CLI is encrypted, split into pieces and spread across devices in
different cities, and it still comes back whole when some of those devices go dark.

On AWS it plays the role a storage fleet plays behind Amazon S3's front end: an S3-compatible
gateway on AWS in front, desktops and phones in India behind it.

Built for **AWS Winter Hacks** (WeMakeDevs and AWS Builder Center, 17 to 20 December 2026).

## What we built for Winter Hacks

| Piece | What it does |
| --- | --- |
| **S3-compatible gateway** (`internal/s3gw`) | SigV4-signed PUT, GET, HEAD, DELETE and list, so the stock AWS CLI and SDKs store files on the device network |
| **AWS stack** (`deployments/aws/template.yaml`) | SAM template: EC2 host, RDS Postgres, Elastic IP, security group, S3 intake bucket, Lambda, CloudWatch dashboard and alarm |
| **Intake Lambda** (`deployments/aws/lambda`) | Any object dropped in the S3 intake bucket is copied onto the network through the gateway, then expires from S3 |
| **Boot service** (`scripts/deploy/aws_autostart.sh`, `aws_start.sh`) | The network starts by itself at every boot of the EC2 host, with a stable admin key |
| **RDS wiring** (`host.sh --external-db`, migration 006) | The coordinator runs on Amazon RDS instead of a local Postgres |
| **CloudWatch metrics** (`scripts/deploy/aws_metrics.sh`) | Devices active, vetting and departed, files, bytes and owners, every minute |
| **New join, QR screen and desk pages** (`internal/joinpage/assets`) | Redesigned pages providers and the operator use to join and run the network |
| **Pure-Go build, no blockchain dependency** | The whole network builds on Linux, macOS and Windows without a C toolchain or a chain |
| **Android provider app** (`android/`) | Phones scan the QR, install the app and lend space; it bundles this repo's `cmd/provider` |
| **Downloads for the join page** (`scripts/release/build_release.sh`, "Release downloads" workflow) | Builds the PC providers for Windows, macOS and Linux and the Android app, into `dist/` or as a GitHub release |
| Chain confirmation layer for payouts and audit logs | Planned |

The encrypted, erasure-coded storage network underneath (provider daemon, relay, coordinator,
owner client) was not written during the event; see [Credits](#credits).

## Use the network

When a network is running, everything goes through one host. Below, `<HOST>` is that host's
address. For our AWS network it is the host's Elastic IP, shown as `JoinPage` and `GatewayUrl`
in the stack outputs.

| Address | Who uses it | What it is |
| --- | --- | --- |
| `http://<HOST>:8080/join` | Storage providers | Join page: QR code, app download, one-line install for PCs |
| `http://<HOST>:8080/join/screen` | The operator | The same QR, large, for a projector or a second screen |
| `http://<HOST>:8080/join/desk` | The operator | Join desk, locked with the admin key: join codes, devices online, a built-in data owner |
| `<HOST>:30300` | Providers' devices | Relay, so phones and PCs behind home routers or college firewalls stay reachable |
| `http://<HOST>:9000` | Data owners | S3-compatible gateway (signed requests only) |

The network is invite-only. Anyone who registers, as a provider or as a data owner, needs a
6-digit code from the operator's join desk. A code works once, for 10 minutes.

### Server side: the operator

On the AWS host the network starts by itself at every boot (see
[`deployments/aws/README.md`](deployments/aws/README.md)). After a start:

1. **Watch it come up:** `sudo tail -f /var/log/vyomanaut-network.log`.
2. **Open the join desk** at `http://<HOST>:8080/join/desk` and unlock it with the admin key:
   `sudo grep ADMIN_KEY /etc/vyomanaut/network.env`. Never share this key.
3. **Wait for 5 ACTIVE providers.** New providers are vetted first (about 5 to 10 minutes after
   the start). Uploads are refused until at least 5 are ACTIVE. The host's own 7 demo providers
   get there by themselves; watch them with
   `source /tmp/vyomanaut-demo/env; $BIN_DIR/operator watch --mode=demo --microservice-url=$MICROSERVICE_URL --admin-api-key=$ADMIN_API_KEY`.
4. **Show the QR** (`/join/screen`) and **read out join codes** as they appear on the desk.
5. **Make sure the downloads work.** The join page's app button and the PC install line ask the
   host for `vyomanaut-provider-android.apk` and `provider-<os>-<arch>`. The host serves them
   from `dist/` in its repo folder; a file missing there is fetched from this repository's latest
   GitHub release, which the "Release downloads" workflow builds (Actions tab, Run workflow). To
   serve the PC programs from the host itself instead, build them there (pure Go, a minute or
   two, no restart needed): `scripts/release/build_release.sh`.
6. **Give data owners the gateway keys** (access key and secret key, chosen when the stack was
   deployed) over a private channel. They are never written in this repository.

Every restart is a fresh network: providers and data owners register again, and the desk's
data owner is set up again.

### Client side: data owners

There are three ways to store files. All of them encrypt and split the file before any piece
leaves for a device.

**1. Any S3 tool, through the gateway.** Use the stock AWS CLI with the gateway's keys from the
operator:

```bash
aws configure --profile winter
#   AWS Access Key ID:     <GATEWAY_ACCESS_KEY>
#   AWS Secret Access Key: <GATEWAY_SECRET_KEY>
#   Default region name:   ap-south-1   (any region works; the gateway accepts it)

aws --profile winter --endpoint-url http://<HOST>:9000 s3 mb s3://winter
aws --profile winter --endpoint-url http://<HOST>:9000 s3 cp photo.jpg s3://winter/photo.jpg
aws --profile winter --endpoint-url http://<HOST>:9000 s3 ls s3://winter
aws --profile winter --endpoint-url http://<HOST>:9000 s3 cp s3://winter/photo.jpg back.jpg
aws --profile winter --endpoint-url http://<HOST>:9000 s3 rm s3://winter/photo.jpg
```

SDKs work the same way: point `endpoint_url` at `http://<HOST>:9000` (boto3:
`boto3.client("s3", endpoint_url="http://<HOST>:9000", ...)`). Limits for now: objects up to
25 MB, PUT, GET, HEAD, DELETE and list only, and everyone with the same access key shares one
owner key on the host. The gateway speaks plain HTTP, so the hop from your machine to the host is
not encrypted; the file is encrypted on the host before it goes out to devices.

**2. The command-line client, with your own keys.** The file is encrypted on your own machine,
and only you hold the key. Build it with Go 1.26+ (`go build -o client ./cmd/client`), then:

```bash
URL=http://<HOST>:8080
DIR="$HOME/.vyomanaut-owner"

./client register --mode=demo --microservice-url=$URL --data-dir=$DIR   # asks for your phone number, the operator's code and a passphrase
./client deposit  --mode=demo --microservice-url=$URL --data-dir=$DIR --amount-paise=1000000   # demo ledger credit, no real money
./client upload   --mode=demo --microservice-url=$URL --data-dir=$DIR ./photo.jpg
./client ls       --mode=demo --microservice-url=$URL --data-dir=$DIR   # shows each file's id
./client retrieve --mode=demo --microservice-url=$URL --data-dir=$DIR -o ./back.jpg <file_id>
./client rm       --mode=demo --microservice-url=$URL --data-dir=$DIR <file_id>
```

Keep the recovery phrase that `register` prints. It is the only way to get your files back on a
new device (`./client recover`); nobody can reset it.

**3. The S3 intake bucket on AWS.** Drop a file into the stack's real S3 intake bucket and a
Lambda moves it onto the network through the gateway:
`aws s3 cp photo.jpg s3://<INTAKE_BUCKET>/photo.jpg`. See
[`deployments/aws/README.md`](deployments/aws/README.md).

### Provider side: lend your device's space

Providers keep encrypted pieces of other people's files and answer audits that prove they still
have them. No account, no VPN and no port forwarding: the device connects out to the relay.

- **Phones** scan the operator's QR code (or open `http://<HOST>:8080/join`), download the app
  and join from it. Step by step: [Android app](#android-app-step-by-step).
- **PCs** (Windows, macOS, Linux) open the same join page and paste the one line it shows:
  - Windows (PowerShell): `irm http://<HOST>:8080/join/install.ps1 | iex`
  - macOS or Linux (Terminal): `curl -fsSL http://<HOST>:8080/join/install.sh | sh`

  It downloads the provider program, asks for your phone number, how many GB to lend and the
  operator's 6-digit code, then starts. Keep the window open; run the same line again to restart.

**PC by hand, with the provider CLI.** Build it from this repository (Go 1.26+, no C toolchain):

```bash
go build -o provider ./cmd/provider          # on Windows: go build -o provider.exe ./cmd/provider

# Register once; it asks for the operator's 6-digit code
./provider onboard --microservice-url=http://<HOST>:8080 --phone=+91XXXXXXXXXX \
  --storage-gb=10 --data-dir="$HOME/.vyomanaut"

# Start providing; keep it running
./provider run --mode=demo --microservice-url=http://<HOST>:8080 --data-dir="$HOME/.vyomanaut" \
  --declared-storage-gb=10 --relay-addrs=<HOST>:30300
```

Expect `daemon ready`, then a line that it reserved a slot on `<HOST>:30300`. Or let a script do
both steps: `scripts/demo/join.sh http://<HOST>:8080 --relay-addrs <HOST>:30300` (macOS, Linux)
or `pwsh scripts/demo/join.ps1 http://<HOST>:8080 -RelayAddrs <HOST>:30300` (Windows). Running
the script again with the same data folder resumes instead of registering again.

### Android app, step by step

The app bundles the same Go provider that is in `cmd/provider` and runs it in the background.
Android 8 or newer, 64-bit phones only (almost every phone since 2019).

1. **Scan and install.** Scan the operator's QR code with the camera, or open
   `http://<HOST>:8080/join`. Tap **Download the app**, and allow your browser to install apps
   when Android asks.
2. **Open in the app.** Back on the join page, tap **Open in the app**. The network's address and
   relay are filled in for you. (By hand: on the **Network** tab enter `http://<HOST>:8080`, leave
   **Relay** empty, and tap **Save and test connection**. You should see *Coordinator reachable*.)
3. **Phone number.** On the **Network** tab, enter your number with the country code
   (`+91...`). Each number can register once per network.
4. **Storage tab.** Choose how much space to lend, from 1 GB up to 10% of your free space, and
   save.
5. **Home tab, "Before you start".** Tap **Allow background running** and accept. On Xiaomi,
   OPPO, vivo, realme, Samsung, OnePlus or Huawei phones, also follow the extra steps shown
   there, because these makers stop background apps more aggressively.
6. **Register.** Tap **Register this phone**, ask the operator for your 6-digit code, and enter
   it. The provider starts by itself and the status turns **online**.
7. **Leave it running.** A notification shows it is working. Plugging in helps but is not
   required.

Skip the **Payments** tab for now: its wallet and escrow parts need the chain layer, which this
network does not run yet.

If something goes wrong, the **Home** tab shows the provider's own output. If the operator
restarted the network, the app says so; tap **Register again** and enter a new code.

## Run your own network

Anyone can run a network with this repository: your machine becomes the coordinator, with your
own admin key, your own gateway keys and your own providers. Nothing of ours is needed.

### What a network needs

| Piece | Why |
| --- | --- |
| A host with a public address (or a laptop with tunnels) | Runs the coordinator, join desk, relay and S3 gateway |
| Postgres | The coordinator's database: Docker on the host, or Amazon RDS |
| Go 1.26+, `psql` (and Docker unless you use RDS) | `host.sh` builds and starts everything from source |
| Ports 8080, 30300 and 9000 open | Join page and API, relay, S3 gateway |
| At least 5 ACTIVE providers | Uploads are refused below that. The host starts 7 local demo providers by default, so a fresh network can store files on its own while real devices join |

### Option A: on AWS with the template (what we run)

```bash
cd deployments/aws
sam build
sam deploy --guided   # stack name, region, key pair, VPC, two subnets, passwords
```

`sam deploy --guided` asks for these parameters:

| Parameter | What to give |
| --- | --- |
| `KeyPairName` | An EC2 key pair for SSH |
| `AdminCidr` | Who may SSH: your own IP as `x.x.x.x/32` (the default `0.0.0.0/0` lets anyone try) |
| `InstanceType` | `t3.small` by default |
| `DbPassword` | RDS master password, 12+ characters |
| `GatewayAccessKey`, `GatewaySecretKey` | The S3 gateway's keys (secret 16+ characters); data owners use these |
| `GatewayBucket` | The bucket the intake Lambda writes to, `winter` by default |
| `VpcId`, `SubnetIds` | A VPC and two subnets in different zones |

Then SSH to the host once and install the network as a boot service:

```bash
git clone https://github.com/amar641/AWS_winterhacks && cd AWS_winterhacks
sudo bash scripts/deploy/server_setup.sh --ip <HOST> --no-firewall
sudo bash scripts/deploy/aws_autostart.sh
```

From then on the network starts at every boot against RDS, and sends its numbers to CloudWatch
every minute. The stack outputs give the join page, the gateway URL, the intake bucket and the
dashboard. Details, logs and teardown: [`deployments/aws/README.md`](deployments/aws/README.md).
Mind the cost: the stack runs an EC2 instance, an RDS instance and an Elastic IP; delete the
stack when you are done (`sam delete`).

### Option B: any Linux server or VM

```bash
git clone https://github.com/amar641/AWS_winterhacks && cd AWS_winterhacks
sudo bash scripts/deploy/server_setup.sh --ip <PUBLIC_IP>     # installs Go, Docker, psql and git; opens 8080 and 30300 in ufw
sudo ufw allow 9000/tcp                                       # only if you turn on the S3 gateway

# Optional: turn on the S3 gateway
export VYOMANAUT_S3_ADDR=:9000
export VYOMANAUT_S3_ACCESS_KEY=<choose-an-access-key>
export VYOMANAUT_S3_SECRET_KEY=<choose-a-long-secret>

scripts/demo/host.sh --server <PUBLIC_IP> --name "My network"
```

To use an external Postgres such as Amazon RDS instead of Docker, set these first and add
`--external-db`:

```bash
export PGHOST=<db-host> PGPORT=5432 PGSSLMODE=require
export PGMIGRATORUSER=<db-admin-user> PGMIGRATORPASSWORD=<db-admin-password>
scripts/demo/host.sh --server <PUBLIC_IP> --external-db --name "My network"
```

### Option C: from your own laptop

No server needed: free public tunnels (Cloudflare and bore.pub, no account) give your laptop a
public address while the script runs.

```bash
scripts/demo/host.sh --name "My network"           # macOS / Linux; needs Go, Docker, psql, cloudflared, bore
pwsh scripts/demo/host.ps1 -Name "My network"      # Windows; needs PowerShell 7, Go, Docker Desktop
```

Add `--local` (`-Local` on Windows) to skip the tunnels when everyone is on the same Wi-Fi.

### After it starts

The script prints the join page, the relay address and the **admin key**, and opens the QR screen
and your join desk. Then follow [Server side: the operator](#server-side-the-operator): wait for 5
ACTIVE providers, show the QR, read out codes, and share the gateway keys privately.
Stop everything with `scripts/demo/host.sh --stop`.

### Settings

| Variable | What it does |
| --- | --- |
| `VYOMANAUT_S3_ADDR` | Where the S3 gateway listens, for example `:9000`. Unset: no gateway |
| `VYOMANAUT_S3_ACCESS_KEY`, `VYOMANAUT_S3_SECRET_KEY` | The gateway's keys. Both are needed, or the gateway stays off |
| `VYOMANAUT_S3_MAX_BYTES` | A lower object size limit than the default 25 MB |
| `VYOMANAUT_NETWORK_NAME` | The name shown on the join page and in the app (`--name` sets it too) |
| `VYOMANAUT_DOWNLOADS_DIR` | Folder the join page serves the app and provider files from (`host.sh` uses `dist/`) |
| `VYOMANAUT_RELEASE_BASE` | Where downloads missing from that folder are fetched from (this repository's latest release by default) |
| `VYOMANAUT_DESK_OWNER_DIR` | Where the join desk's built-in data owner keeps its keys (temp folder by default) |
| `PGHOST`, `PGPORT`, `PGSSLMODE`, `PGMIGRATORUSER`, `PGMIGRATORPASSWORD` | The external database, with `--external-db` |
| `PGAPPPASSWORD` | The app's database role password; keep it set to reuse it across restarts |
| `VYOMANAUT_PROVIDERS`, `VYOMANAUT_PUBLIC_IP` | On the AWS boot service: demo providers to start (7) and the public address (read from instance metadata when unset) |

`host.sh --providers N` changes how many local demo providers start. Keep real secrets (admin
key, database passwords, gateway secret) out of the repository; put them in environment
variables or `/etc/vyomanaut/network.env` on the host.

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
| `internal/joinpage` | Join page, QR screen and operator desk |
| `migrations/`, `deployments/` | Postgres schema, compose files, AWS template and Lambda (`deployments/aws`) |
| `scripts/demo/` | One-command scripts to host a network and join devices |
| `scripts/deploy/` | Server setup, the AWS boot service and the CloudWatch metrics job |
| `scripts/release/` | Builds the join page's downloads into `dist/` |
| `android/` | Android provider app (Kotlin, Jetpack Compose) |

## Build and test

Needs Go 1.26 or newer.

```bash
go build ./...
go test ./...
```

## Credits

Builds on the MIT-licensed [Vyomanaut_For_ETH](https://github.com/vyomanaut-labs/Vyomanaut_For_ETH)
by the Vyomanaut team. Its licence and copyright notice are in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

## AI tools used

Listed in the final write-up, as the event rules ask.

## Licence

Apache License 2.0, see [LICENSE](LICENSE).
