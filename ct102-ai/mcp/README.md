# MCP servers for Hermes and Open WebUI

| Server | How it runs | Credential |
|---|---|---|
| Proxmox (ProxmoxMCP-Plus) | container `proxmox-mcp` on the `ai` network, Streamable HTTP | PVE API token `mcp@pve!mcp` + `MCP_API_KEY` |
| GitHub (official) | GitHub's hosted endpoint `https://api.githubcopilot.com/mcp/` (the local server is stdio-only) | fine-grained PAT scoped to this repo |

## Proxmox setup (on the PVE node, once)

A dedicated user and token, separate from any other automation. The role covers guest management
and read access, and nothing at the node/permission level.

```bash
pveum role add McpOps --privs "Sys.Audit Datastore.Audit SDN.Audit VM.Audit VM.PowerMgmt VM.Allocate VM.Config.CPU VM.Config.Memory VM.Config.Disk VM.Config.Network VM.Config.Options VM.Config.HWType VM.Config.CDROM VM.Config.Cloudinit VM.Snapshot VM.Snapshot.Rollback VM.Backup VM.Clone Datastore.AllocateSpace Datastore.AllocateTemplate Pool.Audit"
pveum user add mcp@pve --comment "MCP server for Hermes/Open WebUI"
pveum user token add mcp@pve mcp --privsep 1        # prints the secret ONCE: put it straight into config.json
pveum acl modify / --users mcp@pve --roles McpOps
pveum acl modify / --tokens 'mcp@pve!mcp' --roles McpOps
```

Not granted on purpose: `Sys.Modify`, `Permissions.Modify`, `User.Modify`, `Realm.*`. The model can
manage guests but cannot change the host, users, or ACLs.

## Deploy (CT 102)

```bash
mkdir -p /opt/mcp/proxmox-config && cd /opt/mcp
# copy compose.yaml, .env.example -> .env, config.json.example -> proxmox-config/config.json, fill in
chmod 600 .env proxmox-config/config.json
docker compose up -d --build   # builds the image from the pinned upstream commit
chmod 600 .env; chown 1000:1000 proxmox-config proxmox-config/config.json   # container runs as uid 1000
```

## Clients

- Hermes: `mcp_servers` in its config, URL `http://proxmox-mcp:8000/mcp`, header `Authorization: Bearer ${MCP_API_KEY}`.
- Open WebUI: Admin > Settings > External Tools > MCP (Streamable HTTP), same URL and bearer key.
- GitHub: same two places, URL `https://api.githubcopilot.com/mcp/`, header `Authorization: Bearer <PAT>`.
  Keep the PAT in each app's `.env`, never in this repo.

## Public-repo rule for models with GitHub access

This repository is public. Never commit real IPs, domains, GPU UUIDs, tokens or `.env` files.
Use placeholders and `.env.example`. Run `scripts/check-secrets.sh` before opening a PR.
