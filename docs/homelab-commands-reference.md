> Sanitized copy for the public repo: IPs, domains, SSIDs and account names are placeholders. The private version lives in the project docs.

# Homelab commands and concepts cheat sheet

Everything we used to build and debug the lab, grouped by tool, with what each command does and when to reach for it. Pairs with `~/ssh/homelab-troubleshooting.md` (the network map and symptom table). Where a command runs matters, so each block says **Mac**, **node1** (Proxmox host), **CT 102** (Docker), or another CT.

## 1. The mental model

- **Layers:** Mac -> network (VLANs, OPNsense firewall) -> node1 (Proxmox) -> containers (CT = LXC, a light Linux box) -> Docker containers inside CT 102 -> the app.
- **Where is the problem?** Work from the outside in: can I reach the host (ping/SSH)? is the service listening (`ss`)? is a firewall blocking (OPNsense, then the Proxmox CT firewall)? is the app itself healthy (`docker logs`)?
- **Two firewalls on purpose:** OPNsense filters between networks; Proxmox CT firewalls (`/etc/pve/firewall/<ctid>.fw`) filter again at each container. A service reachable by hostname but not by IP is usually intended.
- **Least privilege:** VPN and TRUSTED are allowed only the ports they need. Widen one port at a time, with a backup.
- **Golden rule:** copy a config before editing it (`cp file file.bak-$(date +%F)`), change one thing, test, and keep the backup until it works.

## 2. SSH

```bash
ssh node1                      # Proxmox host (host aliases live in ~/.ssh/config)
ssh docker                     # CT 102, goes through node1 (ProxyJump)
ssh -J node1 root@<lab-ip>    # one-off jump without a config entry
ssh -N -D 1080 node1           # SOCKS proxy: browser SOCKS5 127.0.0.1:1080 reaches LAN-only sites
ssh -N -L 8642:<container-ip>:8642 docker   # forward local port 8642 to a container behind docker
ssh -fN docker                 # -N no shell, -f go to background
ssh-keygen -R <lab-ip>      # forget a changed host key
ssh -v docker                  # verbose; shows which key and which hop fails
scp file docker:/path/         # copy a file over SSH
```

Concepts:

- **ProxyJump** = hop through another host. Needed from TRUSTED because OPNsense only allows SSH to node1.
- **`~/.ssh/config`** holds `Host` blocks (HostName, User, ProxyJump) and `IdentityFile ~/.ssh/id_ed25519_2026` with `IdentitiesOnly yes` (only offer that key).
- **Port forwards:** `-L local:remote` brings a remote service to your Mac; `-D` makes a general SOCKS tunnel; `-N` means no remote command.
- **Remote-SSH in VS Code** reads the same config, so it inherits ProxyJump.
- Repeated failed logins can lock your IP out of OPNsense (`sshlockout`).

## 3. Linux basics for debugging

```bash
ls -la /path              # list with permissions and hidden files
cat file | head -20 | tail -20 | less
grep -n 'text' file       # find lines; -r recursive, -i ignore case, -c count, -A3 lines after
grep '^KEY=' .env | cut -d= -f2-   # take the value after the first =
find /root -iname '*name*'          # find files by name
sed -i 's/old/new/' file  # edit in place (on macOS: sed -i '' ...)
cp f f.bak-$(date +%F)    # dated backup
df -h; du -sh *           # disk free; folder sizes
free -h; uptime; top      # memory, load, processes (htop if installed)
ps aux | grep name        # is a process running
ps -o ppid=,args= -p PID  # who started PID, with full command
kill PID                  # stop a process (kill -9 only if it ignores you)
chmod 600 .env            # only the owner can read/write: use for secrets
wc -l file                # count lines
```

Permissions: `-rw-r--r-- root root` = owner rw, group r, others r. Secrets files should be `600`.

Pipes: `a | b` feeds a's output into b. `cmd > file` overwrites, `>>` appends, `2>&1` merges errors into output. `$(cmd)` substitutes a command's output. Quote variables: `"$KEY"`.

## 4. Networking tools

```bash
ping -c3 <lab-ip>            # reachable at all? (blocked ping does not mean down)
ip a                            # this machine's addresses and interfaces
ip route                        # where traffic goes
ss -ltnp                        # listening TCP ports and which process owns them
ss -ltnp | grep 445             # is Samba listening, and on which address?
nc -vz <lab-ip> 22           # can I open a TCP connection to that port?
curl -s -m 10 http://host/path  # -s quiet, -m timeout
curl -s -H "Authorization: Bearer $KEY" localhost:8642/v1/models
lsof -nP -iTCP:8642 -sTCP:LISTEN   # (Mac) what is holding a local port
dig @<lab-ip> ai.lan.example.com   # ask a specific DNS server
nslookup name                   # quick DNS check
sudo tcpdump -ni any port 8642  # see packets (last resort)
```

How to read results:

- **Connection refused** = host reached, nothing listening on that port.
- **Timeout** = packets dropped, almost always a firewall (or wrong IP).
- **Listening on 127.0.0.1 only** = unreachable from other machines; needs `0.0.0.0` or the LAN IP (this was the Time Machine bug).
- **403** from a web app behind NPM = the LAN-only access list. **502** = NPM can't reach the backend.

## 5. Proxmox (run on node1)

```bash
pct list                    # all containers (CTs)
pct status 102              # running/stopped
pct enter 102               # root shell inside CT 102, works even when its network or sshd is broken
pct exec 103 -- smbpasswd timemachine   # run one command inside a CT
pct start|stop|reboot 102
qm list; qm status 110      # virtual machines (110 = OPNsense)
cat /etc/pve/firewall/102.fw    # CT firewall rules
pvesh get /nodes/node1/status   # API from the shell
```

Concepts: **CT** = LXC container sharing the host kernel (fast, light). **VM** = full virtual machine. **vmbr0** = the VLAN-aware bridge everything plugs into. Web UI is node1:8006.

## 6. Docker and Compose (run on CT 102)

```bash
docker ps                               # running containers (-a includes stopped)
docker logs -f --tail 100 hermes        # follow recent logs
docker exec -it hermes sh               # shell inside a container
docker inspect hermes --format '{{json .NetworkSettings.Networks}}'   # IPs and networks
docker port hermes                      # which ports are published to the host
docker network inspect ai               # who is on the ai network; subnet
docker compose up -d                    # create/start what the compose file says
docker compose up -d --force-recreate   # re-read .env and recreate (plain restart does NOT)
docker compose pull && docker compose up -d   # update images
docker compose logs -f service
docker stats                            # live CPU/memory per container
```

Concepts:

- **Published port** (`8081:80`) is reachable from the LAN. **Unpublished** is only reachable from containers on the same Docker network by name (`http://hermes:8642`). That is how Hermes' API stays private.
- **Docker network `ai`** (<docker-subnet>) lets containers reach each other by name. Container IPs change when recreated; names do not.
- **Compose files** live in `/opt/<stack>/`. Secrets live in `.env` files next to them (mode 600). `.env` is only read when the container is created.
- Check a secret exists by length, never by printing: `grep '^KEY=' .env | cut -d= -f2- | wc -c`.

## 7. systemd and logs (inside CTs)

```bash
systemctl status smbd        # state plus last log lines
systemctl restart smbd
systemctl enable --now name  # start now and at boot
systemctl --failed
journalctl -u smbd -n 50 --no-pager   # logs for one service
journalctl -f                          # follow everything
```

