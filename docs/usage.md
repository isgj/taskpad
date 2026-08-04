# Using TaskPad

TaskPad is for commands you already trust and run often. Put them into profiles, start them from the dashboard, and return to their latest logs without keeping every task in a separate terminal.

## Start the app

```sh
npm ci --prefix web
npm run build
./dist/taskpad
```

Open [http://127.0.0.1:9000](http://127.0.0.1:9000).

## Organize tasks

Use profiles to separate different projects or kinds of work. Each task can store:

- A name and description.
- The command to run.
- Tags for filtering.
- A working directory.
- Environment variable overrides.
- Values to request each time the task starts.
- An optional timeout.
- Optional sudo execution.

The dashboard can show tasks in grid or compact view, and search helps keep larger profiles usable.

## Run and stop tasks

Starting a task runs its configured command immediately. Different tasks can run at the same time, but the same task cannot have two active runs.

The log drawer streams stdout and stderr while the task runs and preserves terminal colors. Recent runs and their retained logs remain available after browser and TaskPad restarts. TaskPad keeps a bounded history, so old runs eventually make room for newer ones.

Stopping a task asks the process group to exit, then force-stops it after a short grace period if needed.

## Request values at run time

Run parameters are useful when a command stays the same but an environment value changes, such as a deployment target or release name. Add a parameter to the task, give it an environment-variable name, and optionally mark it required or provide a default. TaskPad asks for the values before starting the command and exposes them only to that run.

Secret parameters use a password field and cannot have a stored default. Submitted parameter values are not written into the saved run record. A command can still print a value into its own log, so tasks should avoid echoing secrets.

## Sudo tasks

Sudo support is disabled by default. Start TaskPad with `-allow-sudo` when you need configured tasks to run through `sudo`:

```sh
./dist/taskpad -allow-sudo
```

Only add sudo tasks you trust. A sudo task can execute arbitrary commands with elevated privileges after successful authentication.

## Data and safety

Profiles and retained runs are stored under `~/.config/taskpad` by default. Back them up by copying that directory while TaskPad is stopped.

Commands run through `bash -lc` with the permissions of the user running TaskPad. They can read files, change data, start child processes, access the network, and print secrets into retained logs.

TaskPad does not provide authentication. Keep it on `127.0.0.1`, and treat every person who can access the app as someone who can run the configured commands on the host.
