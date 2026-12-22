## Allow public ports

A port can be public only when the workspace allows it and has a proxy domain. Set both before the container starts:

- `WS_SERVER_PROXY_ALLOW_PUBLIC=true`
- `WS_SERVER_PROXY_DOMAIN=ws.example.com`

## Share a port

Listen on `0.0.0.0`. The proxy cannot reach a server that listens only on `127.0.0.1`.

```sh
npx vite --host 0.0.0.0 --port 8000
```

Then share it from another terminal:

```sh
ws-cli port share 8000
```

The command prints the public URL, such as `https://8000.ws.example.com`. The port stays public while the command runs.

## Stop sharing

Press Ctrl+C, or end the share from any terminal:

```sh
ws-cli port unshare 8000
```

Every port is private again when the workspace restarts.

## Share with a few people

Anyone with the URL can open a public port. To ask for a token too, serve a folder with one:

```sh
ws-cli serve dir ./dist --share --token
```

The printed URL carries the token. A request without it gets `401`.
