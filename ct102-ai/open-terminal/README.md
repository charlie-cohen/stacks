# Open Terminal (CT 102)

A disposable, containerised shell for Open WebUI chats (run code, analyse uploads). It sees only its own
volume, never the host or other stacks.

## Deploy
```bash
mkdir -p /opt/open-terminal && cd /opt/open-terminal
# copy compose.yaml; create .env from .env.example
echo "OPEN_TERMINAL_API_KEY=$(openssl rand -hex 32)" > .env && chmod 600 .env
docker compose up -d
```

## Connect to Open WebUI
Admin Panel > Settings > Integrations (Tool Servers) > add `http://open-terminal:8000`, auth Bearer = the key.
Open WebUI needs `ENABLE_TOOL_SERVERS=true` and `ENABLE_WEBSOCKET_SUPPORT=true` (also needed by Tether).
Add the key to the password manager note `docker / open-terminal` per the SOPs.
