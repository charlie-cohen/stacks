# CT 108 media

The media stack: streaming, downloading, and library management in one unprivileged Proxmox LXC (Debian 13, Docker, nesting and keyctl on). A 256 GB disk mount at `/data` holds torrents and media so the *Arr apps can hardlink between them.

| Stack | What it does |
| --- | --- |
| [`gluetun`](compose.yaml) | VPN tunnel for torrent traffic (qBittorrent only) |
| qBittorrent | Torrent downloader, all traffic routed through gluetun |
| Prowlarr | Indexer manager for Sonarr/Radarr |
| Sonarr | TV show automation: search, download, import |
| Radarr | Movie automation: search, download, import |
| Bazarr | Subtitle downloader for Jellyfin libraries |
| Recyclarr | Preset-based library quality/renaming rules |
| Jellyfin | Media streaming server |
| Seerr | Request platform: browse library, request missing shows/movies |
| Pinchflat | YouTube channel/playlist subscriptions into Jellyfin |
| MeTube | One-off YouTube/video URL downloads |

## Container

Unprivileged Debian 13 LXC, nesting + keyctl on, 4 cores, 6 GiB RAM, 512 MiB swap, 16 GB root + 256 GB data disk, Docker. TUN device passed through for gluetun.

## Data layout

```
/data/
  torrents/          # qBittorrent download path
  media/
    movies/          # Radarr imports here
    tv/              # Sonarr imports here
    youtube/         # Pinchflat + MeTube downloads
      oneoffs/       # MeTube one-off downloads
```

## VPN

Only qBittorrent runs inside gluetun's network. All other services use the host network directly. Gluetun supports WireGuard or OpenVPN; set `VPN_SERVICE_PROVIDER` and provider-specific variables in `.env`.

## GPU transcoding

Not configured yet. Jellyfin can use hardware transcoding if the NVIDIA runtime and GPU devices are added to the container config.
