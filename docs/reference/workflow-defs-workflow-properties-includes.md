# includes Schema

```txt
https://github.com/kitproj/kit/internal/types/workflow#/$defs/Workflow/properties/includes
```



| Abstract            | Extensible | Status         | Identifiable            | Custom Properties | Additional Properties | Access Restrictions | Defined In                                                                      |
| :------------------ | :--------- | :------------- | :---------------------- | :---------------- | :-------------------- | :------------------ | :------------------------------------------------------------------------------ |
| Can be instantiated | No         | Unknown status | Unknown identifiability | Forbidden         | Allowed               | none                | [workflow.schema.json\*](../../out/workflow.schema.json "open original schema") |

## includes Type

`object` ([includes](workflow-defs-workflow-properties-includes.md))

# includes Properties

| Property | Type   | Required | Nullable       | Defined by                                                                                                                                                    |
| :------- | :----- | :------- | :------------- | :------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `.*`     | Merged | Optional | cannot be null | [Untitled schema](workflow-defs-include.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Workflow/properties/includes/patternProperties/.*") |

## Pattern: `.*`

Include is another workflow file to include.

`.*`

* is optional

* Type: merged type ([Include](workflow-defs-include.md))

* cannot be null

* defined in: [Untitled schema](workflow-defs-include.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Workflow/properties/includes/patternProperties/.*")

### .\* Type

merged type ([Include](workflow-defs-include.md))

one (and only one) of

* [Untitled string in Include](workflow-defs-include-oneof-0.md "check type definition")

* [Untitled object in Include](workflow-defs-include-oneof-1.md "check type definition")
