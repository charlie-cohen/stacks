# authentik: single sign-on for the lab

One account, one login page, and every app trusts it. Users sign in with a password plus a passkey or an authenticator app, and groups decide which apps they can open.

## How it fits

```mermaid
flowchart LR
  user["Browser"] -->|"auth.example.com"| tunnel["Cloudflare tunnel"]
  tunnel --> ak["authentik<br/>CT 102 :9000"]
  ak --> pg["PostgreSQL<br/>CT 101"]
  user -->|"ai.example.com"| owui["Open WebUI"]
  user -->|"cloud.example.com"| nc["Nextcloud<br/>CT 104"]
  user -->|"pve.example.com"| pve["Proxmox VE"]
  owui -.->|OIDC| ak
  nc -.->|"OIDC (user_oidc app)"| ak
  pve -.->|"OIDC (OpenID realm)"| ak
  user -->|"pgadmin.lan.example.com"| pga["pgAdmin<br/>CT 101"]
  pga -.->|"OIDC (built-in OAuth2)"| ak
  user -->|"npm.lan.example.com"| npm["Nginx Proxy Manager<br/>CT 105 edge"]
  npm -.->|"forward auth (embedded outpost)"| ak
```

- **server** serves the login pages and the OIDC endpoints. **worker** runs background jobs and applies blueprints.
- The database is the shared PostgreSQL on CT 101, so there is one database host to back up. authentik has not needed Redis since 2025.10.
- The worker has no `docker.sock` mount. Apps use OIDC, plus one forward-auth proxy provider served by the **embedded** outpost inside the server container, so authentik never needs to start outpost containers.

## What `blueprints/homelab.yaml` sets up

| Piece | What it does |
| --- | --- |
| `invite-enrollment` flow | Sign-up works only with an invite link. New users pick a username, name, email and a password (12+ characters, checked against known breaches), then add a passkey or authenticator app. |
| `homelab-users` group | Every invited user lands here. Apps grant access by group. |
| Required second factor | The default login flow asks anyone without a second factor to add a passkey or an authenticator app before continuing. |
| Open WebUI app | OIDC provider with a strict redirect URI, open to `homelab-users` and authentik admins. |
| Nextcloud app | OIDC provider for Nextcloud's `user_oidc` app, open to `homelab-users` and authentik admins. A `nextcloud` scope sends the Nextcloud user ID. |
| Nginx Proxy Manager app | Proxy provider in forward-auth (single application) mode on the embedded outpost, authentik admins only. NPM checks it before serving its admin page; see `ct105-edge/npm/README.md`. |
| Homepage app | Forward-auth proxy provider on the embedded outpost, authentik admins only, in front of the dashboard on CT 106. |
| Beszel app | OIDC provider for Beszel's built-in OAuth2 login (web and iPhone app), authentik admins only. |
| pgAdmin app | OIDC provider for pgAdmin's built-in OAuth2 login, authentik admins only. |
| Proxmox VE app | OIDC provider for Proxmox's built-in OpenID realm, open to authentik admins only. Its `pve-admins` entitlement arrives in Proxmox as the group `pve-admins-authentik`. |

The blueprint is declarative: the worker re-applies it, so changes belong in the file, not only in the admin UI.

## First-time install

1. On CT 101, create the role and database:
   ```sql
   CREATE ROLE authentik LOGIN PASSWORD '<db-password>';
   CREATE DATABASE authentik OWNER authentik;
   ```
2. On CT 102, in `/opt/authentik`: copy `.env.example` to `.env`, fill it in (`chmod 600 .env`), copy `blueprints/`, then `docker compose up -d`.
3. Add a tunnel route `auth.<domain>` to `http://<ct102-ip>:9000`, without a Cloudflare Access gate (authentik is the login).
4. **Right away**, open `https://auth.<domain>/if/flow/initial-setup/` and set the `akadmin` password. Until you do, anyone who finds that page can claim the admin account.

## Inviting someone

