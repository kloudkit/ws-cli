## Seed a file

The path below the source is the path on disk. Put a file in `~/.ws/seed.d`, then apply it:

```sh
mkdir -p ~/.ws/seed.d/home/kloud/.ssh
cp ~/.ssh/config ~/.ws/seed.d/home/kloud/.ssh/config
ws-cli seed apply
```

Every new container applies the same source at boot. Keep `~/.ws` on a volume.

## Merge, append and add lines

Describe anything other than a plain copy in `~/.ws/seed.d/.seed.yaml`, by destination:

```yaml
version: v1

seeds:
  ~/.zshenv:
    op: lineinfile
    content: "export EDITOR=vim\n"

  ~/.config/app/settings.json:
    op: merge
    force: true
    content: '{"telemetry": false}'
```

| Operation | What it does |
| --- | --- |
| `copy` | Writes the content as it is |
| `merge` | Merges JSON, YAML or TOML into the file |
| `append`, `prepend` | Adds the content at the end or the start |
| `block` | Keeps one marked block up to date |
| `lineinfile` | Keeps one line in place |

## Add a secret

Encrypt the value, store the result under `secrets:`, and use it in a template:

```yaml
version: v1

secrets:
  TOKEN: file:/home/kloud/.ws/token.enc

seeds:
  ~/.config/app/token:
    template: true
    content: "${secrets.TOKEN}"
```

## Preview and overwrite

See what would be written, without writing it:

```sh
ws-cli seed list
```

An existing destination is kept. Overwrite one with `--force`:

```sh
ws-cli seed apply ~/.config/app/settings.json --force
```
