# Munshiji

A local-first personal finance app: once a month you type each account's balance, and Munshiji
works out where the money went. Your data stays in one SQLite file on your own machine.

## Run it

Download the archive for your system from the Releases page, unpack it and start the binary:

```
./munshiji serve
```

It opens your browser at http://127.0.0.1:7070. The first visit asks you to set up the household.
Data lives in your user config folder (`~/Library/Application Support/munshiji` on macOS); set
`MUNSHIJI_DATA_DIR` to put it elsewhere and `MUNSHIJI_ADDR` to change the address.

Other commands: `munshiji version`, `munshiji reset-password <login>`.

Binaries are not code-signed yet, so macOS (Gatekeeper) and Windows (SmartScreen) will warn on
the first run. Check the download against `checksums.txt` from the same release.

## Docker

```
make up      # http://127.0.0.1:7070, data in a named volume
make down
```

## Develop

```
make test        # go test + go vet
make cross       # all five release targets, CGO_ENABLED=0
make release-local VERSION=v0.1.0-rc1   # the release archives and checksums, into dist/
```
