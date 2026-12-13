# Remote mode (phase 1)

One a2h hub owns `a2h.db`; other machines run the same `a2h` CLI against it. Agents and installed skills keep their existing commands. Phase 1 has no local cache: every remote command needs the hub. A later phase can add a read-only cache and an offline queue for append-only records without changing the command interface.

## Set up the hub

Run `a2h init` on the hub first. Start `a2h serve` there; it listens on `127.0.0.1:8765` over plain HTTP by default. It applies the usual store migrations under `a2h.db.lock`, uses the same database as local CLI and the web workbench, and shuts down gracefully on SIGTERM or Ctrl-C. `GET /healthz` returns only `{"ok":true}`. A non-loopback `--listen` requires `--allow-remote`; `--tls-cert` and `--tls-key` must be supplied together if a2h itself terminates TLS. Place loopback HTTP behind the hub's existing HTTPS reverse proxy for production.

Example systemd unit (adapt the user and paths):

```ini
[Unit]
Description=a2h remote hub
After=network.target

[Service]
Type=simple
User=a2h
Environment=A2H_HOME=/var/lib/a2h
ExecStart=/usr/local/bin/a2h serve --listen 127.0.0.1:8765
Restart=on-failure
UMask=0077

[Install]
WantedBy=multi-user.target
```

Example Caddy route inside an HTTPS site block. `handle_path` removes `/a2h` before forwarding, so the hub still receives `/remote/pair`, `/remote/rpc` and `/healthz` at its root:

```caddyfile
handle_path /a2h/* {
    reverse_proxy 127.0.0.1:8765
}
```

Equivalent nginx location inside an HTTPS server block. The trailing `/` on `proxy_pass` removes `/a2h/`:

```nginx
location /a2h/ {
    proxy_pass http://127.0.0.1:8765/;
    proxy_request_buffering off;
    proxy_read_timeout 3700s;
    client_max_body_size 32m;
}
```

## Pair and manage machines

On the hub, run `a2h remote token create --name laptop --url https://a2h.example.com/a2h` for the proxy examples above. The URL may be an HTTP(S) origin or have a path prefix; a trailing slash is removed. Credentials, query and fragment are refused. The client uses `<url>/remote/pair` and `<url>/remote/rpc`; `remote status` checks `<url>/healthz` before its authenticated status request. The proxy must strip the prefix. The command prints a one-time pairing code containing the URL, server public key and 256-bit random secret. The secret expires after 15 minutes and is stored on the hub only as a SHA-256 hash. Deliver the code privately to the intended machine. On that machine, run `a2h remote connect --pair <code>`. For a TLS-inspecting outbound proxy, add `--ca-file /path/to/proxy-ca.pem`; TLS validation remains enabled. The client makes a new key pair and writes `$A2H_HOME/remote.json` with mode 0600. Only the code creation response prints the pairing secret. `remote token list` shows names and state without secrets; `remote token revoke --name laptop` refuses that client immediately. `remote status` shows URL, server key fingerprint, client name, both versions and reachability. `a2h version` includes the remote status when paired.

`remote disconnect` deletes the local remote configuration and returns to local mode. It does not change the local database. While connected, local store data is not read or written by forwarded commands. `self-update`, `skills *`, `version`, `schema`, `help`, and `remote *` stay local. `ui` and `ui *` explain that the web page runs on the server; open the hub web workbench there.

`setup sources` runs on the hub in phase 1. Its `found_clis` therefore describes executables on the hub's `PATH`, not the client's. The agent should match `mcp_pattern` against its own tools and check locally which CLIs it can actually use before collecting candidates.

## Security design and limits

The network and reverse proxy are untrusted; the hub and its filesystem are trusted. Request and response bodies use `golang.org/x/crypto/nacl/box` (X25519, XSalsa20-Poly1305). After pairing, each body is authenticated with the sender's static key and a fresh 24-byte nonce, then encrypted again with `box.SealAnonymous`, which generates a fresh ephemeral key. The pairing request uses anonymous encryption to the server and the pairing response is authenticated by the server's static key. The client pins the server public key from the pairing code. Every RPC response includes its request ID and SHA-256 hash of the request ciphertext. The hub checks a five-minute timestamp window and atomically records each client request ID in a persistent SQLite nonce cache, so replays fail even after restart. Revocation is checked for each request. No private key, pairing secret, command body or output is logged by the remote transport. The hub's static private key is `$A2H_HOME/remote-server.key` (0600); authorization records and replay IDs are in `$A2H_HOME/remote-auth.db` (0600). Neither is included in a2h backups.

This protects body contents from a TLS-inspecting proxy. The proxy still sees the URL, timing and ciphertext sizes, and may block traffic. A stolen hub static private key could decrypt previously captured ciphertext, so rotate and re-pair after a suspected compromise. A stolen client key can act as that client until revocation. The remote transport limits request and response bodies to 32 MiB and individual uploaded files or downloaded backups to 16 MiB in phase 1. Large backups are best made directly on the hub. There is no offline operation or local cache yet.

## Command allowlist

The server accepts these exact command names. `--file`, `--text-file`, `--better-text-file` and `--avatar` inputs are read on the client and uploaded inside the encrypted body; `-` reads local stdin. `backup create` writes its resulting archive on the client (`--output` is local). `policy export` writes to client stdout, so shell redirection writes locally. Other file paths are not opened by the server on behalf of a client.

| Noun | Allowed verbs |
|---|---|
| `approval` | `approve`, `get`, `list`, `reject`, `request`, `wait` |
| `attribute` | `define`, `list`, `remove` |
| `backup` | `create` |
| `brief` | `get` |
| `contact` | `account remove`, `account set`, `add`, `delete`, `familiarity suggest`, `find`, `get`, `link`, `list`, `merge`, `reach`, `rules`, `unlink`, `update` |
| `disclosure` | `check` |
| `draft` | `check`, `judge`, `render` |
| `format` | `add`, `copy`, `list`, `preview`, `remove`, `show`, `update` |
| `group` | `account remove`, `account set`, `add`, `get`, `list`, `member add`, `member remove`, `remove`, `update` |
| `judge` | `clear`, `eval`, `show`, `test` |
| `knob` | `set` |
| `memory` | `add`, `confirm`, `dismiss`, `done`, `list`, `propose`, `remove`, `update` |
| `memory kind` | `add`, `list`, `remove`, `update` |
| `message inbound-text` | show or set incoming text retention |
| `message log` | `add`, `get`, `list`, `prune` |
| `message outcome` | `list`, `set` |
| `pack` | `add`, `attach`, `detach`, `list`, `remove`, `show`, `update` |
| `platform` | `list` |
| `policy` | `apply`, `export`, `history`, `validate` |
| `review` | `configure`, `confirm`, `proposals`, `rate`, `ratings`, `set`, `show`, `stats` |
| `role` | `get`, `list` |
| `rule` | `add`, `get`, `list`, `off`, `on`, `remove`, `restore`, `scope`, `update` |
| `sensitivity` | `add`, `list`, `remove`, `update` |
| `setup` | `answer`, `apply`, `confirm`, `import`, `reset`, `review`, `schema`, `sources`, `status` |
| `style example` | `add`, `remove` |
| `style` | `show` |
| `tag` | `add`, `list`, `remove`, `update` |
| `voice` | `correct`, `list`, `remove`, `suggest`, `update` |
| top level | `digest` |

The server refuses `serve`, `remote *`, `self-update`, `init`, `backup restore`, `backup list`, `judge set`, `ui *`, `skills *`, and any command not listed above. `judge set` is local to the hub because its command provider can run a process. Use `a2h remote disconnect` to return a client to local mode.
