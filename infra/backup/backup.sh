#!/usr/bin/env bash
# /usr/local/sbin/shop-backup (13.7): protirat postgres user hishebe (shop-backup.timer): base backup (wal-g, PITR),
# pg_dump → age, chobi copy, tarpor purono muche fela. Ekta dhap fail korle baki gulo tobu chole, shesh e exit 1.
#   shop-backup
#   shop-backup prune-list <koyta rakho> <cutoff> < naam    ki ki muchbe (pure; test er jonno)
set -euo pipefail

# naam e tarikh: shop-2026-11-29-0200.dump.age (daily), shop-2026-11.dump.age (monthly). Notun theke <keep> ta
# tarikh thake; baki gulor modhe shudhu cutoff er age tarikh muche, karon bucket lock er bhetore muchha jay na.
# Ochena naam kokhono na.
prune_list() {
  awk -v keep="$1" -v cut="$2" '
    /^shop-[0-9][0-9][0-9][0-9]-[0-9][0-9](-[0-9][0-9]-[0-9][0-9][0-9][0-9])?\.dump\.age$/ {
      key = substr($0, 6, length(cut)); n++; name[n] = $0; date[n] = key; seen[key] = 1
    }
    END {
      for (i = 1; i <= n; i++) {
        newer = 0
        for (d in seen) if (d > date[i]) newer++
        if (newer >= keep && date[i] < cut) print name[i]
      }
    }'
}
if [ "${1:-}" = prune-list ]; then
  prune_list "$2" "$3"
  exit
fi

set -a
# shellcheck disable=SC1090
. "${BACKUP_ENV:-/etc/shop/backup.env}"
set +a
tmp= succeeded=0
# je kono fail (config bhul, dhap fail, kill) e webhook (13.7 item 7). URL secret, tai argument e na (ps), stdin e.
# $? er upor bhorosha na: bash 3.2 te `:?` fail e trap er por exit 0 hoy.
finish() {
  [ -z "$tmp" ] || rm -rf "$tmp"
  [ $succeeded = 0 ] || return 0
  if [ -n "${ALERT_WEBHOOK_URL:-}" ]; then
    printf 'url = "%s"\n' "$ALERT_WEBHOOK_URL" |
      curl -K - -fsS -m 10 -o /dev/null -H 'Content-Type: application/json' \
        -d "{\"text\": \"[$(hostname)] backup fail: journalctl -u shop-backup\"}" || echo "backup: alert pathano jay ni" >&2
  fi
  exit 1
}
trap finish EXIT
: "${AGE_RECIPIENT:?backup.env e AGE_RECIPIENT nai}" "${DUMP_DEST:?backup.env e DUMP_DEST nai}"
walg=${SHOP_WALG:-/usr/local/sbin/shop-wal-g}
fail=0
err() { echo "backup: FAIL: $*" >&2; fail=1; }
tmp=$(mktemp -d)

pgdata=$(psql -XtAc 'SHOW data_directory')
base=0
"$walg" backup-push "$pgdata" && base=1 || err "base backup"

stamp=$(TZ=Asia/Dhaka date +%Y-%m-%d-%H%M)
dump=0
# age file e likhe tarpor upload: majhpothe fail kora dump kata obostha te bucket e jay na
if pg_dump -Fc shop | age -r "$AGE_RECIPIENT" >"$tmp/dump.age" &&
  rclone copyto "$tmp/dump.age" "$DUMP_DEST/daily/shop-$stamp.dump.age" &&
  rclone copyto --ignore-existing "$tmp/dump.age" "$DUMP_DEST/monthly/shop-${stamp:0:7}.dump.age"; then
  dump=1
else
  err "dump"
fi

# shudhu jog hoy: source theke muche gele ba bodlale backup er copy thake
if [ -n "${IMAGES_SOURCE:-}" ]; then
  rclone copy --ignore-existing "$IMAGES_SOURCE" "${IMAGES_DEST:?IMAGES_SOURCE dile IMAGES_DEST o}" || err "chobi copy"
fi

# notun backup na hole purono muchbo na. Lock 35 din: dump 36, wal-g 37 diner age (13.7 item 2).
if [ $dump = 1 ]; then
  cut=$(TZ=Asia/Dhaka date -d '36 days ago' +%F)
  for set_ in "daily 30 $cut" "monthly 12 ${cut:0:7}"; do
    read -r dir keep c <<<"$set_"
    if names=$(rclone lsf --files-only "$DUMP_DEST/$dir"); then
      while read -r f; do
        [ -z "$f" ] || rclone deletefile "$DUMP_DEST/$dir/$f" || err "muchha: $dir/$f"
      done < <(prune_list "$keep" "$c" <<<"$names")
    else
      err "list: $dir"
    fi
  done
fi
if [ $base = 1 ]; then
  before=$(date -u -d '37 days ago' +%Y-%m-%dT%H:%M:%SZ)
  "$walg" delete before FIND_FULL "$before" --confirm || err "wal-g delete"
fi

[ $fail = 0 ] && succeeded=1 && echo "backup: ok ($stamp)"
exit $fail
