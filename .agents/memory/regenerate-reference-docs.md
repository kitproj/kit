---
name: regenerate-reference-docs
description: docs/reference is generated from schema/workflow.schema.json; regenerate it after each schema change
metadata:
  type: project
---

`docs/reference/` is generated. When a change adds or changes a field in `schema/workflow.schema.json`, generate the docs again in the same PR:

```sh
rm -Rf out docs/reference
go run ./hack update-schema
npx -y @adobe/jsonschema2md -d schema -f yaml -o docs/reference
```

**Why:** #116 and #143 added `lifecycle` to the schema but did not regenerate, so the reference had no Lifecycle page until 2026-12-08. `npx` runs the generator without a global `npm install -g`, which the Makefile does.

**How to apply:** after a schema change, run the steps above and commit all of `docs/reference/`. The generator also renames and deletes some pages; this is its normal output, so keep it.
