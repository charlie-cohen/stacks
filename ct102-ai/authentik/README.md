# authentik: single sign-on for the lab

One account, one login page, and every app trusts it. Users sign in with a password plus a passkey or an authenticator app, and groups decide which apps they can open.

## How it fits

```mermaid
flowchart LR
  user["Browser"] -->|"auth.example.com"| tunnel["Cloudflare tunnel"]
  tunnel --> ak["authentik<br/>CT 102 :9000"]
  ak --> pg["PostgreSQL<br/>CT 101"]
  user -->|"ai.example.com"| owui["Open WebUI"]
  owui -.->|OIDC| ak
```

- **server** serves the login pages and the OIDC endpoints. **worker** runs background jobs and applies blueprints.
- The database is the shared PostgreSQL on CT 101, so there is one database host to back up. authentik has not needed Redis since 2025.10.
- The worker has no `docker.sock` mount. Only OIDC providers are used, not managed outposts, so it never needs control of Docker.

## What `blueprints/homelab.yaml` sets up

| Piece | What it does |
| --- | --- |
| `invite-enrollment` flow | Sign-up works only with an invite link. New users pick a username, name, email and a password (12+ characters, checked against known breaches), then add a passkey or authenticator app. |
| `homelab-users` group | Every invited user lands here. Apps grant access by group. |
| Required second factor | The default login flow asks anyone without a second factor to add a passkey or an authenticator app before continuing. |
| Open WebUI app | OIDC provider with a strict redirect URI, open to `homelab-users` and authentik admins. |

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

## Adding the next app

Add a provider, application and group binding to `blueprints/homelab.yaml` following the Open WebUI entries, apply it with `docker compose exec worker ak apply_blueprint custom/homelab.yaml`, then point the app at `https://auth.<domain>/application/o/<slug>/.well-known/openid-configuration`.

## Upgrading

Change `AUTHENTIK_TAG` in `.env`, read the release notes for that version, back up the `authentik` database, then `docker compose pull && docker compose up -d`.
