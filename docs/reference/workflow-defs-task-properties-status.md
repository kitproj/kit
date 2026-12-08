# status Schema

```txt
https://github.com/kitproj/kit/internal/types/workflow#/$defs/Task/properties/status
```

A shell script that checks if the task is up to date. Kit runs it on the host with "sh -c", in the task's working directory and environment. If it exits with 0, the task is skipped. If targets are also set, the task is skipped only if the targets are also up to date.

| Abstract            | Extensible | Status         | Identifiable            | Custom Properties | Additional Properties | Access Restrictions | Defined In                                                                      |
| :------------------ | :--------- | :------------- | :---------------------- | :---------------- | :-------------------- | :------------------ | :------------------------------------------------------------------------------ |
| Can be instantiated | No         | Unknown status | Unknown identifiability | Forbidden         | Allowed               | none                | [workflow.schema.json\*](../../out/workflow.schema.json "open original schema") |

## status Type

`string` ([status](workflow-defs-task-properties-status.md))
