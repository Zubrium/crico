#!/bin/sh
set -eu
exec python3 scripts/package.py --version "$1"
