#!/bin/sh
# Made-up contacts, so no Hunter account is needed.
exec go run ./cmd/grease -mock \
  -domain example.com \
  -jd "$(cat docs/examples/posting.txt)" \
  -resume docs/examples/resume.txt \
  -name "Jane Doe" \
  -from jane@example.com
