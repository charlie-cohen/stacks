# obs-mcp: moved

The service definition now lives in the combined MCP stack: [`../mcp`](../mcp) (same container name `obs-mcp`, same URL
`http://obs-mcp:8000/mcp`, now on its own `mcp-obs` network instead of `ai`). The notes below still apply.

# obs-mcp

[obs-mcp](https://www.npmjs.com/package/obs-mcp) (OBS WebSocket tools for MCP clients),
exposed over Streamable HTTP with [supergateway](https://github.com/supercorp-ai/supergateway).

- Endpoint (internal only): `http://obs-mcp:8000/mcp` on the `mcp-obs` Docker network (shared only with Open WebUI)
- Health: `http://obs-mcp:8000/healthz`
- No host ports are published. Clients must send the API key from `.env`.
- Versions are pinned in `compose.yaml` (supergateway 4.4.0, obs-mcp 1.1.0, node 22.22-alpine).

## Setup

1. In OBS: Tools > WebSocket Server Settings, enable the server and set a password.
2. Fill in the three `OBS_*` / `SUPERGATEWAY_API_KEY` values in the combined stack's `.env` (`../mcp/.env.example`).
3. `docker compose up -d` in the combined stack; check `docker compose logs` for "Identified with OBS WebSocket server".
4. In Open WebUI add an MCP (Streamable HTTP) tool server with the URL above and the key as a Bearer token.

## Notes

- `--stateful` is required. In stateless mode each request spawns a fresh obs-mcp and the tool
  call races the OBS connection ("Not connected or identified").
- OBS must be reachable from the Docker host on the WebSocket port.
- obs-mcp has 125 tools; `compose.yaml` allowlists 25 (repeated `--tools` flags, supergateway 4.2.0+) for
  scene composition only: read tools plus create-scene/input/scene-item, set-scene-item-transform/enabled,
  set-input-settings, remove-scene-item. Stream, record, mute, volume, transition and scene-switching tools are
  deliberately NOT exposed, so a model using this gateway cannot go live or change the program scene.
  Edit the `--tools` list to change what clients see.
- Sizing items is done with scale and position only (no bounds tool): scale = target size / source size
  (use `obs-get-video-settings` for the canvas size). Stacking is by creation order; add the base layer first.
- Creating a scene or input through obs-mcp can switch OBS's program scene; tell the model to switch back.
- Models: small models (4B) were unreliable for write requests and ignored the confirm-before-stream rule;
  a ~27B model handled them. Put "confirm before starting or stopping a stream" in the system prompt.
