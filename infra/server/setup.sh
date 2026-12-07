#!/usr/bin/env bash
# Notun Ubuntu 24.04 server (13.2–13.5): package, user, folder, env file, Postgres, journald, systemd, Caddy.
#   sudo bash infra/server/setup.sh      (repo er infra/ folder server e niye)
# Abar chalano nirapod: env file er man muche na. infra/ er file bodlale (unit, Caddyfile, script) abar chalao.
# Config baki thakle bole dey; deya config bhul hole fail kore. Firewall alada: firewall.sh.
set -euo pipefail
here=$(cd "$(dirname "$0")/.." && pwd) # infra/
die() { echo "setup: $*" >&2; exit 1; }
baki=()
[ "$(id -u)" = 0 ] || die "root lagbe (sudo)"
. /etc/os-release
[ "$ID $VERSION_ID" = "ubuntu 24.04" ] || die "Ubuntu 24.04 lagbe (pelam $ID $VERSION_ID)"

# --- package ---
export DEBIAN_FRONTEND=noninteractive
apt-get update -q
apt-get install -yq ca-certificates curl gnupg jq openssl openssh-server sudo ufw postgresql age rclone
# Ubuntu er caddy (2.6) amader Caddyfile er jonno purono: official repo
if [ ! -f /etc/apt/sources.list.d/caddy-stable.list ]; then
  curl -fsSL https://dl.cloudsmith.io/public/caddy/stable/gpg.key |
    gpg --batch --yes --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -fsSL -o /etc/apt/sources.list.d/caddy-stable.list https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt
  apt-get update -q
fi
apt-get install -yq caddy

# wal-g (13.7): apt e nai; version ar sha256 pin
walg=v3.0.10
case $(uname -m) in
  x86_64) arch=amd64 sum=03ead332e08282be8e57dc10762fd2c418ba6a38262f6e3d096252ef45339fd5 ;;
  aarch64) arch=aarch64 sum=b472c96cf4b34377bf45a7c2cc3bc7a60e8eef369c7e956786143bebd378ed0c ;;
  *) die "wal-g er binary pin nai: $(uname -m)" ;;
esac
if ! /usr/local/bin/wal-g --version 2>/dev/null | grep -qF "$walg"; then
  d=$(mktemp -d)
  curl -fsSL -o "$d/w.tar.gz" "https://github.com/wal-g/wal-g/releases/download/$walg/wal-g-pg-24.04-$arch.tar.gz"
  echo "$sum  $d/w.tar.gz" | sha256sum -c --quiet - || die "wal-g er sha256 mile na"
  tar -xzf "$d/w.tar.gz" -C "$d"
  install -m 755 "$d/wal-g-pg-24.04-$arch" /usr/local/bin/wal-g
  rm -rf "$d"
fi

# --- user ar folder ---
id shop >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin shop
# deploy (13.6): CI er SSH ei user e; root e shudhu ekta script
id deploy >/dev/null 2>&1 || useradd --system --create-home --shell /bin/bash deploy
sudoers=$(mktemp)
echo 'deploy ALL=(root) NOPASSWD: /usr/local/sbin/shop-deploy' >"$sudoers"
visudo -cqf "$sudoers"
install -m 440 "$sudoers" /etc/sudoers.d/shop-deploy
rm -f "$sudoers"

# releases root er: service nijer binary bodlate pare na
install -d -m 755 /srv/releases /etc/shop
for d in api web admin; do
  [ -L "/srv/$d" ] || ln -s "current/$d" "/srv/$d" || die "/srv/$d ager theke folder: shoriye abar chalao"
done

env_file() { # $1 = naam, $2 = group, $3 = mode, $4 = comment; man thakle hat dey na
  local f=/etc/shop/$1.env
  [ -e "$f" ] || printf '# %s\n' "$4" >"$f"
  chown "root:$2" "$f"
  chmod "$3" "$f"
}
env_file api root 600 "shop-api (13.5): APP_ENV, DATABASE_URL (shop_app), API_PUBLIC_URL, secret"
env_file web root 600 "shop-web (13.5): API_BASE_URL, JASPR_INTERNAL_SECRET, IMAGE_BASE_URL ..."
env_file migrate root 600 "deploy er migrate: APP_ENV, MIGRATE_DATABASE_URL (shop_owner; sheshe &lock_timeout=5s, jate DDL live traffic na atkay)"
env_file deploy root 600 "deploy er Cloudflare cache purge: CF_ZONE_ID, CF_API_TOKEN (shudhu Cache Purge onumoti); production e lagbei"
env_file caddy root 600 "Caddy (13.5): CF_IP_RANGES, SHOP_DOMAIN, API_DOMAIN, ADMIN_DOMAIN, IMAGE_DOMAIN; production e HSTS_MAX_AGE=31536000"
env_file backup postgres 640 "backup (13.7): infra/backup/backup.env.example dekho"

# --- PostgreSQL (Ubuntu 24.04 e 16; default shudhu localhost) ---
systemctl enable --now postgresql >/dev/null
# role er password ei script dey na: sudo -u postgres psql -c '\password shop_app' (ar shop_owner)
runuser -u postgres -- psql -Xq -v ON_ERROR_STOP=1 <<'SQL'
SELECT format('CREATE ROLE %I LOGIN', r) FROM unnest(ARRAY['shop_owner', 'shop_app']) r
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r) \gexec
-- C.UTF-8: C/POSIX e Bangla trigram khali (2.1)
SELECT 'CREATE DATABASE shop OWNER shop_owner TEMPLATE template0 ENCODING ''UTF8'' LOCALE ''C.UTF-8'''
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'shop') \gexec
SQL

