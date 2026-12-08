#!/bin/sh
# Run TLC on each config given (default: all) in a Java container.
# Needs tla2tools.jar in ~/.cache/tla-tools (see README.md).
cd "$(dirname "$0")"
for c in ${@:-DoubleRun StallHang NoUIHang Fixed}; do
  echo "=== $c"
  docker run --rm -v "$PWD":/spec:ro -v "$HOME/.cache/tla-tools":/tools:ro -w /tmp \
    eclipse-temurin:21-jre java -XX:+UseParallelGC -cp /tools/tla2tools.jar \
    tlc2.TLC -workers auto -metadir /tmp/states -noGenerateSpecTE \
    -config "/spec/$c.cfg" /spec/KitScheduler.tla
done
