## Create a master key

You need one key to encrypt and decrypt. Create it once and keep it safe:

```sh
ws-cli secrets new-key --output ~/.ws/master.key
```

The file is readable only by you. A value encrypted under a lost key cannot be recovered.

## Encrypt a value

Pass `-` to read the value from stdin, which keeps it out of your shell history:

```sh
ws-cli secrets encrypt - --master ~/.ws/master.key < token.txt
```

Write the result to a file with `--output`:

```sh
ws-cli secrets encrypt - --master ~/.ws/master.key --output token.enc < token.txt
```

## Where the key comes from

The first of these wins:

1. `--master`, a path to a key file or the key itself
2. `WS_SECRETS_MASTER_KEY`, the key or `file:<path>`
3. The file `/run/secrets/workspace/secrets/master_key`

Check the path you pass to `--master`. When no file exists there, the path itself becomes the key.

## Use it in a seed

Store the encrypted value in the `secrets:` map of `.seed.yaml`. Read `ws-cli seed apply --help` to put it in a file.

## Read it back

```sh
ws-cli secrets decrypt - --master ~/.ws/master.key --raw < token.enc
```
