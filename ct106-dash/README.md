# CT 106 dash

The lab's dashboard and monitoring, kept in its own small container so it never competes
with DNS, the proxy or the GPUs, and keeps working when one of them is in trouble.

| Stack | What it does |
| --- | --- |
| [`homepage/`](homepage) | [Homepage](https://gethomepage.dev): every service on one page with status dots and live widgets (Proxmox, OPNsense, AdGuard, authentik, Nextcloud, Cloudflare tunnel, Beszel) |
| [`beszel/`](beszel) | [Beszel](https://beszel.dev) hub: CPU, GPU, NVMe and disk temperatures, load, per-container stats, history and alerts |
| [`node1-agent/`](node1-agent) | Beszel agent on the Proxmox host, which is where the sensors, SMART data and both GPUs are |
| [`beszel-agent/`](beszel-agent) | Beszel agent for each Docker CT (102, 104, 105, 106): per-container stats through a read-only Docker socket |

```mermaid
flowchart LR
  phone["iPhone<br/>Beszel app + Homepage web app"] -->|tunnel| npm["NPM<br/>CT 105"]
  mac["Browser"] --> npm
  npm -->|"forward auth (authentik)"| hp["Homepage :3000"]
  npm --> hub["Beszel hub :8090"]
  hub -.->|"OIDC login"| ak["authentik"]
  hub -->|"SSH :45876"| agent["Beszel agent<br/>node1 host"]
  hp --> hub
  hp --> apis["Proxmox, OPNsense, AdGuard,<br/>authentik, Nextcloud, Cloudflare APIs"]
```

## Container

Unprivileged Debian 13 LXC, nesting + keyctl on, 768 MiB RAM, 512 MiB swap, 8 GB disk, Docker.
Both stacks share a Docker network `dash` (`docker network create dash` once) so Homepage
reads Beszel as `http://beszel:8090`.

Proxmox firewall on the CT: ports 3000 and 8090 accept only NPM's address, then drop.

## Access

- **Homepage** has no login of its own, so NPM asks authentik first (forward auth on the
  embedded outpost, like the NPM admin page). One NPM host answers on `dash.lan.<domain>` at
  home and `dash.<domain>` through the tunnel, so the iPhone Home Screen icon works anywhere.
  The outpost picks a provider by hostname, so each name has its own provider.
- **Beszel** signs in with authentik over OIDC (PocketBase's built-in OAuth2), then password
  login is turned off. Same two names (`beszel.lan.<domain>`, `beszel.<domain>`). It's published through the tunnel without a Cloudflare Access gate,
  the same way as authentik itself, because the iPhone app has to reach the API directly.

## Read-only credentials

Each widget gets its own least-privilege credential, kept in `homepage/.env`:

| Widget | Credential |
| --- | --- |
| Proxmox | user `homepage@pve`, token `dash`, role `PVEAuditor` on `/` |
| OPNsense | API key for a user with only *Diagnostics: System Activity* and *Reporting: Traffic* |
| authentik | API token of a service account with *view user* and *view event* |
| Nextcloud | serverinfo token (`occ config:app:set serverinfo token --value ...`) |
| Cloudflare | API token with *Cloudflare Tunnel: Read* |
| AdGuard | its own user |
| Beszel | a hub superuser used only by Homepage |

## On the iPhone

- **Beszel** ([Beszel Companion](https://apps.apple.com/app/id6747600765), free, unofficial):
  add the hub URL, sign in with SSO. Home Screen and Lock Screen widgets show node1's temps;
  alerts arrive as push notifications.
- **Homepage**: open `dash.<domain>` in Safari → Share → **Add to Home Screen**. It opens
  full screen like an app.
