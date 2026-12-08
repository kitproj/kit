# Untitled object in Include Schema

```txt
https://github.com/kitproj/kit/internal/types/workflow#/$defs/Include/oneOf/1
```



| Abstract            | Extensible | Status         | Identifiable | Custom Properties | Additional Properties | Access Restrictions | Defined In                                                                      |
| :------------------ | :--------- | :------------- | :----------- | :---------------- | :-------------------- | :------------------ | :------------------------------------------------------------------------------ |
| Can be instantiated | No         | Unknown status | No           | Forbidden         | Forbidden             | none                | [workflow.schema.json\*](../../out/workflow.schema.json "open original schema") |

## 1 Type

`object` ([Details](workflow-defs-include-oneof-1.md))

# 1 Properties

| Property              | Type      | Required | Nullable       | Defined by                                                                                                                                                                  |
| :-------------------- | :-------- | :------- | :------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [file](#file)         | `string`  | Required | cannot be null | [Untitled schema](workflow-defs-include-oneof-1-properties-file.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Include/oneOf/1/properties/file")         |
| [dir](#dir)           | `string`  | Optional | cannot be null | [Untitled schema](workflow-defs-include-oneof-1-properties-dir.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Include/oneOf/1/properties/dir")           |
| [optional](#optional) | `boolean` | Optional | cannot be null | [Untitled schema](workflow-defs-include-oneof-1-properties-optional.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Include/oneOf/1/properties/optional") |

## file

The path to the workflow file, or to a directory that contains tasks.yaml. Relative to the directory of the file that includes it.

`file`

* is required

* Type: `string` ([file](workflow-defs-include-oneof-1-properties-file.md))

* cannot be null

* defined in: [Untitled schema](workflow-defs-include-oneof-1-properties-file.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Include/oneOf/1/properties/file")

### file Type

`string` ([file](workflow-defs-include-oneof-1-properties-file.md))

## dir

The working directory for the included tasks. Relative to the directory of the file that includes it. Defaults to the directory of the included file.

`dir`

* is optional

* Type: `string` ([dir](workflow-defs-include-oneof-1-properties-dir.md))

* cannot be null

* defined in: [Untitled schema](workflow-defs-include-oneof-1-properties-dir.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Include/oneOf/1/properties/dir")

### dir Type

`string` ([dir](workflow-defs-include-oneof-1-properties-dir.md))

## optional

If true, a missing file is not an error.

`optional`

* is optional

* Type: `boolean` ([optional](workflow-defs-include-oneof-1-properties-optional.md))

* cannot be null

* defined in: [Untitled schema](workflow-defs-include-oneof-1-properties-optional.md "https://github.com/kitproj/kit/internal/types/workflow#/$defs/Include/oneOf/1/properties/optional")

### optional Type

`boolean` ([optional](workflow-defs-include-oneof-1-properties-optional.md))
