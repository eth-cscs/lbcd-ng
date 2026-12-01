# lbcd-ng

`lbcd-ng` is a small Linux agent that converts local CPU and memory load into
an integer weight for a PowerDNS Lua record. Collection happens in the
background; `GET /weight` only reads a cached snapshot.

It is intended as a modern successor to the load-balancing role of the
[original lbcd](https://www.eyrie.org/~eagle/software/lbcd/), which is now
orphaned. It does not implement the original lbcd UDP protocol and is not a
drop-in replacement for `lbcd`, `lbcdclient`, or `lbnamed`; its integration
surface is the HTTP weight endpoint described below.

The implementation deliberately uses Linux `/proc`, the Go standard library,
and one YAML dependency. The collector interface makes additional load signals
possible without coupling them to the HTTP server or weight calculation.

## Installation

Install `lbcd-ng` on every backend VM whose load should influence DNS
selection. Release packages are available for Linux amd64 and arm64 from the
[GitHub Releases](https://github.com/eth-cscs/lbcd-ng/releases) page.

Set the version and architecture for the package you want to install. Replace
`amd64` with `arm64` on an ARM VM:

```sh
VERSION=1.0.0-rc.1
ARCH=amd64
BASE_URL="https://github.com/eth-cscs/lbcd-ng/releases/download/v${VERSION}"
```

### Debian and Ubuntu

```sh
curl -LO "${BASE_URL}/lbcd-ng_${VERSION}_linux_${ARCH}.deb"
curl -LO "${BASE_URL}/checksums.txt"
sha256sum --ignore-missing --check checksums.txt
sudo apt install "./lbcd-ng_${VERSION}_linux_${ARCH}.deb"
```

### openSUSE

```sh
curl -LO "${BASE_URL}/lbcd-ng_${VERSION}_linux_${ARCH}.rpm"
curl -LO "${BASE_URL}/checksums.txt"
sha256sum --ignore-missing --check checksums.txt
sudo zypper install "./lbcd-ng_${VERSION}_linux_${ARCH}.rpm"
```

The same RPM can be installed with `dnf` on compatible RPM-based systems.

### Configure and start

Review `/etc/lbcd-ng/config.yaml`, especially `server.listen_address`, before
starting the service. Bind it to a private or management address reachable by
PowerDNS rather than exposing it publicly.

```sh
sudo systemctl enable --now lbcd-ng
systemctl status lbcd-ng
```

CPU collection needs two samples. With the default configuration, wait at least
five seconds and then verify all endpoints:

```sh
curl -i http://127.0.0.1:8080/weight
curl -s http://127.0.0.1:8080/status
curl -i http://127.0.0.1:8080/healthz
```

Package upgrades preserve a locally modified configuration file. Installing a
new package does not automatically enable or restart the service.

## Behaviour

Every collection interval, the agent:

1. calculates CPU busy time from two aggregate `/proc/stat` samples;
2. calculates memory use as `(MemTotal - MemAvailable) / MemTotal`;
3. takes the configured weighted average of enabled collectors;
4. applies exponential smoothing; and
5. maps load `0..1` inversely onto `output.maximum..output.minimum`.

The smoothing formula is:

```text
smoothed = alpha * current + (1 - alpha) * previous
```

The first complete sample is used directly. Collector weights do not need to
sum to one; they are normalized by the calculator. If any raw metric is equal
to or above its `critical_threshold`, the published weight is `0`. This bypass
is intentionally based on the unsmoothed metric.

### Startup and stale data

CPU load requires a counter delta, so the first CPU read is a warm-up sample.
With the default five-second interval, the first usable combined result is
normally available about five seconds after startup.

- Before the first complete result, `/weight` returns HTTP 503 with body `0`.
- A failed collection keeps the last good cached weight while it remains
  younger than `stale_after`; `/status` reports `degraded`.
- Once the last good result is stale, `/weight` returns HTTP 503 with body `0`,
  `/healthz` returns 503, and `/status` reports `stale`.
- A critical threshold is a valid fresh result: `/weight` returns HTTP 200 with
  body `0` and `/status` reports `critical`.

The body of `/weight` is always a plain base-10 integer followed by a newline,
including error responses. Consumers must still inspect HTTP status if their
HTTP client exposes it.

## Configuration

The packaged default is installed at `/etc/lbcd-ng/config.yaml`:

```yaml
server:
  listen_address: ":8080"

agent:
  interval: 5s
  stale_after: 20s

output:
  minimum: 1
  maximum: 100
  smoothing_alpha: 0.3

collectors:
  cpu:
    enabled: true
    weight: 0.7
    critical_threshold: 0.95
  memory:
    enabled: true
    weight: 0.3
    critical_threshold: 0.95
```

Set `listen_address` to a specific management address when the endpoint should
not be reachable on every interface. Unknown YAML fields and invalid values are
rejected at startup. `stale_after` must be greater than `interval`.

## Security

The HTTP API does not provide TLS or authentication. Treat it as an internal
control-plane endpoint:

- bind it to a private or management address;
- allow port 8080 only from the PowerDNS hosts and administrative networks;
- do not expose it directly to the public Internet; and
- remember that `/status` reveals node load and collection errors.

Use a reverse proxy or network-level encryption when traffic crosses an
untrusted network. The packaged service runs as a dynamic unprivileged user and
uses read-only system protections.

## HTTP API

| Endpoint | Success | Startup or stale |
| --- | --- | --- |
| `GET /weight` | `200`, cached integer | `503`, `0` |
| `GET /healthz` | `200`, `ok` | `503`, `unhealthy` |
| `GET /status` | `200`, JSON details | `200`, JSON state |

`/status` includes raw metric values, current and smoothed aggregate load,
timestamps, critical state, consecutive failures, and the most recent error.

## PowerDNS integration: validate before production

The endpoint is intended for the HTTP lookup used by a Lua record with
`pickselfweighted()`, but PowerDNS behaviour must be validated with the exact
PowerDNS version, Lua script, and HTTP helper deployed in the target
environment. `pickselfweighted()` was added in PowerDNS Authoritative 5.0.0.

An illustrative two-node Lua A record is:

```text
service.example.org. 30 IN LUA A "pickselfweighted('http://service.example.org:8080/weight', {'192.0.2.10', '192.0.2.11'}, {timeout=1, byteslimit=32, httpcode=200})"
```

Replace the hostname, addresses, port, and TTL with values appropriate for your
environment. Confirm the exact record syntax against your PowerDNS backend and
version. In particular, test all of these cases:

- a fresh positive integer;
- a fresh zero caused by a critical threshold;
- HTTP 503 with an integer body during startup or staleness;
- timeout, connection refusal, and malformed response; and
- every candidate returning zero or failing at the same time.

Do not assume that weight zero guarantees removal from traffic, or that a 503
body is parsed. Those details may depend on the Lua HTTP code and PowerDNS
selection semantics. Define explicit timeouts and fallback behaviour in the Lua
record, then confirm the observed answer distribution and failure mode in a
staging environment. `lbcd-ng` reports node state; it does not itself make a
traffic-draining guarantee.

For cache-free testing, query the authoritative server directly and purge its
packet cache between runs:

```sh
dig @192.0.2.53 service.example.org A +norecurse +noall +answer
sudo pdns_control purge service.example.org.
```

## Build and test

Go 1.27.4 or newer is required. The toolchain is declared in `go.mod` so that
release binaries are not built with an unsupported or vulnerable standard
library.

```sh
go test ./...
go build -o lbcd-ng ./cmd/lbcd-ng
./lbcd-ng -config configs/config.yaml
```

Then inspect the service locally:

```sh
curl -i http://127.0.0.1:8080/weight
curl -s http://127.0.0.1:8080/status
curl -i http://127.0.0.1:8080/healthz
```

## Packages and systemd

[GoReleaser](https://goreleaser.com/) builds static Linux binaries for amd64
and arm64. Its nFPM integration produces both DEB and RPM packages:

```sh
goreleaser release --snapshot --clean
```

Artifacts are written to `dist/`. Packages install:

- `/usr/bin/lbcd-ng`
- `/etc/lbcd-ng/config.yaml` as a non-replacing config file
- `/usr/lib/systemd/system/lbcd-ng.service`

### Publishing a release

The `Release` GitHub Actions workflow publishes a GitHub Release whenever a
tag beginning with `v` is pushed. It runs the tests configured in GoReleaser,
then uploads the tar archives, DEB packages, RPM packages, and checksum file for
both supported architectures.

Create releases only from a clean, tested commit:

```sh
git tag -a v0.2.0 -m "lbcd-ng v0.2.0"
git push origin v0.2.0
```

The workflow uses GitHub's short-lived built-in token; no personal access token
or repository secret is required. It can also be started manually from the
Actions page with an existing `v*` tag. This is useful for `v0.1.0`, which was
created before the workflow existed.

Review the configuration before enabling the service:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now lbcd-ng
systemctl status lbcd-ng
```

The package reloads systemd metadata after installation or removal, but does not
automatically enable or restart the service. The unit runs with a dynamic
unprivileged user and read-only system protections. Reading `/proc/stat` and
`/proc/meminfo` does not require root.

## License

`lbcd-ng` is licensed under the [BSD 3-Clause License](LICENSE).