## 8. PostgreSQL (CT 101)

```bash
psql -h <lab-ip> -U mem0 -d mem0     # connect (TLS required by pg_hba hostssl lines)
\l   \c dbname   \dt   \du               # list dbs, switch db, list tables, list roles
SELECT count(*) FROM memories_qwen3;
```

Concepts: `pg_hba.conf` decides who may connect from which IP and with what auth (`hostssl` = TLS only). The server must be reloaded after edits (`systemctl reload postgresql`). Databases: `npm`, `mem0` (vectors, pgvector extension), `mem0_app`.

## 9. OPNsense firewall (VM 110)

The root shell is csh, so wrap commands: `sh -c '...'`.

```bash
configctl filter reload        # apply firewall rule changes
cp /conf/config.xml /conf/config.xml.bak-$(date +%F)   # always back up first
```

Concepts:

- Rules are per interface and evaluated top to bottom (sequence numbers). A pass rule must sit before a block rule that would catch it.
- **Aliases** (like `NODE1`) name hosts or ports for reuse.
- Interfaces: LAN (vtnet0), TRUSTED (vlan01), IOT (vlan02), GUEST (vlan03), VPN (wg0). Each is its own subnet; crossing subnets goes through OPNsense, which is where blocks happen.
- Changing rules needs your explicit OK; make a backup first and widen one port at a time.

## 10. DNS, NPM and HTTPS (CT 105)

- **Request path:** client -> AdGuard DNS (<lab-ip>) -> NPM (TLS on :443) -> backend IP:port.
- **AdGuard** resolves the `*.lan.example.com` names. Name wrong or missing? Check there, and check which DNS server the client is using.
- **NPM** = Nginx Proxy Manager: one proxy host per app, a certificate, and an **access list** (LAN-only = <lab-ip> + <lab-ip>, deny all). Admin on :81, data in `/opt/docker/npm/data`.
- Generated nginx configs: `/opt/docker/npm/data/nginx/proxy_host/<id>.conf` (stale ones can disagree with the database).
- Test a site with its name: `curl -skI https://ai.lan.example.com`.

## 11. WireGuard VPN

- Profile `<vpn-profile>` = <lab-ip>. It routes 10.0.10, 10.0.20, 10.0.30 and 10.0.50 and uses <lab-ip> as DNS.
- `wg show` (on a Linux peer) shows handshakes and traffic; a recent handshake means the tunnel is up.
- VPN rules are port-limited on purpose, so use node1 as the jump host and `ssh -D 1080 node1` for LAN-only sites.

## 12. Samba and Time Machine (CT 103)

```bash
ss -ltnp | grep -E '445|139'            # which address is smbd bound to
systemctl restart smbd                   # rebind after changing `interfaces =` in smb.conf
smbpasswd timemachine                    # set the Samba password (pct exec 103 -- from node1)
testparm -s | grep -iE 'interfaces|bind'  # what smb.conf actually says
```

Mac side: `tmutil destinationinfo` lists destinations; `tmutil removedestination <ID>` drops one. Lesson: a config change often needs a service restart; check with `ss` that the process really listens where you think.

## 13. macOS tools used

```bash
launchctl list | grep hermes                          # is a launchd job loaded; shows PID and last exit
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/NAME.plist   # load (also needed after editing the plist)
launchctl bootout   gui/$(id -u) ~/Library/LaunchAgents/NAME.plist   # unload
launchctl kickstart -k gui/$(id -u)/LABEL             # restart; does NOT re-read an edited plist
launchctl print gui/$(id -u)/LABEL                    # full job state and arguments
plutil -lint file.plist                               # validate a plist
lsof -nP -iTCP:PORT -sTCP:LISTEN                      # who owns a port
```

`KeepAlive` in a plist restarts the job when it exits; `RunAtLoad` starts it at login. `ThrottleInterval` stops tight restart loops.

## 14. Secrets handling (our rules)

- Keys live in `.env` files (mode 600): `/opt/mem0/.env`, `/root/.hermes/.env`. Never paste them into chats, docs or public repos.
- Use them without showing them: `KEY=$(ssh docker "grep '^API_SERVER_KEY=' /root/.hermes/.env | cut -d= -f2-")` then `-H "Authorization: Bearer $KEY"`.
- The public `stacks` repo gets no IPs or secrets; `main` requires PRs.

## 15. Hermes, VS Code and the AI stack

- **Hermes** API: OpenAI-compatible, `http://hermes:8642/v1` inside Docker net `ai`; model `hermes-agent`; auth is `API_SERVER_KEY`.
- **Mac to Hermes:** launchd agent `local.hermes-tunnel` runs `ssh -N -L 127.0.0.1:8642:<container-ip>:8642 docker`; VS Code's user-level `chatLanguageModels.json` (Custom Endpoint) targets `http://localhost:8642/v1/chat/completions`. If the container IP changes, update the plist.
- **Open WebUI:** Admin > Connections, OpenAI type, `http://hermes:8642/v1`.
- **mem0** (shared memory): `http://mem0:8000`, vectors in CT 101 db `mem0`; LLM and embeddings through llama-swap.
- **Hermes tools:** Proxmox MCP and GitHub MCP, trimmed via `mcp_servers.<name>.tools` lists in `/root/.hermes/config.yaml`.
- **Skills:** `/root/.hermes/skills/...`; delete `.skills_prompt_snapshot.json` if skills look stale.

## 16. A troubleshooting routine that always works

1. **Define it:** what exactly fails, from where, and when did it last work?
2. **Reach the host:** `ping`, then `ssh`. If SSH fails, use `ssh node1` then `pct enter <id>`.
3. **Is it listening?** `ss -ltnp | grep PORT` on the target. Wrong address or nothing = service problem.
4. **Is it the app?** `docker ps`, `docker logs --tail 100 NAME`.
5. **Is it a firewall?** Timeout from one network but fine from another points to OPNsense rules; fine from node1 but not from LAN points to the CT firewall.
6. **Is it name resolution?** Compare `dig` against the IP.
7. **Is it a proxy?** 403 = access list, 502 = backend unreachable, certificate error = NPM cert.
8. **Change one thing, back it up first, retest, write it down** in the troubleshooting doc.

## 17. Quick glossary

**LXC/CT** light container on Proxmox · **VM** full virtual machine · **VLAN** a separate subnet on the same wire · **ProxyJump** SSH via another host · **LAN-only list** NPM allow-list · **bridge** virtual switch (vmbr0) · **published port** reachable from outside the container · **pg\_hba** Postgres client allow-list · **launchd** macOS service manager (like systemd) · **MCP** protocol that gives an AI agent tools · **BYOK** bring-your-own-key model in VS Code.

## 18. Proxmox users, ZFS and GPUs (node1)

