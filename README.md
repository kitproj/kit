# Kit - Unified Workflow Engine for Software Development

<img src="docs/images/logo.png" alt="Kit mascot: a blue raccoon at a laptop" width="128" align="right">

[![CodeQL](https://github.com/kitproj/kit/actions/workflows/codeql-analysis.yml/badge.svg)](https://github.com/kitproj/kit/actions/workflows/codeql-analysis.yml)
[![Go](https://github.com/kitproj/kit/actions/workflows/go.yml/badge.svg)](https://github.com/kitproj/kit/actions/workflows/go.yml)

## What is Kit?

Kit is a powerful workflow engine that simplifies complex software development environments by combining multiple tools into a single binary:

- **Task execution** (like Makefile or Taskfile)
- **Service orchestration** (like Foreman)
- **Container management** (like Docker Compose)
- **Kubernetes resource management** (like Tilt, Skaffold)
- **Local development focus** (like Garden)

With Kit, you can define and manage complex workflows in a single `tasks.yaml` file, making it ideal for projects that require running multiple components simultaneously.

![Kit UI Screenshot](img.png)

## Key Features

- **Single binary** - Easy to install and use
- **Dependency management** - Define task dependencies in a DAG
- **Multiple task types** - Run commands, containers, Kubernetes resources
- **Auto-restart** - Automatically restart services on failure
- **File watching** - Re-run tasks when files change
- **Skip up-to-date tasks** - Skip a task when its `status` script exits with 0
- **Lifecycle hooks** - Run a task on success, on failure, or on exit to clean up
- **Includes** - Get tasks from other workflow files, each in its own namespace
- **Port forwarding** - Forward ports from services to host
- **Web UI** - Visualize your workflow and monitor task status

## Quick Start

### Installation

Download the standalone binary from the [releases page](https://github.com/kitproj/kit/releases/latest):

```bash
# For Linux (amd64)
sudo curl --fail --location --output /usr/local/bin/kit https://github.com/kitproj/kit/releases/download/v1.1.0/kit_v1.1.0_linux_amd64
sudo chmod +x /usr/local/bin/kit

# For Linux (arm64)
sudo curl --fail --location --output /usr/local/bin/kit https://github.com/kitproj/kit/releases/download/v1.1.0/kit_v1.1.0_linux_arm64
sudo chmod +x /usr/local/bin/kit

# For MacOS (Intel)
sudo curl --fail --location --output /usr/local/bin/kit https://github.com/kitproj/kit/releases/download/v1.1.0/kit_v1.1.0_darwin_amd64
sudo chmod +x /usr/local/bin/kit

# For MacOS (Apple Silicon)
sudo curl --fail --location --output /usr/local/bin/kit https://github.com/kitproj/kit/releases/download/v1.1.0/kit_v1.1.0_darwin_arm64
sudo chmod +x /usr/local/bin/kit

# For Go users
go install github.com/kitproj/kit@v1.1.0
```

### Basic Usage

1. Create a `tasks.yaml` file in your project:

```yaml
tasks:
  build:
    command: go build .
    watch: .  # Auto-rebuild when files change
  run:
    dependencies: [build]
    command: ./myapp
    ports: [8080]  # Define as a service that listens on port 8080
```

2. Start your workflow:

```bash
kit run  # Run the 'run' task and its dependencies
```

To run a task when you give no task name, add `default: true` to one task. Then `kit` runs that task. Only one task can have `default: true`. If you give no task name and no task has `default: true`, kit stops with an error.

## Core Concepts

### Jobs vs Services

- **Jobs**: Run once and exit (default)
- **Services**: Run indefinitely and listen on ports

```yaml
# Job example
build:
  command: go build .

# Service example
api:
  command: ./api-server
  ports: [8080]
```

Services automatically restart on failure. Configure restart behavior with `restartPolicy` (Always, Never, OnFailure).

### Task Types

#### Host Tasks

Run commands on your local machine:

```yaml
build:
  command: go build .
```

#### Shell Tasks

Run shell scripts:

```yaml
setup:
  sh: |
    set -eux
    echo "Setting up environment..."
    mkdir -p ./data
```

#### Container Tasks

Run Docker containers:

```yaml
database:
  image: postgres:14
  ports: [5432:5432]
  env:
    - POSTGRES_PASSWORD=password
```

Kit can also build and run containers from a Dockerfile:

```yaml
api:
  image: ./src/api  # Directory with Dockerfile
  ports: [8080]
```

#### Kubernetes Tasks

Deploy and manage Kubernetes resources:

```yaml
deploy:
  namespace: default
  manifests:
    - k8s/
    - service.yaml
  ports: [80:8080]  # Forward cluster port 80 to local port 8080
```

### Advanced Features

#### Task Dependencies

```yaml
test:
  dependencies: [build, database]
  command: go test ./...
```

#### Environment Variables

```yaml
server:
  command: ./server
  env:
    - PORT=8080
    - DEBUG=true
  envfile: .env  # Load from file
```

#### File Watching

```yaml
build:
  command: go build .
  watch: src/  # Rebuild when files in src/ change
```

#### Skip Tasks That Are Up to Date

Use `targets` to skip a task when its output files are newer than its `watch` files.

Use `status` to skip a task when a shell script exits with 0. Kit runs the script on the host with `sh -c`, in the task's working directory and environment. Kit runs it each time the task is queued (for example after a `watch` change). If `targets` is also set, kit skips the task only if the targets are also up to date. The output of the script goes to the task output.

```yaml
generate:
  sh: protoc --go_out=. api.proto
  status: test -f api.pb.go && grep -q v2 api.pb.go
database:
  image: postgres:14
  ports: [5432:5432]
  status: nc -z localhost 5432  # skip if a database is already up
```

A skipped task does not block its dependants, and kit does not restart it.

#### Task Grouping

Organize tasks visually in the UI:

```yaml
tasks:
  api:
    command: ./api
    ports: [8080]
    group: backend
  db:
    image: postgres
    ports: [5432]
    group: backend
  ui:
    command: npm start
    ports: [3000]
    group: frontend
```

#### Lifecycle Hooks and Clean-up

A hook is the name of a task that kit runs when a task, or the workflow, ends:

- `onSuccess` runs when the run succeeds.
- `onFailure` runs when the run fails.
- `onExit` runs when the run ends, whatever the result: it succeeded, it failed, or kit stopped it (Ctrl-C, SIGTERM, kit exits, or a restart). It runs after `onSuccess` or `onFailure`. Use it to clean up, as you use `defer` in Taskfile.

```yaml
tasks:
  db:
    image: postgres
    ports: [5432]
    lifecycle:
      onExit: db-down       # also runs when you press Ctrl-C
  db-down:
    sh: docker volume rm -f db-data
  test:
    command: go test ./...
    dependencies: [db]
    lifecycle:
      onFailure: notify
      onExit: tidy
  notify:
    sh: echo "$KIT_TASK failed with exit code $KIT_EXIT_CODE"
  tidy:
    sh: rm -rf tmp/
  report:
    sh: echo "kit ended: $KIT_PHASE"
lifecycle:                  # hooks of the workflow
  onExit: report            # runs once, when kit exits
```

A hook gets these environment variables:

| Name | Value |
|---|---|
| `KIT_TASK` | The name of the task that ended. Empty for a hook of the workflow. |
| `KIT_PHASE` | `succeeded`, `failed` or `cancelled`. |
| `KIT_EXIT_CODE` | `0` if the run succeeded, or the exit code of a host process that failed. Empty if kit does not know it (for example, a container, or a run that kit stopped). |

Rules:

- A task hook runs once for each run of the task. If the task restarts, the next run starts only after the hooks of the last run end.
- The hooks of the workflow run once, after all task hooks. `onSuccess` runs if the requested tasks completed and no task failed, `onFailure` runs if a task failed, and `onExit` runs last, always.
- A Ctrl-C stops the hooks that run at that time. The hooks that start after it (for example, `onExit` of a run that the Ctrl-C stopped) run to the end, unless you press Ctrl-C again. kit waits for the hooks before it exits.
- If a hook fails, kit logs the error. The result of the task and the exit code of kit do not change.

#### Including Other Workflow Files

Use `includes` to get tasks from other workflow files. The key is the namespace. Kit adds the prefix `<namespace>:` to each included task name.

```yaml
includes:
  db: ./db/tasks.yaml          # a file
  api: ./api                   # a directory: kit uses ./api/tasks.yaml
  tools:
    file: ../shared/tools.yaml
    dir: .                     # working directory of the included tasks
    optional: true             # no error if the file does not exist
tasks:
  up:
    dependencies: [db:migrate, api:run]
```

```yaml
# db/tasks.yaml
tasks:
  postgres:
    image: postgres:16
    ports: [5432]
  migrate:
    dependencies: [postgres, ":build"]  # db:postgres, and build in the root file
    command: ./migrate.sh               # runs in ./db
```

- Paths in `includes` are relative to the file that has the `includes` field.
- Included host and Kubernetes tasks run in the directory of the included file. Set `dir` to change this. (Taskfile runs them in the root directory.) Kit does not change `workingDir` of container tasks, because it is a path in the container.
- In an included file, the names in `dependencies` and `lifecycle` (`onSuccess`, `onFailure` and `onExit`) refer to tasks in the same file. Start a name with `:` to refer to a task in the root file.
- The `env` and `envfile` of an included file apply only to its tasks. Its `volumes` and `semaphores` are merged by name. Kit ignores its `port`, `terminationGracePeriodSeconds`, `lifecycle` and `default` tasks.
- An included task without a `group` gets the namespace as its group.
- Included files can include other files (`a:b:task`). Kit stops with an error if it finds a cycle or two tasks with the same name.
- Run an included task with `kit db:migrate`. `kit -w` does not write the included tasks into the root file.

## Documentation

- [Examples](docs/examples) - Practical examples (MySQL, Kafka, etc.)
- [Reference](docs/reference) - Detailed configuration options

## Contributing

Contributions are welcome! Please see our [contributing guidelines](CONTRIBUTING.md) for more information.

## License

[MIT License](LICENSE)
