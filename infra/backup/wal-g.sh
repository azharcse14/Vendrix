#!/usr/bin/env bash
# /usr/local/sbin/shop-wal-g (13.7): backup.env soho wal-g. Postgres er archive_command ar restore_command,
# shop-backup ar shop-restore shobai eta diye chalay.
set -euo pipefail
set -a
# shellcheck disable=SC1090
. "${BACKUP_ENV:-/etc/shop/backup.env}"
set +a
# key na thakle wal-g encrypt chhara-i pathiye dey
[ -n "${WALG_LIBSODIUM_KEY:-}" ] || { echo "shop-wal-g: WALG_LIBSODIUM_KEY nai; encrypt chhara kichu pathabo na" >&2; exit 1; }
# bucket lock (13.7 item 1): ekoi WAL abar pathale overwrite er cheshta archiving atke dey
export WALG_PREVENT_WAL_OVERWRITE=true PGHOST=/var/run/postgresql
exec /usr/local/bin/wal-g "$@"
