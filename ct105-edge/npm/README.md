# Nginx Proxy Manager

The lab's reverse proxy on CT 105 (`edge`), an unprivileged Proxmox LXC running Docker. It holds the wildcard `*.lan.<domain>` certificate and fronts every web app, on the LAN and (through the Cloudflare tunnel) from outside.

The admin UI is published only on `127.0.0.1:8050` inside the CT. On the LAN you open it through its own proxy host, `npm.lan.<domain>`, which is limited to the LAN and sits behind authentik.

## Admin page behind authentik (forward auth)

NPM has no built-in single sign-on, so the proxy host for the admin page asks authentik first, using nginx `auth_request` and authentik's embedded outpost. The flow:

1. The browser opens `https://npm.lan.<domain>`.
2. nginx asks authentik (`/outpost.goauthentik.io/auth/nginx`) whether this browser has a session allowed to open the `npm-admin` app.
3. No session: nginx redirects to the authentik login (password plus passkey or TOTP). Allowed: nginx serves the NPM admin page.
4. NPM's own login form still appears after that. It is a second gate, and the way back in if authentik is down.

The authentik side (proxy provider in `forward_single` mode, the `npm-admin` app open to authentik admins only, and the embedded outpost) lives in `ct102-ai/authentik/blueprints/homelab.yaml`.

### NPM proxy host settings

Edit the `npm.lan.<domain>` proxy host:

- **Details**: keep the forward target to the admin port, the `LAN only` access list, and turn on **Websockets Support**.
- **Advanced**: paste the block below, with `<authentik-ip>` set to the authentik host and `<lan-cidr>` to the LAN range. Because it defines `location /`, NPM leaves out its own `location /`, so the block carries the forward target and the LAN-only rule itself.

```nginx
# Big enough for authentik's session cookies
proxy_buffers 8 16k;
proxy_buffer_size 32k;

# LAN only, for every location below (NPM's access list sits inside the location this replaces)
allow <lan-cidr>;
deny all;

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

Use the authentik host's IP, not a name: nginx resolves names once at startup, and a name it can't resolve stops every proxy host from loading.

### Getting back in if authentik breaks

The admin port never leaves the CT, so an SSH tunnel always reaches NPM directly, without authentik:

```sh
ssh -L 8050:127.0.0.1:8050 root@<edge-ip>
# then open http://localhost:8050 and sign in with the NPM account
```

From there, clear the **Advanced** field on `npm.lan.<domain>` to drop the authentik check.

### API port for the NPM MCP server

NPM's API runs on the same container port as the admin UI (8000). Besides the loopback-only `8050` mapping above, the compose file
maps host port `8051` to it on the address in `NPM_API_BIND` so the MCP server on CT 102 (`../../ct102-ai/mcp`) can log in with its own
View-only NPM user. Only CT 102 should reach it, so add these two lines to the CT's Proxmox firewall file, in this order (accept first):

```
IN ACCEPT -source <ct102-ip> -p tcp -dport 8051 -log nolog # CT 102 npm-mcp -> NPM API
IN DROP -p tcp -dport 8051 -log nolog # NPM API: CT 102 only
```

Recreating the `npm` container to add the mapping drops all proxying for about ten seconds. Do it before you need it, not mid-change.