```bash
pveum user list                    # Proxmox users and realms (<admin-user> comes from Authentik/OpenID)
pveum role list; pveum acl list    # roles and who has what
pveum user token list USER         # API tokens (used by the Proxmox MCP; keep scopes small)
zpool list                         # pools: VolII is ~696G, healthy = ONLINE
zpool status -v                    # errors, resilver, scrub state
zfs list -o name,used,avail,mountpoint
zfs snapshot VolII/data@before-change   # instant snapshot to roll back to
zfs list -t snapshot
zpool scrub VolII                  # read every block and verify checksums
pct snapshot 102 before-change    # CT snapshot, ask first for config, kernel or GRUB changes
nvidia-smi                         # GPU load, VRAM, processes (node1 and CT 102 both see the cards)
nvidia-smi -L                      # list GPUs (RTX 4080 and RTX 4070 Ti); never paste the UUIDs publicly
nvidia-smi --query-gpu=name,memory.used,memory.total --format=csv
```

Concepts: a **pool** is made of disks; **datasets** are folders with their own settings; **snapshots** are free until data changes. The GPUs are shared into CT 102 so containers can use them (`--gpus`/`deploy.resources` in compose). A failed GPU container usually means the driver version on node1 and the container disagree: compare `nvidia-smi` in both.

## 19. llama-swap and Open WebUI (CT 102)

- **llama-swap** (`/opt/llama-swap`, :9292) is a router in front of llama.cpp: it loads whichever model a request names (`devstral-small`, `gpt-oss`, `task`, `embed`, `qwen-coder`...) and unloads the previous one. Its config file maps model ids to launch commands; edit it, then `docker compose up -d --force-recreate`.
- Test it: `curl -s localhost:9292/v1/models` and a chat call to `/v1/chat/completions`. A slow first reply is the model loading.
- If a model is missing from VS Code or Open WebUI, check the id spelled in llama-swap's config first.
- **Open WebUI** (:3000, `ai.lan...`) takes connections under Admin > Connections: Ollama/OpenAI-type URLs. The Hermes connection is `http://hermes:8642/v1`. A filter function calls mem0 for memory (pasted in by hand).
- Logs: `docker logs --tail 100 open-webui`, `docker logs --tail 100 llama-swap`.

## 20. Authentik (CT 102, SSO)

- One login for the lab: server :9000, worker, Redis. Public names go through Authentik or Cloudflare Access, never neither.
- Providers and applications are defined in a **blueprint** file, not by clicking, so they can be rebuilt: look under `/opt/authentik`.
- `docker compose logs -f server worker`, and in the web UI Events > Logs for failed logins.
- Users are invite-only with MFA. Proxmox sees users like `<admin-user>@authentik` through its OpenID realm.

## 21. Cloudflare tunnel and Access

- **No router port forwards.** A public name is a **Cloudflare tunnel route** (`cloudflared` runs inside the lab and dials out) pointing at NPM. Configs sit in the project files as `https/tunnel-*.json`.
- **Cloudflare Access** puts a login in front of a public app. Add a route only after you've asked for approval.
- Test from outside the LAN, not inside: `curl -sI https://app.example-domain/` should return the Access login (302/403), never the app.
- If a public name is down: is `cloudflared` running? does the route point at the right NPM host and port? does the NPM host exist for that name?

## 22. Secrets SOP and check-secrets.sh

```bash
printf 'NAME=%s\n' "$(openssl rand -hex 32)" >> .env; chmod 600 .env   # generate, never type
openssl rand -base64 60 | tr -d '\n'                                # signing keys
cp -p .env .env.bak-$(date +%F)-reason                              # dated backup (mode kept), delete in 7 days
scripts/check-secrets.sh                                            # stacks repo; read-only; prints paths and key names only
stat -c '%a %U %n' .env                                             # should be 600 root
docker compose up -d --force-recreate                               # apply a changed .env
```

- One `.env` per stack, next to `compose.yaml`; compose only references `${NAME}`.
- One secret, one use. If a secret leaks into a chat, log or commit, change it in the app, then `.env`, then recreate the stack.
- Never print values: check by key name, length or hash, and filter `docker inspect` and `env` output.
- Off-host copy goes in your password manager, one note per stack.

## 23. git and gh

```bash
git status; git diff; git log --oneline -10
git switch -c claude/topic          # new branch; never work on main
git add -p; git commit -m 'msg'     # stage hunks, commit
git push -u origin claude/topic     # first push of a branch
gh pr create --draft --fill         # open a draft pull request
gh pr view --web; gh pr checks      # review it and see CI
gh pr list --author @me
gh api repos/OWNER/REPO/rulesets    # read branch rules
```

- The public `stacks` repo holds sanitized stack files only: no IPs, real domains, GPU UUIDs, tokens or `.env`. `main` has a ruleset that requires a PR and blocks force-push and delete. `.gitignore` covers `**/.env` and `*.bak*`.
- Hermes may open draft PRs but cannot merge; you do that.
- A restore of old code: `git log -p -- file`, `git show COMMIT:path > file`, `git revert COMMIT`.

## 24. llama-swap, models and GPUs (CT 102)

llama-swap lives in `/opt/llama-swap` (compose) with `models/llama-swap.yaml` beside the GGUF files. Container name `llama-swap`, host port 9292 maps to 8080 inside.

```bash
curl -s localhost:9292/v1/models | grep '"id"'     # exact model ids and aliases it serves (a 404 "no router for requested model" means the name is not in this list)
curl -s localhost:9292/running                     # which models are loaded right now
curl -N localhost:9292/logs/stream/rerank          # live log of one model (also /logs/stream for all)
ls /opt/llama-swap/models | grep -i -E 'qwen|mmproj'   # copy filenames from here, never type them
grep -n 'hf\|LLAMA_CACHE' /opt/llama-swap/models/llama-swap.yaml   # leftovers from the old download-from-HF setup
curl -s localhost:9292/v1/chat/completions -H 'Content-Type: application/json' \
  -d '{"model":"devstral","messages":[{"role":"user","content":"hi"}],"max_tokens":20}'
curl -s localhost:9292/v1/rerank -H 'Content-Type: application/json' \
  -d '{"model":"rerank","query":"test","documents":["a cat","a transistor"]}'   # scores back = reranker is fine
curl -s localhost:9292/v1/embeddings -H 'Content-Type: application/json' -d '{"model":"embed","input":"test"}'
watch -n 2 nvidia-smi                              # VRAM per card while you test
nvidia-smi -q -d PERFORMANCE                       # "Clocks Event Reasons": all Not Active = no throttling
docker compose restart llama-swap                  # enough after a yaml edit (the yaml is in the bind-mounted models folder)
docker compose up -d                               # needed after a compose.yaml change (ports, env, mounts, memory limit)
docker compose logs -f llama-swap
```

Concepts and settings that bit us:

