## Find a feature

List the features, then read the options of one:

```sh
ws-cli feature list
ws-cli feature show dotnet
```

## Install it

```sh
ws-cli feature install dotnet
```

Set an option with `--opt`, as often as you need:

```sh
ws-cli feature install dotnet --opt version=11.0
```

Skip the parts you do not want:

```sh
ws-cli feature install dotnet --skip-extensions --skip-completion
```

## Keep it after a recreate

A feature installs into the container, not onto a volume. List the features you always need in `WS_FEATURES_ADDITIONAL`, and every new container installs them:

```sh
WS_FEATURES_ADDITIONAL="dotnet jupyter"
```

Set the options of a feature at boot with `WS_FEATURES_<NAME>_OPTS`, separated by semicolons:

```sh
WS_FEATURES_<NAME>_OPTS="version=11.0;skip_extensions=true"
```

## Write your own

Start from the boilerplate, edit it, then install it by name:

```sh
ws-cli feature new redis > ~/.ws/features.d/redis.yaml
ws-cli feature install redis
```

Your playbook wins over a shipped feature with the same name.

## Install from a store

When no local playbook has the name, the command looks for a `ws-feature-<name>` package in the stores of `WS_FEATURES_STORES`. See what they offer:

```sh
ws-cli feature list --store
```
