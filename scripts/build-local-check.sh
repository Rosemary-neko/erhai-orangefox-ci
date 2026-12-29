#!/usr/bin/env bash
# Local sanity checks before pushing to GitHub.
set -euo pipefail
cd "$(dirname "$0")/.."

echo "== XML check"
python3 - <<'PY'
import glob, xml.etree.ElementTree as ET, sys
bad = 0
for f in glob.glob('theme/**/*.xml', recursive=True):
    try:
        ET.parse(f)
    except Exception as e:
        print('BAD', f, e)
        bad += 1
print('checked', len(glob.glob('theme/**/*.xml', recursive=True)), 'files, bad=', bad)
sys.exit(1 if bad else 0)
PY

echo "== Go vet/build"
(cd tools/erhai-ota && go vet ./... && go build -o /tmp/erhai-ota-check .)
echo "OK"
