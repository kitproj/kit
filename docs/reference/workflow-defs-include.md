# Include Schema

```txt
https://github.com/kitproj/kit/internal/types/workflow#/$defs/Include
```

Include is another workflow file to include. Its tasks get the prefix `<namespace>:`.

The value is a path (short form) or an object (long form):

```yaml
includes:
  db: ./db/tasks.yaml
  tools:
    file: ../shared/tools.yaml
    dir: .
    optional: true
```

## Include Type

`string` or `object` ([Include](workflow-defs-include.md))

# Include Properties

| Property              | Type      | Required | Nullable       |
| :-------------------- | :-------- | :------- | :------------- |
| [file](#file)         | `string`  | Required | cannot be null |
| [dir](#dir)           | `string`  | Optional | cannot be null |
| [optional](#optional) | `boolean` | Optional | cannot be null |

## file

The path to the workflow file, or to a directory that contains `tasks.yaml`. Relative to the directory of the file that includes it.

## dir

The working directory for the included host and Kubernetes tasks. Relative to the directory of the file that includes it. Defaults to the directory of the included file. Kit does not change the working directory of container tasks.

## optional

If `true`, a missing file is not an error.

# Semantics

* Kit adds the prefix `<namespace>:` to each included task name, and to the names in `dependencies`, `lifecycle.onSuccess` and `lifecycle.onFailure`.
* A name that starts with `:` refers to a task in the root file.
* A namespace must not contain `:`. A task name in an included file must not start with `:`.
* Included files can include other files. The prefixes join: `a:b:task`.
* Kit stops with an error if it finds an include cycle, or two tasks with the same full name.
* The `env` and `envfile` of an included file apply only to its tasks. The task's own values win.
* The `volumes` and `semaphores` of an included file are merged by name. The same name with a different value is an error.
* Kit ignores the `port`, `terminationGracePeriodSeconds` and `lifecycle` of an included file, and `default: true` on its tasks.
* An included task without a `group` gets the namespace as its group.
* Docker and Kubernetes names do not allow `:`, so kit uses `.` in its place there. Example: the container of `db:postgres` is `db.postgres`.
