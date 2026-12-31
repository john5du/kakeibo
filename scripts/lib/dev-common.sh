#!/usr/bin/env bash
# Shared CLI and process helpers for dev-up, dev-down and dev-restart.

dev_name="${0##*/}"
dev_name="${dev_name%.sh}"

log_step() {
  printf '[%s] %s\n' "$dev_name" "$1"
}

die() {
  log_step "$1" >&2
  exit 1
}

is_integer() {
  [[ "${1:-}" =~ ^[0-9]+$ ]]
}

extract_port_from_addr() {
  local addr="${1:-}"
  local fallback="$2"
  local port="${addr##*:}"
  if [ -n "$addr" ] && is_integer "$port"; then
    printf '%s\n' "$port"
  else
    printf '%s\n' "$fallback"
  fi
}

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    die "Required command not found: $1"
  fi
}

get_listener_pid() {
  lsof -nP -tiTCP:"$1" -sTCP:LISTEN 2>/dev/null | head -n 1 | tr -d '[:space:]' || true
}

open_browser_url() {
  local url="$1"
  if command -v open >/dev/null 2>&1; then
    open "$url" >/dev/null 2>&1
    return $?
  fi
  if command -v wslview >/dev/null 2>&1; then
    wslview "$url" >/dev/null 2>&1
    return $?
  fi
  if command -v xdg-open >/dev/null 2>&1; then
    nohup xdg-open "$url" >/dev/null 2>&1 </dev/null &
    disown $! 2>/dev/null || true
    return 0
  fi
  return 1
}

# The calling scripts read option_enabled, no_open, and wait_timeout_sec after parsing.
# shellcheck disable=SC2034
parse_dev_args() {
  local option="$1"
  local usage="Usage: ./scripts/$dev_name.sh [$option] [--wait-timeout-sec N]"
  if [ "$option" = "--skip-install" ]; then
    usage="Usage: ./scripts/$dev_name.sh [$option] [--no-open] [--wait-timeout-sec N]"
  fi
  wait_timeout_sec="$2"
  option_enabled=false
  no_open=false
  shift 2

  while [ "$#" -gt 0 ]; do
    case "$1" in
      "$option")
        option_enabled=true
        shift
        ;;
      --no-open)
        if [ "$option" != "--skip-install" ]; then
          echo "$usage"
          die "Unknown argument: $1"
        fi
        no_open=true
        shift
        ;;
      --wait-timeout-sec)
        if [ "$#" -lt 2 ]; then
          echo "$usage"
          die "Missing value for --wait-timeout-sec"
        fi
        if ! is_integer "$2"; then
          echo "$usage"
          die "Invalid wait timeout: $2"
        fi
        wait_timeout_sec="$2"
        shift 2
        ;;
      -h|--help)
        echo "$usage"
        exit 0
        ;;
      *)
        echo "$usage"
        die "Unknown argument: $1"
        ;;
    esac
  done
}
