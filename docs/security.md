# Security

## Remote access

- Remote access only through a Cloudflare tunnel with Cloudflare Access in front.
- No inbound ports are open to the internet.

## Identity and single sign-on

- One self-hosted identity provider (authentik) for people: invite-only sign-up, and every login needs a passkey or authenticator app. See [authentik](../ct102-ai/authentik/README.md).
- Apps trust it over OIDC, and group membership decides who can open which app.
- Open WebUI uses it today; local password login is kept as a fallback.

## Encryption

- Trusted TLS certificates on internal names, from a Let's Encrypt wildcard certificate issued by DNS challenge.
- Encrypted DNS: AdGuard Home serves DNS over HTTPS and DNS over TLS.
- The remote DNS-over-HTTPS endpoint answers only on a private path. Requests to any other path are rejected.

## Administration

- Proxmox admin uses a named account with two-factor authentication and passkeys.
- SSH is key-only.
- The root account is kept for emergencies only.
- The management interface uses a trusted certificate.

## Secrets

- Cloudflare API tokens are limited to one zone, with minimal permissions and an expiry date.
- No secrets, addresses, or private domain names are stored in this repo.

## Known gaps I am closing

- Scheduled, off-box backups of host configuration and service data, with tested restores. Copies are already kept in one place; see [backups](backups.md).
- Single sign-on for the remaining services (Nextcloud, Proxmox, ONLYOFFICE).
