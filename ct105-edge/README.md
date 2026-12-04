# CT 105 edge

The lab's front door: DNS filtering, the reverse proxy and the Cloudflare tunnel, in one unprivileged Proxmox LXC (Debian 13, Docker, nesting and keyctl on). They used to run on a Jetson Orin Nano and moved here once the router itself became a VM on the same Proxmox node, which made a separate "lifeline" box pointless.

| Stack | What it does |
| --- | --- |
| AdGuard Home (not in this repo) | DNS for every VLAN, DoT and DoH, local `*.lan` rewrites |
| [`npm/`](npm) | Nginx Proxy Manager: TLS and reverse proxy for every web app |
| [`cloudflared/`](cloudflared) | Cloudflare tunnel; every public name goes through NPM |

Why one CT for all three: AdGuard reads NPM's certificate files, the tunnel sends everything to NPM, and NPM fronts AdGuard's DoH. Splitting them would add cross-container mounts for nothing.

Boot order on the node: router VM first, then Postgres (NPM's database), then this CT.

AdGuard's plain-HTTP admin port 82 is closed to the network by a Proxmox firewall rule on the CT (`IN DROP -p tcp -dport 82`) rather than by iptables inside it, so the rule lives with the rest of the node's firewall config.
