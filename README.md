# TaskPad

TaskPad is a local dashboard for trusted shell commands.

It keeps recurring and long-running tasks in one browser view, grouped into profiles, with controls for starting, stopping, and returning to logs. It is useful for the commands you run often but do not want to lose across several terminal windows.

## Capabilities

- Organizes tasks into separate profiles.
- Shows tasks in grid or compact view.
- Searches tasks by name, description, command, or tags.
- Stores commands, working directories, environment overrides, and optional timeouts.
- Prompts for reusable run parameters, including required and secret values.
- Runs independent tasks concurrently and shows their current state.
- Streams ANSI-colored stdout and stderr into a log drawer.
- Keeps recent runs and retained logs available across browser and server restarts.
- Supports opt-in sudo tasks when the server is started with sudo support enabled.
- Supports light, dark, and system themes.
- Stores profile configuration locally and serves the complete application from one binary.

## Quick Start

```sh
npm ci --prefix web
npm run build
./dist/taskpad
```

Open [http://127.0.0.1:9000](http://127.0.0.1:9000) in a browser.

Enable sudo tasks only when you need them:

```sh
./dist/taskpad -allow-sudo
```

You need Go 1.26.5, Node.js 24, npm 11, and Bash to build and run tasks.

## Docs

- [Using TaskPad](docs/usage.md)
- [Development](docs/development.md)

## Security

TaskPad is designed for single-user, local use and has no login screen. Anyone who can reach the server can run configured tasks, stop active runs, and read retained logs. Those commands run with the permissions of the operating-system user running TaskPad.

Keep it bound to a loopback address such as `127.0.0.1`. Do not expose it directly to a public or shared network unless it is protected by authentication, HTTPS, and network-level access controls.
