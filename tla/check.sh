#!/bin/sh
# Run TLC on each config and compare the result with the expected one.
# Fixed must find no error. Each bug config must still find its bug, so
# that the model stays a valid test of the fixes.
cd "$(dirname "$0")" || exit 1
status=0
check() {
  config=$1 expected=$2
  out=$(./run.sh "$config" 2>&1)
  if printf '%s\n' "$out" | grep -qF "$expected"; then
    echo "ok   $config: $expected"
  else
    echo "FAIL $config: expected \"$expected\""
    printf '%s\n' "$out" | tail -40
    status=1
  fi
}
check DoubleRun "Invariant NoDoubleRun is violated"
check StallHang "Deadlock reached"
check NoUIHang  "Deadlock reached"
check Fixed     "Model checking completed. No error has been found."
check HookKilled "Invariant HookNotKilled is violated"
check HookNoExitOnCancel "Invariant EveryExitRan is violated"
check HooksFixed "Model checking completed. No error has been found."
check PipeHang  "Temporal property JobEnds was violated"
check PipeFixed "Model checking completed. No error has been found."
exit $status
