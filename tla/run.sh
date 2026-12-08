#!/bin/sh
# Run TLC on each config given (default: all).
# If TLA2TOOLS names the tla2tools.jar and java is on the PATH (as in CI),
# run TLC directly. Otherwise run it in a Java container, with the jar in
# ~/.cache/tla-tools (see README.md).
cd "$(dirname "$0")" || exit 1
for c in ${@:-DoubleRun StallHang NoUIHang Fixed}; do
  echo "=== $c"
  if [ -n "$TLA2TOOLS" ] && command -v java >/dev/null; then
    states=$(mktemp -d)
    java -XX:+UseParallelGC -cp "$TLA2TOOLS" tlc2.TLC -workers auto \
      -metadir "$states" -noGenerateSpecTE -config "$c.cfg" KitScheduler.tla
    rm -rf "$states"
  else
    docker run --rm -v "$PWD":/spec:ro -v "$HOME/.cache/tla-tools":/tools:ro -w /tmp \
      eclipse-temurin:21-jre java -XX:+UseParallelGC -cp /tools/tla2tools.jar \
      tlc2.TLC -workers auto -metadir /tmp/states -noGenerateSpecTE \
      -config "/spec/$c.cfg" /spec/KitScheduler.tla
  fi
done
