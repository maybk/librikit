#!/bin/sh
set -e

# Refresh desktop and icon caches on full package removal.
case "${1:-}" in
  upgrade|deconfigure|failed-upgrade|[1-9]*) exit 0 ;;
esac

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || true
fi

if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true
fi

exit 0
