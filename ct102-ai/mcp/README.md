# MCP servers for Open WebUI

One stack for every MCP server on CT 102, merged on 2026-12-19 from the separate `proxmox`, `adguard-mcp` and `obs-mcp` stacks (the
last two folders now only point here). One `compose.yaml`, one `.env` (mode 600), no published ports. Each server has its **own network**
and only Open WebUI is attached to all of them, so one MCP server cannot reach another. Container names are the hostnames Open WebUI
uses, so moving servers between stacks does not change the tool URLs.

| Server | Container / network | Open WebUI URL | Tools (tested 2026-12-19) | Access |
|---|---|---|---|---|
| Proxmox ([ProxmoxMCP-Plus](https://github.com/RekklesNA/ProxmoxMCP-Plus)) | `proxmox-mcp` on `mcp-proxmox` | `http://proxmox-mcp:8000/mcp` | 65 | PVE API token (role below), `MCP_API_KEY`; shell tools denied |
| AdGuard Home ([mcp-adguard-home](https://github.com/Samik081/mcp-adguard-home), 0.11.0) | `adguard-mcp` on `adguard-mcp` | `http://adguard-mcp:3000/` | 29 | `ADGUARD_ACCESS_TIER=read-only`; no auth on the endpoint |
| OBS ([obs-mcp](https://www.npmjs.com/package/obs-mcp) via supergateway) | `obs-mcp` on `mcp-obs` | `http://obs-mcp:8000/mcp` | 25 (18 read, 7 scene-editing) | `SUPERGATEWAY_API_KEY` |
| Nginx Proxy Manager ([b3nw/nginx-proxy-manager-mcp](https://github.com/b3nw/nginx-proxy-manager-mcp) 0.0.8) | `npm-mcp` on `mcp-npm` | `http://npm-mcp:8000/mcp` | 14 (6 are write tools, refused by default) | bearer `NPM_MCP_AUTH_TOKEN`; View-only NPM user |
| GitHub (official) | GitHub's hosted endpoint `https://api.githubcopilot.com/mcp/` (the local server is stdio-only) | same | | fine-grained PAT scoped to this repo |

Open WebUI's compose file joins `adguard-mcp`, `mcp-proxmox`, `mcp-obs` and `mcp-npm` (see `../open-webui/compose.yaml`).

> **Deployed by doco-cd since 2026-12-19.** The live copy of this stack lives in a private Forgejo repo (`homelab-deploy`, folder
> `mcp/`) and [doco-cd](https://github.com/kimdre/doco-cd) on CT 102 deploys it on push (polling). Secrets are a SOPS/age-encrypted
> env file in that repo; the age key stays on CT 102. Change the stack there, not in `/opt/mcp` on the host (kept only as a rollback
> copy), and the nightly updater skips `/opt/mcp/`. This folder is the public, sanitized reference.

## Proxmox setup (on the PVE node, once)

A dedicated user and token, separate from any other automation. The role covers guest management
and read access, and nothing at the node/permission level.

```bash
pveum role add McpOps --privs "Sys.Audit Datastore.Audit SDN.Audit VM.Audit VM.PowerMgmt VM.Allocate VM.Config.CPU VM.Config.Memory VM.Config.Disk VM.Config.Network VM.Config.Options VM.Config.HWType VM.Config.CDROM VM.Config.Cloudinit VM.Snapshot VM.Snapshot.Rollback VM.Backup VM.Clone Datastore.AllocateSpace Datastore.AllocateTemplate Pool.Audit"
pveum user add mcp@pve --comment "MCP server for Open WebUI"
pveum user token add mcp@pve mcp --privsep 1        # prints the secret ONCE: put it straight into config.json
pveum acl modify / --users mcp@pve --roles McpOps
pveum acl modify / --tokens 'mcp@pve!mcp' --roles McpOps
```

Not granted on purpose: `Sys.Modify`, `Permissions.Modify`, `User.Modify`, `Realm.*`. The model can
manage guests but cannot change the host, users, or ACLs.

## Nginx Proxy Manager MCP

- Needs NPM's API reachable from CT 102. NPM publishes the admin/API port only on loopback, so `../../ct105-edge/npm` adds a second
  mapping (host port 8051 to container port 8000) that a Proxmox firewall rule on the NPM CT limits to CT 102. The API URL is
  `http://<npm-host>:8051/api`.
- Create a dedicated NPM user (not the admin) with **View only** on proxy hosts, certificates and access lists, and no Users or Settings
  rights. NPM's own permissions are the real barrier: the MCP server lists its write tools to the model and just refuses them while
  `NPM_MCP_ENABLE_DESTRUCTIVE_TOOLS` is false.
- `NPM_MCP_AUTH_TOKEN` is **required**. In the upstream code the token is optional and without it every request is accepted.
- To allow changes later: give the NPM user manage rights on proxy hosts, back up NPM's data and database first, then set
  `NPM_MCP_ENABLE_DESTRUCTIVE_TOOLS=true`. The tool has no undo.
- Reviewed v0.0.8 source before use: only calls the URL in `NPM_API_URL`, no shell or eval, constant-time token compare. The project
  has no license file, so check that you are comfortable with that.

## Deploy (CT 102)

```bash
mkdir -p /opt/mcp/proxmox-config && cd /opt/mcp
# copy compose.yaml, .env.example -> .env, config.json.example -> proxmox-config/config.json, fill in
chmod 600 .env proxmox-config/config.json
docker compose up -d --build   # builds the Proxmox image from the pinned upstream commit
chown 1000:1000 proxmox-config proxmox-config/config.json   # container runs as uid 1000
```

The `adguard-mcp`, `mcp-proxmox`, `mcp-obs` and `mcp-npm` networks are created by this compose file. Create them (start the stack once)
before recreating Open WebUI, because its compose lists them as external networks.

## Clients

- Open WebUI: Admin > Settings > External Tools, MCP (Streamable HTTP), the URL from the table, and the bearer key for that server
  (AdGuard needs none); restrict tools with a Function Name Filter List.
- GitHub: same two places, URL `https://api.githubcopilot.com/mcp/`, header `Authorization: Bearer <PAT>`.
  Keep the PAT in each app's `.env`, never in this repo.

## Nightly updater

The updater (`homelab-update.sh`) runs `docker compose -f compose.yaml up -d` and ignores `compose.override.yaml`. Keep this stack in a
single `compose.yaml` and keep old copies of folders out of the updater's glob (it skips paths containing `bak-`).

## Public-repo rule for models with GitHub access

This repository is public. Never commit real IPs, domains, GPU UUIDs, tokens or `.env` files.
Use placeholders and `.env.example`. Run `scripts/check-secrets.sh` before opening a PR.
