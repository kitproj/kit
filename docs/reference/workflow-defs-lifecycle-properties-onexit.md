# onExit Schema

```txt
https://github.com/kitproj/kit/internal/types/workflow#/$defs/Lifecycle/properties/onExit
```

OnExit is the name of the task to run after the task/graph ends, whatever the result: it succeeded, failed or was cancelled (for example, by Ctrl-C).
It runs after OnSuccess or OnFailure. Use it to clean up.

| Abstract            | Extensible | Status         | Identifiable            | Custom Properties | Additional Properties | Access Restrictions | Defined In                                                                      |
| :------------------ | :--------- | :------------- | :---------------------- | :---------------- | :-------------------- | :------------------ | :------------------------------------------------------------------------------ |
| Can be instantiated | No         | Unknown status | Unknown identifiability | Forbidden         | Allowed               | none                | [workflow.schema.json\*](../../out/workflow.schema.json "open original schema") |

## onExit Type

`string` ([onExit](workflow-defs-lifecycle-properties-onexit.md))
