# mem0 shared memory (CT 102)

One self-hosted [mem0](https://docs.mem0.ai/open-source/features/rest-api) server that both
**Hermes Agent** and **Open WebUI** read and write, so a fact learned in one is recalled in the other.

```
Hermes (mem0 plugin, self-hosted mode) ─┐
                                        ├─> mem0:8000 ──> Postgres+pgvector (CT 101: mem0, mem0_app)
Open WebUI (mem0 Filter function) ──────┘        └──> llama-swap: `task` (extract facts), `embed` (vectors)
```

Both clients use the same mem0 `user_id`, so they share one memory pool. Writes are tagged
`agent_id` = `hermes` / `open-webui` and `metadata.channel`, so you can still tell where a memory came from.

## First-time setup

1. **Postgres (CT 101)** – new role + two databases, pgvector in `mem0`:
   ```sh
   su postgres -c psql <<'SQL'
   CREATE ROLE mem0 LOGIN PASSWORD :'pw';   -- or \password mem0
   CREATE DATABASE mem0 OWNER mem0;
   CREATE DATABASE mem0_app OWNER mem0;
   \c mem0
   CREATE EXTENSION IF NOT EXISTS vector;
   SQL
   ```
   Add one `pg_hba.conf` line per DB (`hostssl mem0 mem0 <ct102-ip>/32 scram-sha-256`, same for `mem0_app`, matching the other apps) and reload.
2. **Source + .env (CT 102)**:
   ```sh
   cd /opt/mem0 && git clone --depth 1 --branch v2.2.1 https://github.com/mem0ai/mem0 src
   cp .env.example .env && chmod 600 .env   # fill secrets with openssl rand, never echo
   docker compose up -d --build
   ```
3. **Vector settings** (once; saved in `mem0_app`, survives restarts). Qwen3-Embedding-4B returns
   2560-d vectors; pgvector's HNSW index stops at 2000-d, so store them unindexed (exact search is
   instant at home-lab scale). The server's built-in default is 1536-d, so use a new collection name.
   (In practice the default `memories` table was never created, so there was nothing to drop.)
   ```sh
   docker exec mem0 python - <<'PY'
   import os, json, urllib.request
   cfg = {"vector_store": {"config": {"collection_name": "memories_qwen3", "embedding_model_dims": 2560, "hnsw": False}}}
   req = urllib.request.Request("http://127.0.0.1:8000/configure", json.dumps(cfg).encode(),
         {"Content-Type": "application/json", "X-API-Key": os.environ["ADMIN_API_KEY"]})
   print(urllib.request.urlopen(req).read())
   PY
   # If a 1536-d `memories` table exists and is empty: DROP TABLE memories (db mem0, CT 101)
   ```
4. **Hermes** (container `hermes`, data in `/root/.hermes` on the host):
   ```sh
   docker exec hermes hermes plugins install mem0ai/mem0/integrations/hermes-plugin-mem0   # flagged "unreviewed source" (not in the Hermes catalog); it is mem0's official plugin
   docker exec hermes hermes plugins enable mem0
   docker exec hermes hermes config set memory.provider mem0
   # /root/.hermes/mem0.json (600): {"mode":"platform","host":"http://mem0:8000","user_id":"charlie"}
   # /root/.hermes/.env: MEM0_API_KEY=<same as ADMIN_API_KEY>, MEM0_TELEMETRY=false
   docker restart hermes && docker exec hermes hermes memory status
   ```
5. **Open WebUI**: Admin Panel > Functions > + > paste `../open-webui/functions/mem0_memory.py`,
   save, enable, set it **Global**. Valves: `api_key`, `user_map` = `<your email>=charlie`.

## Notes
- mem0 telemetry is off (`MEM0_TELEMETRY=false`).
- `docker compose restart` does not re-read `.env`; use `docker compose up -d --force-recreate`.
- API docs: `http://mem0:8000/docs` from inside the `ai` network.
