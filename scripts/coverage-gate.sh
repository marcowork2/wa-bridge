#!/bin/sh
# Fails when the total coverage of a Go profile is below the minimum.
set -eu
profile=$1
minimum=$2
total=$(go tool cover -func="$profile" | awk '/^total:/ { sub("%", "", $3); print $3 }')
echo "coverage: ${total}% (minimum ${minimum}%)"
awk -v total="$total" -v minimum="$minimum" 'BEGIN { exit !(total != "" && total + 0 >= minimum + 0) }'
