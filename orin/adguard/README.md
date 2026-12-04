# AdGuard Home

The lab's DNS server on orin. It answers plain DNS on port 53, DNS-over-TLS and DNS-over-QUIC on 853, and serves both its admin page and DNS-over-HTTPS on its HTTPS port, using NPM's wildcard `*.lan.<domain>` certificate.

## Admin page behind authentik (forward auth)

AdGuard Home has no single sign-on of its own, so it uses the same pattern as the NPM admin page (see `orin/npm/README.md`): the `adguard.lan.<domain>` proxy host in NPM asks authentik's embedded outpost first, then AdGuard's own login follows as a second gate.

The authentik side (proxy provider in `forward_single` mode, the `adguard-admin` app open to authentik admins only, and the embedded outpost's provider list) lives in `ct102-ai/authentik/blueprints/homelab.yaml`. It needs `ADGUARD_ADMIN_HOST` in authentik's `.env`.

### What is not behind authentik

- **DNS-over-HTTPS** (`/dns-query` and `/dns-query/<ClientID>`). Phones and laptops can't sign in to authentik, so these paths skip the check below. The public DoH name is a separate NPM proxy host and is not affected.
- **The HTTPS port on orin itself.** AdGuard serves its admin page and DoH on the same port, so the port can't be closed. Anyone on the lab network who goes straight to it still meets AdGuard's own login, which is why that password stays strong.

### NPM proxy host settings

Edit the `adguard.lan.<domain>` proxy host:

- **Details**: keep the forward target (`https`, orin's IP, AdGuard's HTTPS port) and the `LAN only` access list, and turn on **Websockets Support**.
- **Advanced**: paste the block below, with `<authentik-ip>` set to the authentik host and one `allow` line per LAN range. It defines `location /`, so NPM leaves out its own, and the block carries the forward target and the LAN-only rule itself.

```nginx
# Big enough for authentik's session cookies
proxy_buffers 8 16k;
proxy_buffer_size 32k;

# LAN only, for every location below
allow <lan-cidr>;
allow <trusted-cidr>;
deny all;

# DNS-over-HTTPS: no authentik check, devices can't sign in
location /dns-query {
    proxy_pass $forward_scheme://$server:$port;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_http_version 1.1;
}

location / {
    proxy_pass $forward_scheme://$server:$port;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection $http_connection;

    auth_request /outpost.goauthentik.io/auth/nginx;
    error_page 401 = @goauthentik_proxy_signin;
    auth_request_set $auth_cookie $upstream_http_set_cookie;
    add_header Set-Cookie $auth_cookie;
}

# Answers from authentik's embedded outpost. Must not itself require auth.
location /outpost.goauthentik.io {
    proxy_pass https://<authentik-ip>:9443/outpost.goauthentik.io;
    proxy_ssl_verify off; # authentik's own self-signed cert, on the LAN
    proxy_set_header Host $host;
    proxy_set_header X-Original-URL $scheme://$http_host$request_uri;
    add_header Set-Cookie $auth_cookie;
    auth_request_set $auth_cookie $upstream_http_set_cookie;
    proxy_pass_request_body off;
    proxy_set_header Content-Length "";
}

location @goauthentik_proxy_signin {
    internal;
    add_header Set-Cookie $auth_cookie;
    return 302 /outpost.goauthentik.io/start?rd=$scheme://$http_host$request_uri;
}
```

### Getting back in if authentik breaks

Open AdGuard directly on orin's IP and HTTPS port (the browser will warn that the certificate name doesn't match), sign in with AdGuard's own account, or clear the **Advanced** field on `adguard.lan.<domain>` in NPM.
