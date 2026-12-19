# Forgejo

Local git server (Forgejo 17, Postgres on CT 101), set up 2026-12-19. Its job: hold the lab's own repos (compose stacks, later an Ansible
repo) so they do not depend on GitHub.

## Setup

1. Postgres (CT 101): create database and role `forgejo`, add one `hostssl forgejo forgejo <ct102-ip>/32 scram-sha-256` line to `pg_hba.conf`, reload.
2. CT 102: `/opt/forgejo/compose.yaml` and `.env` (from `.env.example`, `chmod 600`); `docker compose up -d`. The first start needs the install
   wizard answers or the `FORGEJO__...` variables above; `INSTALL_LOCK=true` skips the wizard once the database is set up.
3. Names: an AdGuard rewrite `git.lan.<domain>` to the NPM address, then an NPM proxy host to `http://<ct102-ip>:3001` with the wildcard
   `*.lan.<domain>` certificate, Force SSL, HTTP/2, HSTS and the LAN-only access list.
4. Firewall (Proxmox, CT 102): port 3001 is already in the "NPM -> backends" ACCEPT and the backends DROP rules.

## Settings worth knowing

- `DISABLE_REGISTRATION=true`: anyone on the LAN could create an account otherwise. Create accounts as admin
  (Site Administration > User Accounts). Do not leave the admin password in a file on the host.
- `DISABLE_SSH=true`: SSH is not published, so the UI would show clone URLs that cannot work. Use HTTPS with an access token.
- `ROOT_URL` and `DOMAIN` must be the public name (`git.lan.<domain>`), or clone URLs and webhooks point at `localhost`.

## Backups

Not scheduled yet. A manual backup is a `pg_dump -Fc forgejo` on CT 101 plus a tarball of `/opt/forgejo` (the compose file, `.env` and `data`),
copied into the backup volume on the node. Both contain secrets.