- **Groups.** `swap: true` means members take turns (loading one unloads the other). `exclusive: false` means this group does not evict other groups. `persistent: true` protects it from being unloaded by others. Current layout: `main` = gpt-oss and devstral on the 4080 (swap), `helpers` = embed, rerank, task on the 4070 Ti (no swap, no exclusive), `vision` = qwen3-vl and granite-docling. A model can belong to only one group.
- **GPU pinning.** `env: ["CUDA_VISIBLE_DEVICES=<GPU-UUID>"]` on each model. Get UUIDs with `nvidia-smi -L`. Never paste them into the public repo.
- **`ttl: 300`** unloads an idle model after 5 minutes, so helpers only hold VRAM when used. A slow first reply is the model loading.
- **`aliases: ["compact"]`** lets an old name keep working after a rename (a renamed `coder` to `devstral` gave 404s until an alias was added). The llama-swap web UI Playground remembers the last model in browser local storage, so pick the new name or hard refresh.
- **`concurrencyLimit: 200`** on `embed`: indexing a document fires many embedding requests at once, and the default cap returns **429 Too Many Requests**.
- **Flag meanings:** `-ngl 99` all layers on GPU; `-c` context size (the KV cache is what eats VRAM); `-ctk q8_0 -ctv q8_0` quantize the KV cache; `-fa on` flash attention; `-b/-ub` batch sizes (a big `-ub` costs compute buffer VRAM; for reranking `-ub` must exceed the longest query plus chunk); `--jinja` use the model's chat template; `--embedding --pooling last` for the embedder; `--reranking --pooling rank` for the reranker; `-np 1` one slot; `--mmproj file` adds vision.
- **VRAM budget:** 4080 (16 GB) holds one big model at a time (gpt-oss at 131k context about 15 GB, devstral at `-c 20480 -ub 512` about 15 GB). A start failure like `upstream command exited prematurely` is almost always out of VRAM: lower `-c` and `-ub`. The 4070 Ti (12 GB) cannot hold embed + rerank + task + qwen3-vl + docling together; `ttl` and groups keep it alive.
- **Power:** about 250 W of 320 W during chat generation is normal (memory-bandwidth bound); prompt processing is what draws full power.
- **YAML gotchas:** `models:` entries must be indented under `models:` (a block at column 0 gives `no model config for ...`); VS Code format-on-paste moves indentation, so set `"[yaml]": {"editor.formatOnPaste": false, "editor.formatOnSave": false, "editor.autoIndent": "keep"}` in the Remote settings, or edit with `nano`. The compose `memory: 8G` limit can OOM-kill big mmap loads (check `docker inspect llama-swap --format '{{.State.OOMKilled}}'`).
- **`LLAMA_SWAP_WATCH_CONFIG`** may not be honored by the image; verify by looking for `-watch-config` in `docker logs llama-swap | head`. If unsure, restart after edits.
- **llama-swap has no auth.** Keep 9292 LAN-only (CT firewall allows only CT 105).
- A successful `/v1/rerank` is not logged. Confirm it fired with `/running` or a health-check line for `rerank`.

## 25. Open WebUI (CT 102) settings that matter

Stack in `/opt/open-webui` (open-webui, redis, searxng). Remember: most settings live in the Open WebUI **database** after first launch, so changing `.env` does nothing for them. Change them in the admin UI.

```bash
docker exec open-webui curl -s http://llama-swap:8080/v1/models   # can it reach llama-swap on the ai network?
docker logs open-webui 2>&1 | grep -i -E 'redis|socket|websocket|origin'
docker compose up -d --force-recreate open-webui      # apply a changed .env
docker network inspect ai                             # both containers must be on it
```

- **Connections:** inside Docker use `http://llama-swap:8080/v1` (not 9292, not a LAN IP). A connection URL with no port defaults to 80 and fails with `Cannot connect to host llama-swap:80`. Hermes is `http://hermes:8642/v1`.
- **Join the `ai` network:** list `networks: [default, ai]` on the service. Listing only `ai` drops it off the default network and it loses redis and searxng.
- **Streaming only after refresh:** the websocket is rejected. `CORS_ALLOW_ORIGIN` takes origins separated by `;` (a missing `;` broke it once), and every address you browse from must be listed (including `http://localhost:3000` from a VS Code forwarded port). Needs `ENABLE_WEBSOCKET_SUPPORT=true`, `WEBSOCKET_MANAGER=redis`, and redis URLs with `redis://:PASSWORD@redis:6379/N`. In NPM turn on Websockets Support.
- **Do not share `.env` with other services.** SearXNG used `env_file: .env` and so received the database URL and keys. Give it its own file.
- **RAG settings** (Admin > Settings > Documents): embedding engine OpenAI-type with model `embed`, reranking engine External at `http://llama-swap:8080/v1/rerank` with model `rerank`, hybrid search on, Full Context and Bypass Retrieval off. Changing the embedding model means re-indexing every knowledge base. Vector DB is Chroma in the `open-webui_data` volume; the DB itself is on CT 101.
- **Reranker never fires?** Omega uses native function calling, which skips automatic retrieval, and the built-in Knowledge Base tool only browses files. Turn **Knowledge Base** off under Builtin Tools, and tick **Preload files** (the file\_context capability) so attached knowledge goes through hybrid search plus rerank. Test with a content question (not "what is chapter 2") while watching `curl -N localhost:9292/logs/stream/rerank`. Recreating a model resets every Builtin Tool to on, so re-check after a rebuild. Clone Omega as a docs model with Function Calling on Default if you want strict retrieval.
- **Do not chat with `rerank` or `embed`** in the model picker; they are not chat models (a 13k-token Open WebUI prompt overflows their context). Hide them under Workspace > Models.
- **Task model** and **compaction model** are set under Admin > Settings > Interface; compaction needs a larger context than `task` has.
- **Vision:** gpt-oss is text only. Options are a multimodal main model (`--mmproj`), or an Open WebUI Filter function whose `inlet()` swaps images for captions from `qwen3-vl`. Tick Vision on the model so the upload button shows.
- **Filter functions** (such as the mem0 memory filter) run inside Open WebUI as Python, edit the request in `inlet`, and make normal HTTP calls to llama-swap. They are pasted in under Admin > Functions and switched on Global.
- **Language drift** (answers in German or Spanish) came from a rebuilt model with default sampling and no language line; add "Reply in the language the user writes in" and copy sampling from the yaml (`temp 1.0, top-p 1.0, top-k 0` for gpt-oss, `0.15` for devstral).
- **OIDC:** one generic provider only, pointed at Authentik. `ENABLE_OAUTH_PERSISTENT_CONFIG=false` makes `.env` win.

## 26. Docling (docling-serve, CT 102)

Stack in `/opt/docling` (`compose.yaml`, `docling-cache/`). Image `docling-serve-cu130`, pinned to the 4070 Ti with `deploy.resources.reservations.devices`. No published port: Open WebUI reaches it at `http://docling-serve:5001` on the Docker network.

```bash
cd /opt/docling                                  # compose commands fail with "no configuration file provided" from the wrong folder
mkdir -p docling-cache && chmod -R 777 docling-cache   # create it yourself first; Docker would make it root-owned and Docling cannot write
docker compose up -d --force-recreate docling-serve
docker inspect -f '{{.HostConfig.Memory}} {{.HostConfig.MemorySwap}}' docling-serve   # 0 = no limit applied
docker inspect -f '{{.State.OOMKilled}}' docling-serve   # true = the memory cap killed it (working as designed)
docker exec docling-serve env | grep DOCLING
docker stats --no-stream
```