1. Admin interface → **Directory → Invitations → Create**.
2. Name it after the person, set **Flow** to `invite-enrollment`, tick **Single use**, and set an expiry (7 days is plenty).
3. Open the invitation and copy its link (it looks like `https://auth.<domain>/if/flow/invite-enrollment/?itoken=...`). Send it to them.
   The link works once: a single-use invite is spent as soon as the page first loads. Tell them to open it in a private window while logged out and finish in one go; if they reload or lose the page, make a new invite.
4. They create their account, and on first login they're asked to add a passkey or authenticator app.
   Suggest they also add an authenticator app and recovery codes (user settings → MFA Devices). A passkey saved on one device can't be used from another machine, such as a VM without Bluetooth.
5. To give access to an app, add the user to that app's group (today, `homelab-users` covers Open WebUI).

Email is optional. Without SMTP set in `.env`, you send the link yourself and password resets go through an admin.

## Signing in to Open WebUI

The Open WebUI login page shows **Continue with Authentik** next to the normal password form. Accounts are matched by email, so an existing Open WebUI user who signs in through authentik with the same email lands in their existing account.

The authentik invite is the only gate: Open WebUI's default role is `user`, so invited people can chat right away. Open WebUI saves this setting in its database, so change it in Admin Panel → Settings → General → Default User Role rather than only in `.env`.

## Removing someone

Directory → Users → the user → **Deactivate**. They can no longer sign in anywhere authentik is used. Their sessions in apps end when those apps next check in.

## Signing in to Nextcloud

Nextcloud uses its own OpenID Connect app (`user_oidc`), so the login page shows a **Log in with authentik** button above the normal form. The password form and Nextcloud's own two-factor stay on as the fallback, and `https://cloud.<domain>/login?direct=1` always shows the local form.

Setup on CT 104 (once):

```sh
docker exec -u www-data nextcloud php occ app:install user_oidc
# the client secret comes from authentik (Applications > Providers > Nextcloud); read it from stdin, never type it into the command line
docker exec -i -u www-data nextcloud sh -c 'read -r S; php occ user_oidc:provider authentik \
  --clientid=nextcloud --clientsecret="$S" \
  --discoveryuri=https://auth.<domain>/application/o/nextcloud/.well-known/openid-configuration \
  --scope="openid email profile nextcloud" --unique-uid=0 \
  --mapping-uid=user_id --mapping-display-name=name --mapping-email=email'
```

How accounts match: the `nextcloud` scope sends `user_id`. It is the authentik user's `nextcloud_user_id` attribute if set, otherwise their authentik UUID. To link someone to the Nextcloud account they already have, set `nextcloud_user_id` to that Nextcloud username on their authentik user (Directory > Users > Edit > Attributes). The app then signs them into the existing account instead of making a new one, and updates its display name and email from authentik.

Group sync is off on purpose: with it on, a login would drop people from Nextcloud groups that authentik does not send, including `admin`.

## Signing in to Proxmox VE

Proxmox uses its built-in OpenID Connect realm, named `authentik`. The `pam` and `pve` realms stay, so `root@pam` and local users still sign in as before.

Setup on the Proxmox host (once):

```sh
pveum group add pve-admins-authentik --comment "Admins from authentik"
pveum acl modify / --groups pve-admins-authentik --roles Administrator
pveum realm add authentik --type openid \
  --issuer-url https://auth.<domain>/application/o/proxmox/ \
  --client-id proxmox --client-key "$(cat /root/authentik-proxmox.secret)" \
  --username-claim username --autocreate 1 \
  --scopes "email profile entitlements" \
  --groups-claim entitlements --groups-autocreate 1 --groups-overwrite 1 \
  --comment "authentik SSO"
shred -u /root/authentik-proxmox.secret
```

- Users appear as `<authentik username>@authentik` the first time they sign in.
- Roles come from entitlements on the Proxmox app in authentik. `pve-admins` (bound to authentik admins) becomes the Proxmox group `pve-admins-authentik`, which has Administrator on `/`. To give someone narrower rights, add another entitlement, then grant the matching `<name>-authentik` group a role in Proxmox.
- `--groups-overwrite 1` makes authentik the source of truth: removing an entitlement removes the Proxmox group at the next login. It only touches `@authentik` users.
- Second factors happen in authentik, so authentik users need no Proxmox TFA. Keep TFA on `root@pam`.
- Proxmox sends the browser's own address as the redirect URI, so every way you open Proxmox must be listed in the provider (`PROXMOX_HOST` and `PROXMOX_LAN_URL`).

