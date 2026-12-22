## Keys

A setting has a dotted key and a variable. The first `_` after `WS_` becomes the dot:

| Key | Variable |
| --- | --- |
| `server.port` | `WS_SERVER_PORT` |
| `auth.password` | `WS_AUTH_PASSWORD` |

## Read a setting yourself

`show` prints the value, where it comes from and what the setting does. It never prints a secret:

```sh
ws-cli config show server.port
```

`list` prints every setting. It also names the `WS_*` variables that no setting declares, which is how you find a typo.

## Read a setting in a script

`get` prints the bare value, secrets included:

```sh
port=$(ws-cli config get server.port)
```

Use `--as bool` to branch. It prints nothing:

```sh
if ws-cli config get auth.sudo_disable --as bool; then
  echo "sudo is off"
fi
```

Use `--as list` to read one item per line:

```sh
ws-cli config get apt.additional_packages --as list
```

Use `check` when the value does not matter, only that someone set it:

```sh
ws-cli config check server.port && echo "set"
```

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | The value was printed, is true or is set |
| 1 | The value is false, not set or not valid |
| 2 | The key or a flag is wrong, a bool is not valid, or the old variable is set too |
| 3 | `--validate` rejected an item |

Treat 2 as an error, not as false. `check` does not look the key up, so a mistyped key exits 1.