- **Open WebUI settings** (Admin > Settings > Documents): engine Docling, server URL `http://docling-serve:5001`, and the Docling Params JSON. Open WebUI sends params as form fields, so `picture_description_api` must be a **JSON string** (escaped inner quotes), pointing to `http://llama-swap:8080/v1/chat/completions` with model `qwen3-vl`. Validate before saving with `python3 -m json.tool`. `"do_ocr": false` skips OCR for PDFs that have real text.
- **`Invalid JSON: expected ident`** from the API means the nested object was sent as an object, not a string. **Leftover braces** from an old version also break the JSON.
- **Safe warnings:** RapidOCR `CUDAExecutionProvider is not in available providers` (OCR runs on CPU) and table `Discarding the NxM structure` messages.
- **Memory cap that stopped crashes:** `mem_limit: 8g`, `memswap_limit: 8g` (equal means no swap), `cpus: "4"`, `DOCLING_SERVE_ENG_LOC_NUM_WORKERS=1`, `DOCLING_PERF_PAGE_BATCH_SIZE=1`, `OMP_NUM_THREADS=4`. Confirm the variable names with `docker exec docling-serve env`. Big textbooks should be split into 50 to 100 page PDFs.
- **GPU check:** run `nvidia-smi` during a conversion; you should see a python process, then a `llama-server` for `qwen3-vl` (about 7.7 GB) on the 4070 Ti.
- Pin the image tag once it works; `:main` floats on every pull.

## 27. Memory pressure, swap and OOM triage

```bash
free -h; vmstat 1 5                  # si/so columns nonzero = actively swapping; zeros = swap is just full of idle pages
docker stats --no-stream             # which container is big (run again in a few hours to spot a leak)
docker inspect NAME --format '{{.State.OOMKilled}}'
dmesg -T | grep -i -E 'oom|killed process'      # kernel OOM kills (run on node1 or in the CT)
for f in /proc/[0-9]*/status; do awk '/^Name|^VmSwap/{printf $2" "$3" "}END{print ""}' $f; done | sort -k3 -n -r | head   # top swap users
```

- CT 102 is the heavy one (12 GB, plus swap). Container memory limits (`mem_limit`) protect the CT: the container dies instead of freezing everything. `llama-server` model loads are memory-mapped and count against the CT.
- **Resize a CT** from node1: `pct set 105 -memory 2048`. Clear stale host swap with `swapoff -a && swapon -a` when there is free RAM.
- **Never balloon a VM with a passthrough device** (VM 100): QEMU cannot free ballooned memory. Undo with `qm set 100 --delete balloon`.
- A container hitting its CT limit thousands of times (CT 105 did) is a sign to raise that CT's memory.
- `vm.swappiness` is a host setting (LXCs share the kernel).

## 28. Nextcloud, OnlyOffice and ClamAV (CT 104)

Stack in `/opt/docker/docs` (nextcloud, redis, onlyoffice, clamav). Nextcloud talks to Postgres on CT 101 over TLS. All `occ` commands run as the web user inside the container.

```bash
cd /opt/docker/docs && docker compose config -q        # no output = compose file is valid
alias occ='docker exec -u www-data nextcloud php occ'
occ config:system:get dbtype                           # pgsql = already on Postgres
occ config:system:get dbhost
occ config:system:set trusted_proxies 1 --value=<lab-ip>   # who may set forwarded headers
occ db:add-missing-indices; occ maintenance:repair --include-expensive
occ app:list | grep -i antivirus; occ app:enable files_antivirus; occ app:disable files_antivirus
occ config:app:set files_antivirus av_mode --value=daemon   # also av_host=clamav, av_port=3310
#   "Config value were not updated" means it already had that value, not a failure
docker exec nextcloud php -r "echo @fsockopen('clamav', 3310) ? 'ok' : 'blocked';"   # can Nextcloud reach ClamAV?
occ log:tail                                           # recent errors
occ taskprocessing:task:list                           # Assistant tasks: failed, or stuck on scheduled?
systemctl status nc-taskworker                         # the worker that runs Assistant tasks (restarts every ~60 s by design)
occ maintenance:mode --on | --off
curl -sI https://cloud.example.com | grep -i strict   # real HSTS header (the admin check hits plain HTTP, ignore its warning)
```

- **Assistant to llama-swap:** Connected accounts > OpenAI/LocalAI, set a default completion model; the `nc-taskworker` systemd unit must be running. Warnings clear after the first completed run.
- **Storage:** external mount (`files_external`, S3 type, host `<account>.r2.cloudflarestorage.com`, port 443, region `auto`, path style on) adds an R2 bucket as a folder. Primary object storage (`config:system:set objectstore ...`) only suits a fresh install and is one way. Files are stored as numbered objects; back up Postgres plus the bucket. Never type the key and secret into chat; clear shell history afterwards.
- **Pin the image** (`nextcloud:stable`) so a later `docker compose up -d` does not switch tracks. Back up `./nextcloud` and the database.
- **Login:** SSO through the `user_oidc` app and Authentik; the Nextcloud uid is linked by the Authentik user attribute `nextcloud_user_id`. Keep a direct local admin login as a fallback. After a DNS or network change, recreate the CT 104 containers so they pick up fresh resolver settings.
- **OnlyOffice** uses internal https `.lan` URLs for DocumentServer and Storage; needs `ALLOW_PRIVATE_IP_ADDRESS=true` to call Nextcloud on a private IP. "Download without jwt" in the log is a test without a token.
- Safe to ignore in the overview: Whiteboard, Talk backend, Client Push, AppAPI, email, 2FA enforcement.

## 29. Hermes, MCP and mem0 (CT 102)

```bash
docker logs --tail 100 hermes
docker exec hermes hermes memory status                 # mem0 provider active?
docker exec hermes hermes plugins install mem0ai/mem0/integrations/hermes-plugin-mem0
ls /root/.hermes/skills/*/                              # skills; delete .skills_prompt_snapshot.json if the list looks stale
KEY=$(grep '^API_SERVER_KEY=' /root/.hermes/.env | cut -d= -f2-)    # never echo it
curl -s -H "Authorization: Bearer $KEY" http://hermes:8642/v1/models   # from a container on the ai net
docker exec -it proxmox-mcp sh                          # proxmox MCP container (/opt/mcp, port 8000 inside)
curl -s -H "Authorization: Bearer $MCP_API_KEY" http://proxmox-mcp:8000/mcp   # protocol check, not a REST call
```

- **MCP** = a standard way to give an agent tools. Hermes has two servers in `/root/.hermes/config.yaml` under `mcp_servers`: Proxmox (`http://proxmox-mcp:8000/mcp`, bearer key, PVE user `mcp@pve` with role `McpOps`, no Sys.Modify, `execute_*` tools denied) and GitHub (hosted endpoint, fine-grained PAT in `.env`). Trim tools with `mcp_servers.<name>.tools.include` (fnmatch globs). Keep merge and delete tools out.
- **Agent looping** on its own MCP install or flooding context: remove stale skills and memory notes and keep one accurate skill (`homelab-context`), then start a fresh chat so the skills snapshot reloads.
- **Cloudflare MCP in Open WebUI:** add as an external tool server over OAuth; re-check the scopes the login granted and trim write access. Builtin tools like Tool Creation and Automations are worth switching off.
- **Hermes terminal backend is local and unsandboxed**, so `API_SERVER_KEY` must stay secret; the API port is unpublished on purpose. `9119 address in use` is harmless (the dashboard already serves it).
- **mem0** (`/opt/mem0`, `http://mem0:8000`, auth header from `ADMIN_API_KEY`): `curl -H "Authorization: Bearer $KEY" http://mem0:8000/memories?user_id=<user>&limit=500` (the default page is only 20). Config overrides (LLM `task`, embedder `embed`, 2560 dims, collection `memories_qwen3`, `hnsw` off because pgvector HNSW caps at 2000 dims) go in via `POST /configure` and persist in the `mem0_app` DB.
- **Never paste tokens into a chat**: memory extraction once stored a GitHub token. If it happens, revoke it, then wipe the memory and the history DB.

