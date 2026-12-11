# obs-mcp

[obs-mcp](https://www.npmjs.com/package/obs-mcp) (OBS WebSocket tools for MCP clients),
exposed over Streamable HTTP with [supergateway](https://github.com/supercorp-ai/supergateway).

- Endpoint (internal only): `http://obs-mcp:8000/mcp` on the external Docker network `ai`
- Health: `http://obs-mcp:8000/healthz`
- No host ports are published. Clients must send the API key from `.env`.
- Versions are pinned in `compose.yaml` (supergateway 4.4.0, obs-mcp 1.1.0, node 22.22-alpine).

## Setup

1. In OBS: Tools > WebSocket Server Settings, enable the server and set a password.
2. `cp .env.example .env && chmod 600 .env`, then fill in the three values.
3. `docker compose up -d`; check `docker compose logs` for "Identified with OBS WebSocket server".
4. In Open WebUI add an MCP (Streamable HTTP) tool server with the URL above and the key as a Bearer token.

## Notes

- `--stateful` is required. In stateless mode each request spawns a fresh obs-mcp and the tool
  call races the OBS connection ("Not connected or identified").
- OBS must be reachable from the Docker host on the WebSocket port.
- obs-mcp exposes ~125 tools, including start/stop stream; treat the API key accordingly.
