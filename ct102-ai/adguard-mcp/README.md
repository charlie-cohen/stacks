# AdGuard Home MCP

[Samik081/mcp-adguard-home](https://github.com/Samik081/mcp-adguard-home) (MIT), pinned to 0.11.0, so Open WebUI can read AdGuard Home on CT 105.

Status: deployed on CT 102 and tested on 2026-12-17: 29 tools, none of them write tools, about 26 MiB of memory.

## Deploy

1. Copy this folder to `/opt/adguard-mcp` on CT 102.
2. `cp .env.example .env && chmod 600 .env`, then set the AdGuard URL, username and password. Use the HTTPS admin address with the name on its certificate (here the plain-HTTP admin port is firewalled off). Single-quote a password that contains `$`.
3. `docker network create adguard-mcp`, then `docker compose up -d`. Open WebUI's compose must also join this network (see `../open-webui/compose.yaml`).
4. In Open WebUI, add an MCP (Streamable HTTP) tool server: `http://adguard-mcp:3000/`

## Safety

- The HTTP transport has **no authentication**. No port is published; it sits on its own `adguard-mcp` network, shared only with Open WebUI. Anything on that network can call it.
- `ADGUARD_ACCESS_TIER=read-only` registers read tools only. It is enforced by this server, not by AdGuard: the login itself has full admin rights.
- Query-log tools expose DNS history to the model.