## 30. Authentik operations (CT 102, `/opt/authentik`)

```bash
cd /opt/authentik && docker compose logs -f server worker
docker compose exec worker ak create_recovery_key 10 <user>   # one-time recovery link; the number is MINUTES
docker compose exec server ak shell                            # Django shell (create invitations here; set created_by)
docker compose up -d --force-recreate server worker            # after .env or blueprint changes
stat -c '%a %n' blueprints/custom/homelab.yaml                  # blueprint must stay mode 644 or the worker cannot read it
```

- **Blueprints** (`custom/homelab.yaml`, kept in the stacks repo under `ct102-ai/authentik/`) define providers, apps, flows and groups so they can be rebuilt. The live file can hold blocks the repo copy lacks (Cloudflare Access), so merge, never overwrite. Providers: Open WebUI, Nextcloud, Proxmox, Cloudflare Access, pgAdmin, Beszel, Homepage and the forward-auth ones.
- **Forward auth** protects apps with no OIDC (NPM admin, Homepage): an Authentik proxy provider on the **embedded outpost** plus an `auth_request` block in the NPM host's Advanced tab (see the Homepage example in the project files `dashboard/finish-dashboard-steps.md`). New proxy providers must be added to the embedded outpost's provider list. Check `authentik_host` is `https://auth.example.com`. Big Cloudflare Access redirects need `proxy_buffer_size 128k; proxy_buffers 4 256k; proxy_busy_buffers_size 256k;` on the auth NPM host or you get a 502 "upstream sent too big header".
- **Accounts:** daily user `<user>`, break-glass `<admin-user>`. Users are invite only, and MFA is required at login (passkey plus TOTP backup; a passkey alone fails inside the Win11 VM). An invite is consumed on first page load, so open it in a private window and finish in one sitting.
- **Blueprint gotchas:** OAuth2 providers need explicit `grant_types`; enrollment `user_write` needs `user_type: internal`; scope mappings can force `email_verified`.
- **Proxmox SSO:** realm `authentik` (OpenID, groups claim), Authentik group entitlement `pve-admins` maps to a PVE group with Administrator. It only works from `pve.example.com` or `pve.lan...:8006`, not the IP. Fallback is `root@pam` or the `<user>@pve` login from the LAN or VPN.
- **Cloudflare Access** uses Authentik as its only identity provider, with a policy that allows one email. If Authentik is down, use `pve.lan` over LAN or WireGuard.
- **pgAdmin** (CT 101, Apache at `/pgadmin4/`) uses its built-in OAuth2 via `config_local.py`; OAuth users are separate from internal ones. A 502 there was a truncated `proxy_pass` in the NPM Advanced tab; fix with `location = / { return 302 /pgadmin4/; }`.
- **Docker containers keep their `resolv.conf` from creation**: after any DNS or network change, recreate them (`--force-recreate`), or Authentik, Nextcloud and the like fail to resolve `auth...`.
- WebAuthn on Proxmox: passkeys are tied to the domain they were registered on. A parent-domain ID (`example.com`, Origin blank) covers both names but needs re-registering; keep TOTP and `root@pam` as break-glass.

## 31. Homepage and Beszel dashboard (CT 106 `dash`)

```bash
cd /opt/docker/homepage && docker compose up -d --force-recreate   # re-read .env after adding a HOMEPAGE_VAR_ widget secret
docker logs --tail 50 homepage; docker logs --tail 50 beszel
systemctl status beszel-agent --no-pager                             # on node1 (binary agent, port 45876)
sensors                                                              # lm-sensors temps on node1
smartctl -a /dev/nvme0                                               # SMART needs SYS_RAWIO/SYS_ADMIN in the agent and a udev rule
```

- **Layout:** Homepage (services page, :3000) and the Beszel hub (:8090) on CT 106; agents on node1 (systemd, `GPU_COLLECTOR=nvml`, `DeviceAllow` for nvidia devices) and in Docker on CT 102, 104, 105 and 106. Hub-connects-to-agent SSH mode, so each agent's `.fw` allows 45876 only from CT 106. Only CT 105 may reach CT 106's ports 3000 and 8090.
- **Beszel SSO:** PocketBase admin lives at `/_/`. It hides collection editing by default (Settings > turn off "Hide collection create and edit controls"), then users > gear > Options > OAuth2. Beszel will not auto-create users and ignores unverified emails, so Authentik uses a scope mapping that marks email verified. After the iPhone app signs in (its redirect scheme is `beszel-companion://redirect`), set `DISABLE_PASSWORD_AUTH=true`.
- **Widgets** read least-privilege credentials from `.env` as `HOMEPAGE_VAR_*`: a PVE API token with PVEAuditor, an OPNsense API key (system activity and traffic only), Authentik service account, Nextcloud serverinfo token, Cloudflare tunnel-read token, AdGuard user. The NPM widget is skipped because its admin API is only on CT 105 localhost.
- **Alerts:** 22 rules (down 2 min, disk 85%, memory 90%, container health, node1 temp 80, network monitor loss). Beszel has no SMART alert type, so a daily SMART check on node1 is an open idea. Push goes through the Beszel Companion iPhone app.
- Backups named `*.bak-2026-12-05-*` on CT 102, 105 and 106 are to be deleted after about 12-12.

## 32. OPNsense, VLANs, DNS and the Wi-Fi AP

```bash
# OPNsense (ssh opnsense, csh shell: wrap in sh -c '...')
configctl filter reload                 # apply rule changes
configctl webgui restart                # restart the GUI
sh -c 'pfctl -sr | grep 3389'           # is a rule actually loaded?
wg show                                 # WireGuard peers and handshakes
cp /conf/config.xml /conf/config.xml.bak-$(date +%F)-reason

# DNS (CT 105 edge, AdGuard + NPM)
dig @<lab-ip> ai.lan.example.com +short     # ask AdGuard directly
dig ai.lan.example.com +short                 # ask whatever the client uses; differing answers = client bypasses AdGuard (VPN, WARP, browser Secure DNS)
curl -skI https://<lab-ip>:8443                  # AdGuard admin up? (self-signed for IP)
pct enter 105; docker ps; docker logs --tail 50 adguardhome

# OpenWrt AP (<lab-ip>, root key-only)
ssh root@<lab-ip> 'uci show wireless | grep ssid'
ssh root@<lab-ip> 'uci show network | grep -i vlan'
uci commit wireless && wifi reload                 # apply Wi-Fi changes
cp /etc/config/wireless /etc/config/wireless.bak-reason
```

