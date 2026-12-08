---
name: macos-tmpdir-main-tests
description: On macOS, 4 main_test.go tests fail unless TMPDIR is a real path
metadata:
  type: project
---

On macOS, `TestRunStartupPrintsDefaultConfig`, `TestRunStartupPrintsExplicitConfig`, `TestRunConfigParseErrorIsActionable` and `TestRunWorkflowFailureIsActionable` fail because `/var` is a link to `/private/var`, so the printed config path does not match.

**Why:** it is not a regression; CI (Linux) passes. Found in #64 (PR #145).

**How to apply:** run `TMPDIR=/private/tmp/<dir> go test .` before you decide a change broke these tests.
