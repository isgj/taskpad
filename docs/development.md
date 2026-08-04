# TaskPad Development

## Requirements

- Go 1.26.5
- Node.js 24
- npm 11
- Bash
- `sudo` for optional elevated tasks
- `gofumpt` for Go formatting checks

## Run locally

Install frontend dependencies once:

```sh
npm ci --prefix web
```

Run the backend and frontend in separate terminals:

```sh
npm run backend:dev
npm run frontend:dev
```

The backend listens on `127.0.0.1:9000` by default. The Angular development server proxies API requests to the backend.

The listen address and profile directory can be changed with flags or `TASKPAD_ADDR` and `TASKPAD_DATA_DIR`:

```sh
./dist/taskpad -addr 127.0.0.1:9090 -data-dir /path/to/profiles
TASKPAD_ADDR=127.0.0.1:9090 TASKPAD_DATA_DIR=/path/to/profiles ./dist/taskpad
```

Sudo tasks can be enabled on the default loopback listener:

```sh
./dist/taskpad -allow-sudo
```

## Build

```sh
npm run build
./dist/taskpad
```

Angular writes to `internal/webui/dist/browser`, and Go embeds that directory with the `embed_frontend` build tag.

Development Go builds and `go test ./...` do not require frontend artifacts. Fonts and Material Symbols are bundled locally.

## Validate

```sh
npm run format:check
npm run vet
npm test
npm run test:embedded
npm run race
npm run build
```

## Release

`npm run build:release` creates Linux, macOS, and Windows binaries for AMD64 and ARM64 under `dist/release`, together with `checksums.txt`.
