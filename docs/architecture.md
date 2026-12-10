# Architecture

I track the system at four levels. This page covers the first two.

## Level 1: The big picture

One Proxmox server sits behind an OPNsense router. Remote access goes through a Cloudflare tunnel with Cloudflare Access in front of it. No inbound ports are open on the WAN.

```mermaid
flowchart LR
  devices["My devices<br/>Mac, iPhone, laptop"] -->|remote access| cf["Cloudflare<br/>Tunnel + Access"]
  cf --> edge
  devices -->|at home| router
  subgraph home["Home network"]
    router["OPNsense (VM 110)<br/>Router, firewall, WireGuard"]
    edge["Edge (CT 105)<br/>DNS, proxy, tunnel"]
    pve["Proxmox server<br/>Services + inference"]
    router --> edge
    router --> pve
  end
```

## Level 2: The services

```mermaid
flowchart TB
  subgraph router["OPNsense (VM 110)"]
    wan["WAN (CGNAT)"] --> lan["LAN <lan-subnet>"]
    lan --> vlan20["VLAN 20: Services"]
    lan --> vlan30["VLAN 30: IoT"]
    lan --> vlan40["VLAN 40: Lab"]
    lan --> wg["WireGuard <wireguard-subnet>"]
  end
  subgraph edge["Edge (CT 105)"]
    cfd["cloudflared<br/>tunnel into the network"] --> npm["Nginx Proxy Manager<br/>HTTPS + TLS certificates"]
    npm --> adg["AdGuard Home<br/>DNS filtering, DoH, DoT"]
  end
  subgraph pve["Proxmox server"]
    ai["AI (CT 102)<br/>llama-swap, Open WebUI, Docling, SearXNG, authentik"] --> db[("Database (CT 101)<br/>PostgreSQL + pgvector")]
    office["Office (CT 104)<br/>Nextcloud, ONLYOFFICE, ClamAV"] --> db
    tm["Time Machine (CT 103)<br/>Samba"]
    media["Media (CT 108)<br/>Jellyfin, *Arr, qBittorrent, VPN"]
    dash["Dashboard (CT 106)<br/>Homepage, Beszel"]
    lab["Isolated lab network<br/>for testing containers"]
  end
```

### Two separate paths

- **Web services:** tunnel, then Nginx Proxy Manager, then the service.
- **DNS:** devices at home use AdGuard Home through the router. Remote devices use encrypted DNS over HTTPS through the tunnel.

### Service map

| Service | Runs on | Purpose |
| --- | --- | --- |
| OPNsense | VM 110 | Router, firewall, VLANs, WireGuard |
| cloudflared | CT 105 | Carries the tunnel into the network |
| Nginx Proxy Manager | CT 105 | HTTPS and TLS certificates |
| AdGuard Home | CT 105 | DNS filtering, DoH, DoT |
| AI (CT 102) | Proxmox | Models, chat, search, auth |
| Database (CT 101) | Proxmox | PostgreSQL with pgvector, shared by services |
| Office (CT 104) | Proxmox | Nextcloud, ONLYOFFICE, ClamAV |
| Time Machine (CT 103) | Proxmox | Samba Time Machine for Macs |
| Media (CT 108) | Proxmox | Jellyfin, *Arr suite, torrents, YouTube |
| Dashboard (CT 106) | Proxmox | Homepage dashboard, Beszel monitoring |
| Lab network | Proxmox | Isolated network for testing new containers |

### Design choices

- **One container per service.** Services stay isolated and easy to rebuild.
- **One shared database container.** Services use it instead of bundling their own.
- **Router on the same server.** OPNsense runs as a VM on node1, keeping the hardware simple.
- **Edge services in one container.** CT 105 handles all ingress: tunnel, proxy, DNS.
