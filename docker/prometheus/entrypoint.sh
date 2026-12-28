#!/bin/sh

set -e

TEMPLATE=/etc/prometheus/prometheus.yml.template
CONFIG=/etc/prometheus/prometheus.yml

cp "$TEMPLATE" "$CONFIG"
for VAR in $(grep -o 'MF_[A-Z_]*_METRICS_PORT' "$TEMPLATE" | sort -u); do
    eval "VALUE=\${$VAR:?$VAR is not set}"
    sed -i "s/\${$VAR}/$VALUE/g" "$CONFIG"
done

exec /bin/prometheus "$@"
