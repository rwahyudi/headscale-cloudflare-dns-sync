# Headscale Cloudflare DNS Sync

Sync Headscale node IPs to DNS-only A and AAAA records in a Cloudflare DNS zone.

This project gives tailnet nodes stable, custom-domain names (for example,
`laptop.mesh.labnetwork.com`) instead of requiring users to rely only on
MagicDNS names. A public DNS record does not make a tailnet address reachable
from the public internet; clients still need a route to the tailnet. Public
records do reveal the configured hostnames and IP addresses.

## Features

- Reads registered nodes from `headscale nodes list --output json`.
- Creates and updates DNS-only A/AAAA records from node tailnet addresses.
- Includes registered nodes whether or not they are currently online.
- Marks records with a Cloudflare comment so ownership is explicit.
- Refuses to adopt an unmanaged record with a desired name and type.
- Deletes only records carrying this tool's ownership comment.
- Refuses to delete everything if Headscale unexpectedly returns zero nodes.
- Dry-run by default; writes require `--apply`.
- Installs a systemd user timer with a five-minute interval.

## Requirements

- Go 1.23 or newer to build.
- A Headscale CLI reachable through the configured command and arguments.
- A Cloudflare API token with **Zone → DNS → Edit** permission, restricted to
  the zone being managed.
- The Cloudflare zone ID.

## Build

```sh
go build -o headscale-cloudflare-dns-sync .
```

## Create a Cloudflare API token

1. Sign in to the Cloudflare dashboard and open **Profile → API Tokens**.
2. Choose **Create Token**, then **Create Custom Token**.
3. Give the token a recognizable name, such as `Headscale DNS sync`.
4. Add the permission **Zone → DNS → Edit**.
5. Under **Zone Resources**, choose **Include → Specific zone** and select
   the zone that contains the DNS suffix you plan to use.
6. Create the token and copy it to a secure place. Cloudflare only displays
   the secret at creation time.

Do not commit the token, paste it into issue reports, or put it in shell
arguments. The tool reads it from a private local config file.

## Configure

Create a starter config:

```sh
./headscale-cloudflare-dns-sync init-config
```

The default path is:

```text
~/.config/headscale-cloudflare-dns-sync/config.json
```

The file is created with mode `0600`. Edit it and set `zone_id`, `zone_name`,
`domain_suffix`, and `api_token`. The program refuses to read a config file
that is accessible by group or other users. A public example is available in
[`config.example.json`](config.example.json). Do not commit your real
`config.json`; it is ignored by Git.

Example settings:

```json
{
  "zone_id": "your-cloudflare-zone-id",
  "zone_name": "labnetwork.com",
  "domain_suffix": "mesh.labnetwork.com",
  "api_token": "put-the-token-in-the-private-local-file",
  "headscale_command": "podman",
  "headscale_args": [
    "exec", "headscale", "headscale", "nodes", "list", "--output", "json"
  ],
  "include_ipv6": true,
  "allow_empty_nodes": false
}
```

Set `domain_suffix` to a subdomain of the configured Cloudflare zone. Node
names are normalized to lowercase DNS labels. If two nodes normalize to the
same hostname, the sync fails instead of guessing.

## Run

The first run is a dry-run:

```sh
./headscale-cloudflare-dns-sync sync
```

Review the proposed create, update, or delete operations. Then apply:

```sh
./headscale-cloudflare-dns-sync sync --apply
```

The tool will not take over an existing same-name record unless its Cloudflare
comment is exactly `managed-by=headscale-cloudflare-dns-sync`. It only removes
records carrying that comment. If the Headscale inventory is empty, sync
fails closed unless `allow_empty_nodes` is explicitly set to `true`.

## Periodic systemd user timer

Run the following as the service account that owns the Headscale CLI/container
access. For a rootless Podman Headscale installation, that is normally the
`headscale` Linux user.

Ensure the built binary is readable and executable by that account. For
example, from the checkout:

```sh
sudo install -d -o headscale -g headscale /home/headscale/bin
sudo install -o headscale -g headscale -m 0755 \
  ./headscale-cloudflare-dns-sync \
  /home/headscale/bin/headscale-cloudflare-dns-sync
```

As `headscale`, create and complete the private config, then install the
units:

```sh
sudo -iu headscale
/home/headscale/bin/headscale-cloudflare-dns-sync init-config
vi /home/headscale/.config/headscale-cloudflare-dns-sync/config.json
/home/headscale/bin/headscale-cloudflare-dns-sync install-systemd
```

The config editor line above is a placeholder; choose an editor that keeps the
token private. The installer writes a user service and timer, enables the
timer, runs once two minutes after boot, then every five minutes. It refuses
to install if the config is missing required values.

For the timer to run when the account has no active login session, ensure
systemd lingering is enabled (this may already be set up for a rootless
Podman service):

```sh
sudo loginctl enable-linger headscale
```

Check the timer and recent logs:

```sh
systemctl --user status headscale-cloudflare-dns-sync.timer
systemctl --user list-timers headscale-cloudflare-dns-sync.timer
journalctl --user -u headscale-cloudflare-dns-sync.service
```

Disable it:

```sh
systemctl --user disable --now headscale-cloudflare-dns-sync.timer
```

This project does not currently install a Headscale registration hook. The
timer provides periodic reconciliation, including changes made outside any
particular enrollment workflow.

## Security and limitations

- Records are public DNS data even when they point at tailnet-only addresses.
- The Cloudflare token is a powerful secret; scope it to one zone and keep
  the local config file readable only by the service account.
- The initial implementation uses the Cloudflare DNS Records API and requires
  Cloudflare API connectivity from the host.
- The tool reconciles all managed records in the configured zone; use a
  dedicated DNS suffix and do not manually reuse its owned record names.

## Development

```sh
go test ./...
go vet ./...
```

## License

MIT. See [`LICENSE`](LICENSE).
