#!/usr/bin/env bash
# /usr/local/sbin/shop-restore (13.7 item 3): backup theke ferano, alada machine e (setup.sh chaliye), backup key er
# offline copy diye. backup.env e storage ar WALG_LIBSODIUM_KEY lagbe; dump er jonno age private key file.
#   shop-restore list
#   shop-restore pitr --replace [--time "2026-11-29 14:00:00+06"]
#       ei machine er Postgres er data shoriye (PGDATA.old-..., muche na) backup + WAL theke notun kore
#   shop-restore dump <daily/shop-....dump.age> <age-key-file> <notun database>
set -euo pipefail
die() { echo "restore: $*" >&2; exit 1; }
usage() { die "list | pitr --replace [--time <shomoy>] | dump <path> <age-key> <database>"; }
[ "$(id -u)" = 0 ] || die "root lagbe (sudo)"
env=${BACKUP_ENV:-/etc/shop/backup.env}
walg() { (cd /tmp && runuser -u postgres -- /usr/local/sbin/shop-wal-g "$@"); }
sql() { (cd /tmp && runuser -u postgres -- psql -XtAq -v ON_ERROR_STOP=1 "$@"); }

case ${1:-} in
list) walg backup-list --detail ;;

pitr)
  shift
  replace=0 target=
  while [ $# -gt 0 ]; do
    case $1 in
      --replace) replace=1; shift ;;
      --time) target=${2:?--time er pore shomoy}; shift 2 ;;
      *) usage ;;
    esac
  done
  [ $replace = 1 ] || die "ei machine er chalu database shore jabe: nishchit hole --replace dao"
  t=null
  if [ -n "$target" ]; then
    [[ $target =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}[\ T][0-9:.]+(Z|[+-][0-9]{2}(:?[0-9]{2})?)$ ]] ||
      die "shomoy timezone shoho dao, jemon 2026-11-29 14:00:00+06"
    t=$(date -d "$target" +%s)
  fi
  # notun-tomo base backup; --time dile tar age shesh hoyeche emon
  name=$(walg backup-list --detail --json |
    jq -r --argjson t "$t" '[.[] | select($t == null or (.finish_time | sub("\\.[0-9]+"; "") | fromdate) <= $t)]
      | sort_by(.finish_time) | last | .backup_name // empty')
  [ -n "$name" ] || die "base backup nai${target:+ ($target er age)}: $env dekho"
  # key jachai data shoranor age: bhul key te backup-fetch error na diye jhule thake (wal-g 3.0.10)
  probe=$(mktemp -u /tmp/shop-restore.XXXXXX)
  walg st get "basebackups_005/$name/tar_partitions/backup_label.tar.lz4" "$probe" ||
    die "backup decrypt hoy na: $env er WALG_LIBSODIUM_KEY (offline copy) dekho"
  rm -f "$probe"
  sql -c 'SELECT 1' >/dev/null || die "Postgres chalu na"
  pgdata=$(sql -c 'SHOW data_directory')
  conf=$(dirname "$(sql -c 'SHOW config_file')")
  [ -f "$pgdata/PG_VERSION" ] || die "data directory chena jay na: $pgdata"
  systemctl stop postgresql
  old="$pgdata.old-$(date +%Y%m%d%H%M%S)"
  mv "$pgdata" "$old"
  install -d -o postgres -g postgres -m 700 "$pgdata"
  if ! walg backup-fetch "$pgdata" "$name"; then
    mv "$pgdata" "$pgdata.failed-$(date +%Y%m%d%H%M%S)"
    mv "$old" "$pgdata"
    systemctl start postgresql
    die "backup-fetch fail; ager database ferot"
  fi
  runuser -u postgres -- touch "$pgdata/recovery.signal"
  {
    # restore kora cluster jeno asol bucket e WAL na pathay; jachai sheshe ei file muche notun prefix dao
    echo "archive_mode = off"
    echo "restore_command = '/usr/local/sbin/shop-wal-g wal-fetch %f %p'"
    echo "recovery_target_action = 'promote'"
    [ -z "$target" ] || echo "recovery_target_time = '$target'"
  } >"$conf/conf.d/zz-shop-restore.conf"
  systemctl start postgresql
  # WAL replay lomba hote pare: Postgres chalu thaka porjonto opekkha
  while systemctl is-active --quiet postgresql@16-main; do
    if [ "$(sql -c 'SELECT pg_is_in_recovery()' 2>/dev/null)" = f ]; then
      echo "restore: ok ($name${target:+, $target porjonto}); ager data: $old"
      exit 0
    fi
    sleep 1
  done
  die "recovery shesh holo na: /var/log/postgresql/ dekho (ager data: $old)"
  ;;

dump)
  [ $# -eq 4 ] || usage
  src=$2 key=$3 db=$4
  [[ $db =~ ^[a-z_][a-z0-9_]*$ ]] || die "database er naam: a-z, 0-9, _"
  set -a
  # shellcheck disable=SC1090
  . "$env"
  set +a
  sql -c "SELECT 1 FROM pg_database WHERE datname = '$db'" | grep -q . && die "$db ager theke ache: notun naam dao"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  rclone copyto "${DUMP_DEST:?}/$src" "$tmp/dump.age"
  age -d -i "$key" -o "$tmp/dump" "$tmp/dump.age"
  (cd /tmp && runuser -u postgres -- createdb -T template0 -E UTF8 --locale=C.UTF-8 -O shop_owner "$db")
  (cd /tmp && runuser -u postgres -- pg_restore --exit-on-error -d "$db") <"$tmp/dump"
  echo "restore: ok ($src -> database $db)"
  ;;

*) usage ;;
esac
