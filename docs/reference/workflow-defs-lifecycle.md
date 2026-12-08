# Lifecycle Schema

```txt
https://github.com/kitproj/kit/internal/types/workflow#/$defs/Lifecycle
```

Lifecycle describes actions that the system should take in response to lifecycle events.

| Abstract            | Extensible | Status         | Identifiable | Custom Properties | Additional Properties | Access Restrictions | Defined In                                                                      |
| :------------------ | :--------- | :------------- | :----------- | :---------------- | :-------------------- | :------------------ | :------------------------------------------------------------------------------ |
| Can be instantiated | No         | Unknown status | No           | Forbidden         | Forbidden             | none                | [workflow.schema.json\*](../../out/workflow.schema.json "open original schema") |

## Lifecycle Type

`object` ([Lifecycle](workflow-defs-lifecycle.md))

# Lifecycle Properties

| Property                | Type     | Required | Nullable       | Defined by                                                                                                                                                        |
| :---------------------- | :------- | :------- | :------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [onSuccess](#onsuccess) | `string` | Optional | cannot be null | [Untitled schema](workflow-defs-lifecycle-properties-onsuccess.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Lifecycle/properties/onSuccess") |
| [onFailure](#onfailure) | `string` | Optional | cannot be null | [Untitled schema](workflow-defs-lifecycle-properties-onfailure.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Lifecycle/properties/onFailure") |
| [onExit](#onexit)       | `string` | Optional | cannot be null | [Untitled schema](workflow-defs-lifecycle-properties-onexit.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Lifecycle/properties/onExit")       |

## onSuccess

OnSuccess is the name of the task to run after the task/graph succeeds.

`onSuccess`

* is optional

* Type: `string` ([onSuccess](workflow-defs-lifecycle-properties-onsuccess.md))

* cannot be null

* defined in: [Untitled schema](workflow-defs-lifecycle-properties-onsuccess.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Lifecycle/properties/onSuccess")

### onSuccess Type

`string` ([onSuccess](workflow-defs-lifecycle-properties-onsuccess.md))

## onFailure

OnFailure is the name of the task to run after the task/graph fails.

`onFailure`

* is optional

* Type: `string` ([onFailure](workflow-defs-lifecycle-properties-onfailure.md))

* cannot be null

* defined in: [Untitled schema](workflow-defs-lifecycle-properties-onfailure.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Lifecycle/properties/onFailure")

### onFailure Type

`string` ([onFailure](workflow-defs-lifecycle-properties-onfailure.md))

## onExit

OnExit is the name of the task to run after the task/graph ends, whatever the result: it succeeded, failed or was cancelled (for example, by Ctrl-C).
It runs after OnSuccess or OnFailure. Use it to clean up.

`onExit`

* is optional

* Type: `string` ([onExit](workflow-defs-lifecycle-properties-onexit.md))

* cannot be null

* defined in: [Untitled schema](workflow-defs-lifecycle-properties-onexit.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Lifecycle/properties/onExit")

### onExit Type

`string` ([onExit](workflow-defs-lifecycle-properties-onexit.md))