## Signing in to pgAdmin

pgAdmin (CT 101, under Apache at `/pgadmin4`) uses its built-in OAuth2/OIDC login. The login page shows a **Login with authentik** button, and the email/password form stays on as the fallback.

Setup on CT 101 (once). Put the client secret from authentik (Applications > Providers > pgAdmin) in `/etc/pgadmin/authentik.secret`, owned `root:www-data`, mode `640`, without ever typing it into a command line. Then add to `/usr/pgadmin4/web/config_local.py`:

```python
with open("/etc/pgadmin/authentik.secret") as f:
    _AK_SECRET = f.read().strip()

AUTHENTICATION_SOURCES = ["oauth2", "internal"]
OAUTH2_AUTO_CREATE_USER = True
OAUTH2_CONFIG = [{
    "OAUTH2_NAME": "authentik",
    "OAUTH2_DISPLAY_NAME": "authentik",
    "OAUTH2_CLIENT_ID": "pgadmin",
    "OAUTH2_CLIENT_SECRET": _AK_SECRET,
    "OAUTH2_SERVER_METADATA_URL": "https://auth.<domain>/application/o/pgadmin/.well-known/openid-configuration",
    "OAUTH2_SCOPE": "openid email profile",
    "OAUTH2_USERNAME_CLAIM": "email",
    "OAUTH2_ICON": "fa-key",
    "OAUTH2_BUTTON_COLOR": "#fd4b2d",
}]
```

Then `systemctl restart apache2`.

- pgAdmin keeps OAuth2 users apart from its internal users, even with the same email. The first authentik login creates a new pgAdmin user with the plain User role and no saved servers. Promote it to Administrator from the old internal admin (Users), and move saved servers over with Tools > Import/Export Servers.
- pgAdmin can't reuse an OAuth2 login as a key for saved DB passwords, so it asks for a master password once per session if you save them.
- Only switch `AUTHENTICATION_SOURCES` to `["oauth2"]` after an authentik user is an Administrator; keeping `internal` is the way back in when authentik is down.

## Signing in to Nginx Proxy Manager

NPM has no OIDC support, so the `npm-admin` app uses forward auth: NPM's nginx asks authentik's embedded outpost before serving the admin page, and redirects to the authentik login when there is no session. NPM's own login form still follows. The NPM settings and the SSH-tunnel way back in are in `ct105-edge/npm/README.md`.

The blueprint sets the embedded outpost's provider list, so a later proxy provider has to be added to that list too.

## Signing in to Cloudflare Access

Cloudflare Access uses authentik as a **generic OpenID Connect** login method, next to its one-time email PIN. Apps behind Access then offer **authentik** on the Access login page. Access policies still decide who gets in: authentik proves who you are, and the policy checks that email.

Setup in Cloudflare Zero Trust (once): **Settings > Authentication > Login methods > Add > OpenID Connect**:
- Auth URL `https://auth.<domain>/application/o/authorize/`
- Token URL `https://auth.<domain>/application/o/token/`
- Certificate URL `https://auth.<domain>/application/o/cloudflare-access/jwks/`
- Client ID `cloudflare-access`, Client secret from the authentik provider, PKCE on, scopes `openid email profile`.

Then tick it under each Access application's **Login methods**. Keep the email PIN ticked as a fallback, so Access still works if authentik is down.

## Adding the next app

Add a provider, application and group binding to `blueprints/homelab.yaml` following the Open WebUI entries, apply it with `docker compose exec worker ak apply_blueprint custom/homelab.yaml`, then point the app at `https://auth.<domain>/application/o/<slug>/.well-known/openid-configuration`.

## Upgrading

Change `AUTHENTIK_TAG` in `.env`, read the release notes for that version, back up the `authentik` database, then `docker compose pull && docker compose up -d`.