- **Layout:** OPNsense VM 110 (WAN is a passed-through NIC, no other router). Subnets: Lab <lab-ip> (untagged), Trusted 10.0.20, IoT 10.0.30, Guest 10.0.40, VPN 10.0.50. GS108E switch: port 1 = AP (VLAN 1 untagged, 20/30/40 tagged), port 3 = node1 trunk, port 7 = Trusted access. SSIDs: <ssid> to Trusted, <ssid> (2.4 GHz only) to IoT, <ssid> with client isolation to Guest. DHCP is dnsmasq per VLAN; mDNS repeater runs on LAN, Trusted and IoT so AirPlay and Hue discovery work.
- **Asymmetric routing**: a host with two subnets on one wire breaks TCP. Stale ARP after moving NICs: make the host re-announce (`arping -U`) or wait.
- **Re-IP checklist** (the 192.168.1.x to 10.0.x move): NPM LAN-only list, `trusted_proxies` and `overwritecondaddr` in Nextcloud, tunnel origin IP, CT `.fw` files, `pg_hba.conf` addresses, AdGuard rewrites, and recreate containers for fresh DNS.
- **AdGuard:** `*.lan.example.com` is a wildcard rewrite to NPM; exact rewrites win over it (`win11.lan`, `pve.lan` style). The plain-HTTP admin port 82 stays blocked (`105.fw` `IN DROP -p tcp -dport 82`). DoH for Apple devices is `https://dns.example.com/dns-query/<clientid>`; NPM only lets known ClientIDs through. DoT (853) is LAN only. A cert reload cron (`/opt/docker/adguard/reload-cert.sh`, hourly) restarts AdGuard when NPM renews.
- **Rebind protection** on a router can strip private answers from public names; add an exception for the DNS server.
- **Persistent firewall rule on a Linux box** (as done on the old Jetson): a small `systemd` oneshot unit that checks with `iptables -C` before `-I`, instead of `iptables-persistent`, which clashes with Docker's chains.
- **OPNsense plugins in use:** `os-cloudflared` (the tunnel connector), `os-acme-client` (Let's Encrypt for the GUI), `os-ddclient` (keeps `vpn.example.com` on the WAN IP), CrowdSec, vnstat, qemu-guest-agent. Unbound forwards `lan.example.com` to AdGuard so the router can resolve `pve.lan`.
- **Firmware updater crash:** capture `/tmp/PHP_errors.log` and `opnsense-update -c` output before retrying; see the open thread.

## 33. Cloudflare: tunnel, Access, DNS and tokens

```bash
curl -sI https://ai.example.com | head -5            # from OUTSIDE the LAN: Access login (302) or app
curl -s https://pve.example.com/api2/json/version    # the cloud session proxy injects Access + API credentials; no auth flags needed
dig +short CNAME app.example.com                      # CNAME to <tunnel-id>.cfargotunnel.com
```

- **Tunnel `orin`** now runs from OPNsense (`os-cloudflared`), so the old Jetson and CT 105 connectors are gone. Public routes point at NPM over TLS: `https://<lab-ip>:443` with `originServerName` set to the matching `.lan` name (the LAN-only access list would otherwise 403 the tunnel). Config versions live in `/mnt/project-files/https/tunnel-orin-config-v*.json`; to roll back, restore an older JSON. A new public name needs: an NPM host with the public name added, a tunnel route, and a CNAME.
- **Access:** apps carry policies. A Service Auth policy lets API clients in with a service token (headers `CF-Access-Client-Id` and `CF-Access-Client-Secret`); a policy with action Allow, or one not attached to the app, still redirects to login. Authentik is the only identity provider for Access.
- **Tokens:** every Cloudflare token is least privilege (DNS-01 tokens: Zone Read plus DNS Edit; tunnel widget: Tunnel Read; R2: Object Read and Write on one bucket). They expire in about a year, so renew them together (about 2027-12). NPM and Proxmox ACME store the DNS token in plaintext by design.
- **Certificates:** one wildcard `*.lan.example.com` from Let's Encrypt via DNS-01 in NPM, Proxmox has its own ACME with the `cloudflare` plugin, OPNsense and the Win11 RDP cert have theirs. A CAA record limits issuers.
- **R2** is S3-compatible: endpoint `https://<account-id>.r2.cloudflarestorage.com`, region `auto`, path-style on.
- **Cloudflare MCP / API from Claude:** docs and API servers are read through the connector; check what scopes a login granted.

## 34. Proxmox deep dive (node1)

```bash
pveum user token add claude@pve cloud --privsep 1          # API token (shown once; store as a secret, never in chat)
pveum role add ClaudeOps -privs "Sys.Audit VM.Audit VM.PowerMgmt VM.Snapshot Datastore.Audit"
pveum acl modify / --tokens 'claude@pve!cloud' --roles ClaudeOps
pveum realm list; pveum group list
pct set 105 -memory 2048                                  # change a CT's RAM
pct set 101 -net0 name=eth0,bridge=vmbr0,firewall=1,hwaddr=<MAC>,ip=<lab-ip>,gw=<lab-ip>,type=veth && pct reboot 101   # static IP (keep the MAC)
qm set 100 --delete balloon                               # drop a setting
qm snapshot 100 pre-change; qm rollback 100 pre-change
pct snapshot 105 post_cutover; pct listsnapshot 105
pct exec 101 -- runuser -u postgres -- psql -c '\l'      # DBs live in a native Postgres, not Docker
cat /etc/pve/firewall/cluster.fw; cat /etc/pve/firewall/102.fw
pvecm updatecerts --force                                  # regenerate cluster certs after a rename
vzdump 102 --storage VolII --mode snapshot                 # no backup job exists yet, a known gap
dmesg -T | grep -i -E 'nvme|dmar|i/o error'
lspci -nnk | grep -A3 -i vga                                # passthrough device and driver
```

- **CT firewall file** `<ctid>.fw`: `[OPTIONS] enable: 1`, then `[RULES]` such as `IN ACCEPT -source <lab-ip> -p tcp -dport 3000 -log nolog` followed by `IN DROP -p tcp -dport 3000`. Rules apply to the CT's `net0` only when `firewall=1` on that NIC. A new service on a CT needs its port added here. Back up with `cp` before editing; an extra enabled cluster firewall can lock you out, so test from another session.
- **API privileges:** the API cannot run commands inside CTs (use `pct exec` over SSH). Token privilege-separation means the token and the user both need the role. VM config such as `hostpci` and `args` is root-only.
- **iGPU passthrough to VM 100:** `hostpci0` with `legacy-igd=1,romfile=igd.rom`, machine `pc`, `args: -set device.hostpci0.x-igd-lpc=on`, vfio ids and an i915/xe blacklist. Take a snapshot first.
- **NVMe controller drops:** `nvme_core.default_ps_max_latency_us=0 pcie_aspm=off` in `/etc/default/grub`, then `update-grub` and reboot; device names (nvme0/1) can swap between boots, so identify disks by serial.
- **ZFS pool `VolII`** (3 SATA disks) mounts at `/VolII`; `VolI` is LVM-thin for CT disks. Verify with `zpool status` before changes. Beszel agents need caps for SMART (`smartctl` group udev rule).
- **Update all CTs:** `pct list`, then per CT `pct exec N -- apt-get update && apt-get -y upgrade`, snapshot first for anything with a database; Docker image updates are `docker compose pull && docker compose up -d` per stack, one stack at a time.
- **Order and boot:** OPNsense VM 110 order 1, CT 101 order 2, CT 105 order 3, all `onboot`. If the lab is dead after a reboot, check `qm status 110` first.

## 35. Windows VM, RDP, Time Machine and VS Code

```powershell
# Win11 VM 100 (run as admin inside the VM)
Get-ChildItem Cert:\LocalMachine\My | Format-Table Subject,NotAfter,Thumbprint
& 'C:\Program Files\simple-acme\wacs.exe' --renew --baseuri https://acme-v02.api.letsencrypt.org/
Get-ScheduledTask | ? TaskName -like 'simple-acme*'
```

- **RDP cert:** the VM is reached at `win11.lan.example.com` (exact AdGuard rewrite). `simple-acme` (win-acme's successor) uses DNS-01 with a Cloudflare token kept in its vault (`vault://json/<key>`, the full URI is required or it silently refuses), and a hook script grants NETWORK SERVICE read on the key and binds it to RDP. Renewal is a SYSTEM scheduled task. NLA is forced; the RDP firewall is scoped to the Lab, Trusted and VPN subnets; OPNsense allows 3389 to alias `WIN11` from Trusted and VPN.
- **RDP quality:** smeared colours were fixed by disabling the Mac Windows App hardware acceleration and Retina scaling, and by the VM policy `AVC444ModePreferred=1`. The VM has no discrete GPU.
- **Time Machine (CT 103):** Samba on VolII. `ss -ltnp | grep 445` must show smbd on the LAN address, not only 127.0.0.1; restart `smbd` after changing `interfaces =`. Mac side: `tmutil destinationinfo`, `tmutil removedestination <ID>`, `tmutil startbackup`, `tmutil latestbackup`. `smbpasswd timemachine` sets the Samba password (via `pct exec 103 --`).
- **VS Code:** Remote-SSH uses `~/.ssh/config` (so ProxyJump works); a forwarded port makes the browser origin `http://localhost:3000`, which must be in `CORS_ALLOW_ORIGIN`. Open **Remote Settings (JSON)** (not User) for settings that apply on the server. The formatter rules: one formatter per language; Prettier owns JSON, Red Hat YAML owns YAML if both are installed. Custom model entries live in `chatLanguageModels.json` (Custom Endpoint to `http://localhost:8642/v1/chat/completions`); the older Continue extension was discontinued.
- **Terminal editing fallback:** `nano /path/file` does not reformat (use it when VS Code fights YAML indentation).
- **Learning habit:** write the plan as plain-English steps first, then code one step at a time and run after every few lines; read errors from the bottom up.

## 36. Symptom to likely cause (whole lab)

| Symptom | Likely cause | First check |
| --- | --- | --- |
| `no router for requested model` (404) | Model id not in llama-swap, often a rename | `curl localhost:9292/v1/models`; add an `aliases` entry |
| `429 Too Many Requests` while indexing | Embed concurrency cap | `concurrencyLimit` on `embed` |
| Model fails to start, `exited prematurely` | Out of VRAM or wrong filename | `nvidia-smi`; lower `-c`/`-ub`; `ls models` |
| `Cannot connect to host llama-swap:80` | Connection URL missing `:8080` | Open WebUI Documents settings |
| Chat replies only after refresh | Websocket rejected (CORS origin, proxy) | `docker logs open-webui` for `not an accepted origin` |
| Reranker never fires | Native tool path or Knowledge Base builtin tool | Turn off Knowledge Base builtin, tick Preload files |
| Docling `Invalid JSON` | `picture_description_api` not a JSON string | Validate the params JSON |
| Docling crash, CT thrashing, swap full | Big PDF, no memory cap | `mem_limit`/`memswap_limit`, split the PDF |
| `permission denied` on `docling-cache` | Folder created by Docker as root | `chmod -R 777 docling-cache` |
| `no configuration file provided` | Wrong folder | `cd` into the stack folder |
| Env change ignored | Container not recreated | `docker compose up -d --force-recreate` |
| Open WebUI setting ignored after `.env` edit | Value stored in DB | Change it in the admin UI |
| Name resolves wrong or not at all | Client bypassing AdGuard, or stale container resolver | `dig @<lab-ip>`; recreate the container |
| 403 from VPN | NPM LAN-only list | SOCKS proxy via `ssh -D 1080 node1` or add the VPN subnet |
| 502 on a public name | Tunnel route, NPM host or backend down | Tunnel origin, NPM host, `docker ps` |
| 502 `upstream sent too big header` | Large Authentik/Access cookies | Raise NPM proxy buffer sizes on the auth host |
| NPM host 502 after an edit | Broken Advanced block (truncated `proxy_pass`) | Clear the Advanced tab |
| Login loops or SSO fails after re-IP | Proxy/trusted-proxy lists or resolver stale | Nextcloud `trusted_proxies`; recreate Authentik containers |
| Proxmox SSO button fails | Wrong URL (IP) | Use `pve.lan...:8006` or `pve.example.com` |
| Passkey fails on the other Proxmox name | WebAuthn ID tied to one domain | Parent-domain ID or TOTP |
| `Permission denied (publickey)` over SSH | Wrong key or `IdentitiesOnly` | `ssh -v`; key `id_ed25519_2026` |
| SSH timeout from Trusted to a CT | Deliberate OPNsense rule | `ssh docker` via node1 |
| Service up but unreachable by IP | CT firewall (intended) | `/etc/pve/firewall/<ctid>.fw` |
| Time Machine cannot connect | smbd bound to localhost | `ss -ltnp \| grep 445`; restart `smbd` |
| Nextcloud Assistant idle | Worker stopped | `systemctl status nc-taskworker` |
| `Config value were not updated` (occ) | Already that value | Read it back with `config:app:get` |
| mem0 returns only 20 rows | Default page size | Add `limit=` |
| Agent loops on tools | Stale skills or notes | Prune skills, fresh chat |
| Node freezes with NVMe I/O errors | NVMe power-state bug | GRUB `nvme_core.default_ps_max_latency_us=0` |
| Cert warning on an IP | Certs are for names | Use the `.lan` name |
| `OOMKilled: true` | Memory limit working | Raise the limit or reduce the job |

## 37. Where things live (no secrets)

| Thing | Location |
| --- | --- |
| Network map and symptom table | `~/ssh/homelab-troubleshooting.md` |
| SSH config and key | `~/.ssh/config`, `~/.ssh/id_ed25519_2026` |
| Hermes tunnel | `~/Library/LaunchAgents/local.hermes-tunnel.plist` |
| VS Code model entries | `~/Library/Application Support/Code/User/chatLanguageModels.json` |
| Docker stacks (CT 102) | `/opt/<stack>/compose.yaml` and `.env` |
| Hermes home, config, skills | `/root/.hermes/` (`config.yaml`, `.env`, `skills/`) |
| NPM data | `/opt/docker/npm/data` on CT 105 |
| CT firewalls | `/etc/pve/firewall/<ctid>.fw` on node1 |
| OPNsense config backups | `/conf/config.xml.bak-*` |
| Claude memory notes | `~/.claude/projects/-Users-<me>-ssh/memory/` |
| llama-swap config and models | /opt/llama-swap/models/llama-swap.yaml (CT 102) |
| Open WebUI, Docling, Nextcloud stacks | /opt/open-webui, /opt/docling (CT 102); /opt/docker/docs (CT 104) |
| Authentik, mem0, MCP, Hermes | /opt/authentik, /opt/mem0, /opt/mcp, /opt/hermes (CT 102) |
| Homepage and Beszel | /opt/docker/homepage, /opt/docker/beszel (CT 106) |
| Tunnel config versions, dashboard steps, Hermes skills | project files: https/, dashboard/, hermes/ |
| Public sanitized stacks | github.com/<owner>/stacks (per-CT folders, PRs only) |
| Dated config backups | \*.bak-YYYY-MM-DD-reason next to each file; delete after about a week |
