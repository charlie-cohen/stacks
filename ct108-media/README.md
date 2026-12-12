# Media stack (CT 108 `media`)

Jellyfin is the only front end. Sonarr/Radarr/Prowlarr/Bazarr/Recyclarr automate TV and movies, Seerr takes
requests, and qBittorrent runs inside a Gluetun VPN container. (A YouTube side with Pinchflat/MeTube and a Piped/Invidious
front end was tried and removed: YouTube's anti-bot checks broke the live front ends and Jellyfin was a poor fit for it.)

## Deploy
1. Create the CT (Debian 13, nesting=1, keyctl=1, `/dev/net/tun` passed through), 4 cores, ~6 GB RAM, install Docker.
2. Create a 256 GB volume on the bulk pool and bind-mount it at `/data`, then:
   `mkdir -p /data/torrents /data/media/{movies,tv} && chown -R 1000:1000 /data`
   (one mount for everything is what makes hardlinks work).
3. `mkdir -p /opt/media/config/{seerr,recyclarr} && chown -R 1000:1000 /opt/media/config` (Seerr crash-loops on a root-owned config dir), copy `compose.yaml`, `cp .env.example .env`, fill in the VPN values, `chmod 600 .env`.
   Debian's docker.io Compose cannot `compose pull` (manifest unknown): use Docker's official repo build, or `docker pull` each image and `up -d --pull never`.
4. Start the VPN first and check it: `docker compose up -d gluetun && docker logs gluetun`, then `docker compose up -d`.
5. Snapshot the CT.

## Wire-up order
- qBittorrent: save path `/data/torrents`; add as a download client in Sonarr/Radarr (host `gluetun`, port 8080).
- Prowlarr: add indexers, connect Sonarr and Radarr. Root folders `/data/media/tv` and `/data/media/movies`.
- Recyclarr: add a config for the TRaSH quality profiles, then `docker compose run --rm recyclarr sync`.
- Jellyfin libraries: Movies and TV. Optional Authentik SSO plugin (the community SSO-Auth 4.0.0.4 loads on Jellyfin 12.x): lowercase client ID, role claim `groups`, grant types `authorization_code` + `refresh_token`, keep password login for TV apps.
- Seerr: sign in with Jellyfin, point it at Sonarr and Radarr.

## Security
LAN only. Put admin UIs behind NPM + Authentik forward auth. Remote viewing over WireGuard/Tailscale, not through
the Cloudflare tunnel (its terms restrict video). Back up `config/`, not media.

## Notes from the real deployment
- Recyclarr: v7 could not read current TRaSH templates; `:8` runs the daily sync fine.
- ProtonVPN: generate a WireGuard config with NAT-PMP on (Plus plan needed for P2P and port forwarding), set `SERVER_COUNTRIES`, and add every subnet you browse from to `FIREWALL_OUTBOUND_SUBNETS`. Gluetun prints the forwarded port; qBittorrent follows it automatically via the compose `VPN_PORT_FORWARDING_UP_COMMAND` (needs "Bypass authentication for clients on localhost" in qBittorrent's Web UI options).
- qBittorrent: default save path `/data/torrents`; add it to Radarr/Sonarr with host `gluetun`, port 8080 (Sonarr's default category is `tv-sonarr`).
- Jellyfin: turn off online metadata fetchers, trickplay/chapter extraction and "save into media folders" if media is mounted read-only. Do not keep backups inside Jellyfin's `data/root/default` folder: every folder there becomes a library.
- AdGuard may block Proton domains (`proton.me`, `protonvpn.*`); allow-list them.
- GPU transcoding: pass every `/dev/nvidia*` node (plus `nvidiactl`, `nvidia-uvm`) into the CT, install the matching userspace driver (no kernel module) and `nvidia-container-toolkit` with `no-cgroups = true`, set `JELLYFIN_GPU_UUID` in `.env`, then enable NVENC/NVDEC and tone-mapping in Jellyfin. Pin by UUID because device numbering can change after a host reboot.
- FlareSolverr is included for Cloudflare-protected indexers: add it as an indexer proxy in Prowlarr and tag only the indexers that need it.
