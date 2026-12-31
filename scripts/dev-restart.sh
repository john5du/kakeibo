#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/dev-common.sh
source "$script_dir/lib/dev-common.sh"
parse_dev_args --skip-install 30 "$@"
skip_install="$option_enabled"

down_script="$script_dir/dev-down.sh"
up_script="$script_dir/dev-up.sh"

if [ ! -f "$down_script" ]; then
  die "Missing script: $down_script"
fi

if [ ! -f "$up_script" ]; then
  die "Missing script: $up_script"
fi

log_step "Stopping existing services ..."
"$down_script" --kill-by-port --wait-timeout-sec "$wait_timeout_sec"

log_step "Starting services ..."
up_args=(--wait-timeout-sec "$wait_timeout_sec")
if [ "$skip_install" = "true" ]; then
  up_args=(--skip-install "${up_args[@]}")
fi
if [ "$no_open" = "true" ]; then
  up_args=(--no-open "${up_args[@]}")
fi
"$up_script" "${up_args[@]}"
