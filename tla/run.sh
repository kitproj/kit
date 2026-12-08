#!/bin/sh
# Run TLC on each config given (default: all).
# If TLA2TOOLS names the tla2tools.jar and java is on the PATH (as in CI),
# run TLC directly. Otherwise run it in a Java container, with the jar in
# ~/.cache/tla-tools (see README.md).
cd "$(dirname "$0")" || exit 1
for c in ${@:-DoubleRun StallHang NoUIHang Fixed HookKilled HookNoExitOnCancel HooksFixed PipeHang PipeFixed}; do
  # The Hook* configs are for KitHooks.tla; the others for KitScheduler.tla.
  case $c in
    Hook*) spec=KitHooks ;;
    Pipe*) spec=KitProcess ;;
    *) spec=KitScheduler ;;
  esac
  echo "=== $c ($spec)"
  if [ -n "$TLA2TOOLS" ] && command -v java >/dev/null; then
    states=$(mktemp -d)
    java -XX:+UseParallelGC -cp "$TLA2TOOLS" tlc2.TLC -workers auto \
      -metadir "$states" -noGenerateSpecTE -config "$c.cfg" "$spec.tla"
    rm -rf "$states"
  else
    docker run --rm -v "$PWD":/spec:ro -v "$HOME/.cache/tla-tools":/tools:ro -w /tmp \
      eclipse-temurin:21-jre java -XX:+UseParallelGC -cp /tools/tla2tools.jar \
      tlc2.TLC -workers auto -metadir /tmp/states -noGenerateSpecTE \
      -config "/spec/$c.cfg" "/spec/$spec.tla"
  fi
done