# --- log er shima ar swap (4 GB server) ---
install -d /etc/systemd/journald.conf.d
printf '[Journal]\nSystemMaxUse=1G\nMaxRetentionSec=90day\n' >/etc/systemd/journald.conf.d/shop.conf
systemctl restart systemd-journald
# container e (ops test) swap banano jay na
if ! systemd-detect-virt -cq && [ -z "$(swapon --noheadings)" ]; then
  fallocate -l 2G /swapfile && chmod 600 /swapfile && mkswap /swapfile >/dev/null && swapon /swapfile
  grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap sw 0 0' >>/etc/fstab
fi

# --- systemd service: release thakle deploy restart kore ---
for f in shop-wal-g:wal-g shop-backup:backup shop-restore:restore; do
  install -m 755 "$here/backup/${f#*:}.sh" "/usr/local/sbin/${f%:*}"
done
# root script gulo shudhu ei setup bosay: deploy er artifact eta bodlate pare na
install -m 755 "$here/server/deploy.sh" /usr/local/sbin/shop-deploy
install -m 644 "$here"/systemd/shop-*.service "$here"/systemd/shop-*.timer /etc/systemd/system/
systemctl daemon-reload
systemctl enable shop-api shop-web >/dev/null 2>&1

# --- Caddy ---
install -m 644 "$here/caddy/Caddyfile" /etc/caddy/Caddyfile
install -d /etc/systemd/system/caddy.service.d
printf '[Service]\nEnvironmentFile=/etc/shop/caddy.env\n' >/etc/systemd/system/caddy.service.d/shop.conf
systemctl daemon-reload
envval() { sed -n "s/^$2=//p" "$1" | tail -n 1 | tr -d "\"'"; }
cert=$(envval /etc/shop/caddy.env ORIGIN_CERT) key=$(envval /etc/shop/caddy.env ORIGIN_KEY)
cert=${cert:-/etc/caddy/origin.pem} key=${key:-/etc/caddy/origin.key}
if ! grep -qE '^[A-Z_]+=' /etc/shop/caddy.env || [ ! -f "$cert" ] || [ ! -f "$key" ]; then
  systemctl disable --now caddy >/dev/null 2>&1 || true # default welcome page o na
  baki+=("Caddy: /etc/shop/caddy.env ar origin certificate ($cert, $key) dao, tarpor abar setup.sh")
else
  # khali man Caddy nije dhore na (shudhu na-thaka dhore)
  for v in SHOP_DOMAIN API_DOMAIN ADMIN_DOMAIN IMAGE_DOMAIN; do
    [ -n "$(envval /etc/shop/caddy.env $v)" ] || die "caddy.env e $v nai ba khali"
  done
  bash "$here/server/firewall.sh" --check || die "caddy.env er CF_IP_RANGES thik koro"
  chown root:caddy "$cert" "$key"
  chmod 640 "$cert" "$key"
  out=$(systemd-run --quiet --wait --collect --pipe -p User=caddy -p EnvironmentFile=/etc/shop/caddy.env \
    -E HOME=/var/lib/caddy caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile 2>&1) ||
    die "Caddyfile validate fail: $(tail -n 3 <<<"$out")"
  systemctl enable caddy >/dev/null 2>&1
  systemctl restart caddy # reload na: env bodlale restart e-i ashe
fi

# --- backup (13.7): shesh e, jate er somossa baki setup na atkay ---
arch=/etc/postgresql/16/main/conf.d/shop-archive.conf
if ! grep -qE '^[A-Z_]+=.' /etc/shop/backup.env; then
  # chalu archive kokhono nije bondho kori na
  [ ! -f $arch ] || die "backup.env khali, kintu WAL archive chalu: backup.env thik koro"
  baki+=("backup: /etc/shop/backup.env (infra/backup/backup.env.example) dao, tarpor abar setup.sh; na dile backup ar PITR nai")
else
  walg() { (cd /tmp && runuser -u postgres -- /usr/local/sbin/shop-wal-g "$@"); }
  # archive_command fail korte thakle WAL jome disk bhore: age storage porikkha
  walg backup-list >/dev/null || die "backup: wal-g storage porte pare na (upore karon)"
  for v in AGE_RECIPIENT DUMP_DEST; do
    [ -n "$(envval /etc/shop/backup.env $v)" ] || die "backup.env e $v nai"
  done
  want="archive_mode = on
archive_command = '/usr/local/sbin/shop-wal-g wal-push %p'
archive_timeout = 300"
  if [ "$(cat $arch 2>/dev/null)" != "$want" ]; then
    # prothom bar: prefix e age theke file mane onno cluster er backup (restore machine, drill); mishle duitai nosto
    if [ ! -f $arch ]; then
      used=$(walg st ls -r) || die "backup: storage list hoy na"
      ! grep -q '^obj ' <<<"$used" ||
        die "backup: ei WALG prefix e ager backup ache. Notun server hole notun prefix dao; restore machine e setup er ei ongsho lage na"
    fi
    echo "$want" >$arch
    systemctl restart postgresql@16-main
  fi
  systemctl enable --now shop-backup.timer >/dev/null 2>&1
fi

echo "setup: ok"
[ ${#baki[@]} -eq 0 ] || printf 'baki: %s\n' "${baki[@]}"
