#!/bin/bash

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export ROOT_DIR

# --- Script must be sourced ---
if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
  echo "❌ This script must be sourced, not executed."
  echo "   Usage: source ${BASH_SOURCE[0]}  or  . ${BASH_SOURCE[0]}"
  (return 0 2>/dev/null) && return 1 || exit 1
fi

# --- Script paths ---
SCRIPT_PATHS=(
  "$ROOT_DIR/scripts"
)

echo "Added to PATH:"
for p in "${SCRIPT_PATHS[@]}"; do
  case ":$PATH:" in
    *":$p:"*) ;;
    *) PATH="$PATH:$p" ;;
  esac
  if [[ -d "$p" ]]; then
    echo "  ✓ $p"
  else
    echo "  • $p (optional, gitignored)"
  fi
done
export PATH

list_scripts() {
  echo ""
  echo "Available executable scripts:"
  echo ""
  for p in "${SCRIPT_PATHS[@]}"; do
    [[ -d "$p" ]] || continue
    echo "$p/:"
    find "$p" -maxdepth 1 -type f -perm -111 \
      -exec basename {} \; | sort
    echo ""
  done
}

list_scripts

