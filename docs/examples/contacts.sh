#!/bin/sh
# Your own contact list instead of Hunter.
exec go run ./cmd/grease -contacts docs/examples/contacts.csv \
  -jd "$(cat docs/examples/posting.txt)" \
  -resume docs/examples/resume.txt \
  -name "Jane Doe" \
  -from jane@example.com
