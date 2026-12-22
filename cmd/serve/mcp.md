## Serve one agent

The agent starts its own server and talks to it on stdin and stdout. It opens no port and needs no token:

```sh
claude mcp add --scope user ws -- ws-cli serve mcp --stdio
```

Any MCP client that can start a command works the same way.

## Serve every agent

Set `WS_AI_MCP_ENABLE=true`, and the workspace starts one shared server at boot. To run one yourself, start it with a token:

```sh
ws-cli serve mcp --token=file:/run/workspace/mcp-token
```

Point each agent at `http://127.0.0.1:7180/`, with the token as a bearer header. Write `127.0.0.1`, because `localhost` can resolve to an address the server does not listen on.

## Choose the tools

Each tool runs one command and is named after it. `ws-cli port list` is the tool `port_list`.

- Agents get the tools that only read.
- Set `WS_AI_MCP_ALLOW_WRITE=true` to add the ones that act on the workspace.
- Set `WS_AI_MCP_TOOLS` to keep only some groups or tools, such as `editor port_list`.

Most tools that read take a `json` argument and then answer with JSON. No tool returns the value of a secret.
