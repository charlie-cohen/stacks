# Open WebUI Computer (new CT)

Gives agents a persistent dev workspace (files, terminal, git, optional coding-agent CLIs) that chats in
Open WebUI can drive. Kept on its own unprivileged LXC with Docker (nesting on), not on CT 102.

## Deploy
1. Create the CT (Debian 13, nesting=1, keyctl=1), install Docker, give it a LAN IP on the lab VLAN.
2. `mkdir -p /opt/computer /srv/projects`, copy compose.yaml, `docker compose up -d`.
3. `docker logs cptr` prints a one-time `?token=` setup URL: open it to create the admin account (only works while no user exists).
4. Add each folder under /projects as a workspace in the UI.

## Connect to Open WebUI
In Computer: Gateway tab > create API key (shown once). In Open WebUI: Admin > Settings > Connections > add an
OpenAI API connection, base URL `http://<computer CT>:8000/v1`, that key, and paste the custom headers from the
Gateway tab. Needs Open WebUI 0.10.0+ for branching. Models show as `cptr/<workspace>`.

## Security
Same trust as sitting at the machine. Put it behind LAN only (no tunnel); if ever exposed, use Authentik forward auth.

## Notes from the real deployment
- Open WebUI Computer is set up as a separate CT on the lab network; 107 is the ID used here.
- In Computer, add `/projects` (root path) as the workspace. Files under `/home/cptr` can be lost when the container is rebuilt.
- `/projects` must be writable by the container user (chown it on the CT).
- Computer needs its own model: Settings > Connections (OpenAI-compatible, the local llama-swap `/v1` URL; any API key text if required), then Gateway tab > choose a chat model. If unset it picks the first model listed, which may be an embedding model and produces looping garbage.
- Open WebUI side: Admin > Settings > Connections > OpenAI API, URL `http://<computer CT>:8000/v1`, the gateway key, headers from the Gateway tab; leave Prefix ID blank.
- Port 8000 is open to the whole lab network; restrict it to Open WebUI's host and your workstation if desired.
