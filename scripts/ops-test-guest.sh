#!/usr/bin/env bash
# scripts/ops-test.sh er machine er bhetorer ongsho (root, Ubuntu 24.04). Sorasori Mac e chalio na.
set -uo pipefail
src=/root/src
[ -d "$src/infra" ] && [ "$(id -u)" = 0 ] || { echo "shudhu ops test machine e (scripts/ops-test.sh)" >&2; exit 2; }
fail=0
ok() { printf 'ok   %s\n' "$1"; }
bad() { printf 'FAIL %s\n' "$1"; [ $# -lt 2 ] || printf '%s\n' "$2" | sed 's/^/     /'; fail=1; }
yes_() { local n=$1 out; shift; if out=$("$@" 2>&1); then ok "$n"; else bad "$n" "$(tail -n 8 <<<"$out")"; fi; }
no_() { local n=$1 out; shift; if out=$("$@" 2>&1); then bad "$n (fail howa uchit)" "$(tail -n 3 <<<"$out")"; else ok "$n"; fi; }
is() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1" "chai: $2
pelam: $3"; fi; }
die() { bad "$@"; exit 1; }

shop=shop.test api=api.shop.test admin=admin.shop.test img=img.shop.test
psql_() { runuser -u postgres -- psql -XtAq -v ON_ERROR_STOP=1 "$@"; }
mode() { stat -c '%U:%G %a' "$1"; }

setup() { bash "$src/infra/server/setup.sh"; }

caddy_env() { # $1 = CF_IP_RANGES
  cat >/etc/shop/caddy.env <<EOF
CF_IP_RANGES=$1
SHOP_DOMAIN=$shop
API_DOMAIN=$api
ADMIN_DOMAIN=$admin
IMAGE_DOMAIN=$img
EOF
}

# staging er moto env: asol secret er moto random, R2 fake (server shuru te R2 e jay na)
app_env() {
  local k
  psql_ -c "ALTER ROLE shop_owner PASSWORD 'ownerpw'" -c "ALTER ROLE shop_app PASSWORD 'apppw'"
  {
    echo "APP_ENV=staging"
    echo "DATABASE_URL=postgres://shop_app:apppw@127.0.0.1:5432/shop?sslmode=disable"
    echo "ADMIN_ORIGINS=https://$admin"
    echo "API_PUBLIC_URL=https://$api"
    for k in JASPR_INTERNAL_SECRET OTP_SECRET RECOVERY_SECRET CONFIRM_SECRET PRINT_SECRET PREVIEW_SECRET CREDENTIALS_KEY TOTP_KEY; do
      echo "$k=$(openssl rand -base64 32)"
    done
    echo "TURNSTILE_SECRET=ops-test-not-a-real-turnstile-secret"
    echo "STORAGE=r2"
    echo "R2_ACCOUNT_ID=x"
    echo "R2_BUCKET=x"
    echo "R2_ACCESS_KEY_ID=x"
    echo "R2_SECRET_ACCESS_KEY=x"
    echo "R2_PUBLIC_BASE_URL=https://$img"
  } >/etc/shop/api.env
  {
    echo "API_BASE_URL=http://127.0.0.1:8080"
    grep '^JASPR_INTERNAL_SECRET=' /etc/shop/api.env
    echo "IMAGE_BASE_URL=https://$img"
    echo "IMAGE_RESIZE=cloudflare"
    echo "TURNSTILE_SITE_KEY=ops-test-site-key"
  } >/etc/shop/web.env
  {
    echo "APP_ENV=staging"
    echo "MIGRATE_DATABASE_URL=postgres://shop_owner:ownerpw@127.0.0.1:5432/shop?sslmode=disable&lock_timeout=5s"
  } >/etc/shop/migrate.env
}

wait_http() { # $1 = url, baki = curl arg; 30 second
  local url=$1; shift
  for _ in $(seq 60); do
    curl -fsS -m 2 -o /dev/null "$@" "$url" 2>/dev/null && return 0
    sleep 0.5
  done
  return 1
}

phase_server() {
  # OrbStack er generator shob service e NoNewPrivileges, PrivateTmp ... bondho kore rakhe; oi drop-in mask na korle
  # hardening er proman phaka
  mkdir -p /etc/systemd/system/service.d
  : >/etc/systemd/system/service.d/zzz-lxc-service.conf
  systemctl daemon-reload
  # 1. config chhara prothom bar: shob bosay, kintu Caddy ar WAL archive chalu kore na
  yes_ "setup: notun server e (env khali)" setup
  [ -d /etc/shop ] || die "setup hoyni, baki check bad"
  local f
  for f in api web migrate deploy caddy; do
    is "perm: /etc/shop/$f.env" "root:root 600" "$(mode /etc/shop/$f.env 2>&1)"
  done
  is "perm: /etc/shop/backup.env" "root:postgres 640" "$(mode /etc/shop/backup.env 2>&1)"
  is "perm: /srv/releases" "root:root 755" "$(mode /srv/releases 2>&1)"
  for f in api web admin; do is "link: /srv/$f" "current/$f" "$(readlink /srv/$f)"; done
  is "user shop: login nai" /usr/sbin/nologin "$(getent passwd shop | cut -d: -f7)"
  is "user deploy ache" /bin/bash "$(getent passwd deploy | cut -d: -f7)"
  is "sudo: deploy shudhu shop-deploy" "(root) NOPASSWD: /usr/local/sbin/shop-deploy" \
    "$(sudo -l -U deploy | sed -n '/may run/,$p' | tail -n +2 | sed 's/^ *//')"
  is "database: UTF8 C.UTF-8, malik shop_owner" "UTF8|C.UTF-8|C.UTF-8|shop_owner" \
    "$(psql_ -c "SELECT pg_encoding_to_char(encoding), datcollate, datctype, pg_get_userbyid(datdba) FROM pg_database WHERE datname='shop'")"
  is "role: shop_owner, shop_app superuser/createdb/createrole na" "shop_app|t|f
shop_owner|t|f" "$(psql_ -c "SELECT rolname, rolcanlogin, rolsuper OR rolcreatedb OR rolcreaterole FROM pg_roles WHERE rolname LIKE 'shop\\_%' ORDER BY 1")"
  is "postgres: shudhu localhost" localhost "$(psql_ -c 'SHOW listen_addresses')"
  is "WAL archive: backup config chhara off" off "$(psql_ -c 'SHOW archive_mode')"
  no_ "caddy: config chhara chalu na" systemctl is-active caddy
  yes_ "journald: log er shima" grep -q '^SystemMaxUse=' /etc/systemd/journald.conf.d/shop.conf
  yes_ "wal-g, age, rclone ache" bash -c 'wal-g --version && age --version && rclone version'

  # 2. bhul Caddy config atkay
  mkdir -p /etc/caddy
  openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj "/CN=$shop" \
    -addext "subjectAltName=DNS:$shop,DNS:www.$shop,DNS:$api,DNS:$admin" \
    -keyout /etc/caddy/origin.key -out /etc/caddy/origin.pem 2>/dev/null
  caddy_env ""
  no_ "setup: khali CF_IP_RANGES= e fail (Caddy nije dhore na)" setup
  no_ "caddy: bhul config e chalu na" systemctl is-active caddy
  caddy_env "192.0.2.0/24"
  sed -i '/^IMAGE_DOMAIN=/d' /etc/shop/caddy.env
  no_ "setup: IMAGE_DOMAIN chhara fail" setup

  # 3. puro config, abar duibar (idempotent); hate bodlano env file muche na
  caddy_env "192.0.2.0/24"
  app_env
  cp /etc/shop/api.env /root/api.env.before
  yes_ "setup: config shoho" setup
  yes_ "setup: abar chalale-o" setup
  yes_ "setup: api.env er man oporibortito" cmp /etc/shop/api.env /root/api.env.before
  yes_ "caddy: chalu" systemctl is-active caddy
  is "perm: origin key shudhu root ar caddy" "root:caddy 640" "$(mode /etc/caddy/origin.key)"
  yes_ "caddy: 80 www redirect na, https e www 301" bash -c \
    "curl -sSk -m 10 -o /dev/null -w '%{http_code}' --resolve www.$shop:443:127.0.0.1 https://www.$shop/ | grep -qx 301"

  # 4. asol binary diye systemd hardening: service uthe, /healthz 200
  rm -rf /srv/releases/manual && mkdir -p /srv/releases/manual
  tar -xzf /root/release.tar.gz --no-same-owner -C /srv/releases/manual
  chmod -R u=rwX,go=rX /srv/releases/manual
  chmod 755 /srv/releases/manual/api/shop-api /srv/releases/manual/web/app
  ln -sfn releases/manual /srv/current
  yes_ "migrate (shop_owner)" systemd-run --quiet --wait --collect --pipe -p DynamicUser=yes \
    -p EnvironmentFile=/etc/shop/migrate.env /srv/api/shop-api migrate
  yes_ "service restart" systemctl restart shop-api shop-web
  yes_ "healthz 200 (hardened service)" wait_http http://127.0.0.1:8080/healthz
  yes_ "healthz Caddy diye (api domain)" wait_http "https://$api/healthz" -k --resolve "$api:443:127.0.0.1"
  sleep 3
  local u
  for u in shop-api shop-web; do
    yes_ "$u: active" systemctl is-active "$u"
    is "$u: restart hoyni (crash loop na)" 0 "$(systemctl show -p NRestarts --value $u)"
    is "$u: user shop" shop "$(ps -o user= -p "$(systemctl show -p MainPID --value $u)" | tr -d ' ')"
    is "$u: hardening sotti-i lagu" "yes yes strict yes" "$(for prop in NoNewPrivileges PrivateTmp ProtectSystem ProtectHome; do
      systemctl show -p $prop --value $u; done | paste -sd' ' -)"
    is "$u: enabled" enabled "$(systemctl is-enabled $u)"
    local score
    score=$(systemd-analyze security "$u.service" --no-pager 2>/dev/null | sed -n 's/.*Overall exposure level for .*: \([0-9.]*\) .*/\1/p')
    if [ -n "$score" ] && awk -v s="$score" 'BEGIN { exit !(s <= 2.0) }'; then ok "$u: systemd-analyze security $score (<= 2.0)"; else bad "$u: systemd-analyze security <= 2.0" "pelam: ${score:-?}"; fi
  done
  # web home: shop nai, tai 404; 5xx hole website ba API bhanga
  local code
  code=$(curl -s -m 10 -o /dev/null -w '%{http_code}' -H "Host: $shop" http://127.0.0.1:8081/)
  if [ "$code" -ge 200 ] && [ "$code" -lt 500 ]; then ok "website: uttor dey ($code)"; else bad "website: uttor dey" "$code
$(journalctl -u shop-web -n 8 --no-pager)"; fi
  f=$(cd /srv/web/web && find . -type f | head -n 1)
  yes_ "website: web/ folder er file dey (${f#./})" curl -fs -m 10 -o /dev/null -H "Host: $shop" "http://127.0.0.1:8081/${f#./}"
  is "shop-api: MemoryMax 1G" 1073741824 "$(systemctl show -p MemoryMax --value shop-api)"
  is "shop-web: MemoryMax 768M" 805306368 "$(systemctl show -p MemoryMax --value shop-web)"
  yes_ "shop-api: GOMEMLIMIT" bash -c "tr '\0' '\n' </proc/$(systemctl show -p MainPID --value shop-api)/environ | grep -qx GOMEMLIMIT=800MiB"
  is "listen: 8080, 8081, 5432, 2019 shudhu loopback" "" \
    "$(ss -Hltn | awk '{print $4}' | grep -E ':(8080|8081|5432|2019)$' | grep -vE '^(127\.|\[::1\])' || true)"
  yes_ "log e secret nai" bash -c "! journalctl -u shop-api -u shop-web -u caddy --no-pager | grep -F \"\$(sed -n 's/^OTP_SECRET=//p' /etc/shop/api.env)\""
}

phase_firewall() { # $1 = CF_IP_RANGES
  caddy_env "$1"
  local sshkey=/root/.ssh/authorized_keys
  if ! ufw status | grep -q '^Status: active'; then
    rm -f "$sshkey"
    no_ "firewall: SSH key chhara password login bondho kore na (lockout)" bash "$src/infra/server/firewall.sh"
    no_ "firewall: fail hole ufw chalu hoy ni" bash -c "ufw status | grep -q '^Status: active'"
    mkdir -p /root/.ssh && chmod 700 /root/.ssh
    ssh-keygen -q -t ed25519 -N '' -f /tmp/ops-key <<<y >/dev/null
    cp /tmp/ops-key.pub "$sshkey" && chmod 600 "$sshkey"
    # cloud-init er moto file password on korle-o amader 00- file jite
    echo 'PasswordAuthentication yes' >/etc/ssh/sshd_config.d/50-cloud-init.conf
  fi
  yes_ "firewall: $1" bash "$src/infra/server/firewall.sh"
  # Caddy er trusted_proxies ar firewall ekoi file theke
  yes_ "setup: notun range Caddy te" setup
  yes_ "ufw: chalu, default deny" bash -c "ufw status verbose | grep -q 'Default: deny (incoming)'"
  is "ufw: SSH limit" 1 "$(ufw status | grep -cE '^22/tcp +LIMIT +Anywhere *$')"
  local r want=0
  for r in $1; do want=$((want + 1)); done
  is "ufw: 80,443 shudhu $want ta range" "$want" "$(ufw status | grep -cE '^80,443/tcp +ALLOW ')"
  is "ufw: 80,443 Anywhere theke na" 0 "$(ufw status | grep -E '^(80|443)' | grep -c Anywhere)"
  is "sshd: password login bondho" "passwordauthentication no
kbdinteractiveauthentication no" "$(mkdir -p /run/sshd; sshd -T | grep -E '^(passwordauthentication|kbdinteractiveauthentication) ' | sort -r)"
  caddy_env "0.0.0.0/0"
  no_ "firewall: 0.0.0.0/0 nibe na" bash "$src/infra/server/firewall.sh"
  is "firewall: bhul range e ager rule thake" "$want" "$(ufw status | grep -cE '^80,443/tcp +ALLOW ')"
  caddy_env "$1"
}

# arekta machine theke: origin IP te shorasori request
phase_probe_prep() { yes_ "probe: curl" bash -c 'command -v curl || { apt-get update -q && apt-get install -yq curl; }'; }
phase_probe() { # $1 = server IP, $2 = open|closed (80/443)
  local ip=$1 want=$2 p
  tcp() { timeout 4 bash -c "exec 3<>/dev/tcp/$ip/$1" 2>/dev/null; }
  if [ "$want" = open ]; then
    yes_ "bairer machine (Cloudflare range e): 443 khola" bash -c \
      "curl -sSk -m 5 -o /dev/null --resolve $api:443:$ip https://$api/healthz"
    yes_ "bairer machine (Cloudflare range e): 80 khola" tcp 80
  else
    no_ "origin IP te shorasori: 443 atke" tcp 443
    no_ "origin IP te shorasori: 80 atke" tcp 80
  fi
  yes_ "SSH port khola" tcp 22
  for p in 8080 8081 5432 2019; do no_ "bairer theke $p atke" tcp $p; done
}

# --- backup (13.7): A = server, B = alada restore machine; R2 er jaygay local folder ---
store=/var/backups/shop
counts() { # $1 = database: protiti table er thik koyta row
  psql_ -d "$1" -c "SELECT table_name || '=' || (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM %I', table_name), false, true, '')))[1]::text
    FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY 1"
}
markers() { psql_ -d "${1:-shop}" -c "SELECT coalesce(string_agg(n::text, ',' ORDER BY n), '') FROM ops_marker"; }
mark() { psql_ -d shop -c "$1"; }
backup_env() { # $1 = libsodium key, $2 = age recipient
  cat >/etc/shop/backup.env <<EOF
WALG_LIBSODIUM_KEY=$1
WALG_LIBSODIUM_KEY_TRANSFORM=base64
WALG_FILE_PREFIX=$store/walg
AGE_RECIPIENT=$2
DUMP_DEST=$store/dump
IMAGES_SOURCE=/var/backups/images-src
IMAGES_DEST=$store/images
EOF
}
run_backup() { systemctl start shop-backup.service; }
archived() { # ekhon porjonto lekha WAL archive e gele true
  local seg
  seg=$(psql_ -c 'SELECT pg_walfile_name(pg_switch_wal())')
  for _ in $(seq 120); do
    [ "$(psql_ -c "SELECT coalesce(last_archived_wal >= '$seg', false) FROM pg_stat_archiver")" = t ] && return 0
    sleep 0.5
  done
  return 1
}
walg_() { runuser -u postgres -- /usr/local/sbin/shop-wal-g "$@"; }
nbase() { walg_ backup-list 2>/dev/null | grep -c '^base_'; }
ndump() { find "$store/dump/$1" -name '*.dump.age' 2>/dev/null | wc -l | tr -d ' '; }

# offline key holder (B): server e shudhu age er public key jay
phase_keys() {
  yes_ "restore machine: setup (config chhara)" setup
  install -d -m 700 /root/offline
  [ -f /root/offline/age.key ] || age-keygen -o /root/offline/age.key 2>/dev/null
  openssl rand -base64 32 >/root/offline/walg.key
}

phase_backup() { # $1 = libsodium key, $2 = age recipient
  local key=$1 rec=$2 f
  systemctl stop shop-api shop-web # backup test er shomoy row sthir
  rm -rf "$store" && install -d -o postgres -g postgres -m 700 "$store" "$store/walg"
  chown postgres:postgres "$store"
  install -d /var/backups/images-src/p && echo chobi-1 >/var/backups/images-src/p/a.webp
  yes_ "data: shop create" systemd-run --quiet --wait --collect --pipe -p DynamicUser=yes -p EnvironmentFile=/etc/shop/api.env \
    /srv/api/shop-api shop create --slug sobujbazar --prefix SB --domain "$shop" --name-bn "সবুজ বাজার" \
    --owner-email "owner@$shop" --owner-name Owner
  mark 'CREATE TABLE ops_marker (n int PRIMARY KEY); GRANT SELECT ON ops_marker TO shop_app'

  # key chhara kichu bahire jay na
  backup_env "" "$rec"
  no_ "shop-wal-g: key chhara chalay na" walg_ backup-list
  no_ "setup: backup.env e key na thakle fail" setup
  is "setup: tokhon WAL archive off" off "$(psql_ -c 'SHOW archive_mode')"

  backup_env "$key" "$rec"
  yes_ "setup: backup config shoho" setup
  is "postgres: archive_mode" on "$(psql_ -c 'SHOW archive_mode')"
  is "postgres: archive_timeout (RPO)" 5min "$(psql_ -c 'SHOW archive_timeout')"
  yes_ "setup: archive chalu obosthay abar" setup
  is "timer: enabled ar active" "enabled active" "$(systemctl is-enabled shop-backup.timer) $(systemctl is-active shop-backup.timer)"
  yes_ "timer: protirat 02:00 Asia/Dhaka" grep -qx 'OnCalendar=\*-\*-\* 02:00:00 Asia/Dhaka' /etc/systemd/system/shop-backup.timer
  is "timer: porer bar UTC 20:00" "20:00" \
    "$(TZ=UTC systemctl show shop-backup.timer -p NextElapseUSecRealtime --value | grep -oE '[0-9]{2}:[0-9]{2}' | head -n 1)"
  is "server e age private key nai" "" "$(grep -rl 'AGE-SECRET-KEY-1' /etc /srv /var/backups /root/.config /usr/local 2>/dev/null || true)"

  mark 'INSERT INTO ops_marker VALUES (1)'
  yes_ "backup: prothom bar" run_backup
  is "backup: ekta base backup" 1 "$(nbase)"
  is "backup: daily ar monthly dump" "1 1" "$(ndump daily) $(ndump monthly)"
  f=$(find $store/dump/daily -name '*.age' 2>/dev/null | head -n 1)
  is "dump: age diye encrypt" "age-encryption.org/v1" "$(head -c 21 "$f" 2>/dev/null)"
  yes_ "chobi: copy hoyeche" cmp /var/backups/images-src/p/a.webp $store/images/p/a.webp
  # bhul key te backup-fetch jhule thake (wal-g 3.0.10), tai ekta chhoto object diye
  local first label
  first=$(walg_ backup-list 2>/dev/null | awk '/^base_/ {print $1; exit}')
  label=basebackups_005/$first/tar_partitions/backup_label.tar.lz4
  sed "s#^WALG_LIBSODIUM_KEY=.*#WALG_LIBSODIUM_KEY=$(openssl rand -base64 32)#" /etc/shop/backup.env >/tmp/wrong.env
  chmod 644 /tmp/wrong.env
  yes_ "base backup: thik key te khole" walg_ st get "$label" "/tmp/label.right.$$"
  no_ "base backup: bhul key te khole na (encrypt)" timeout 60 runuser -u postgres -- env BACKUP_ENV=/tmp/wrong.env \
    /usr/local/sbin/shop-wal-g st get "$label" "/tmp/label.wrong.$$"

  # PITR: T porjonto marker 1,2; tarpor "bhul" (1 muche, 3 jog)
  mark 'INSERT INTO ops_marker VALUES (2)'
  counts shop >/root/counts.pitr
  sleep 1
  psql_ -c "SELECT to_char(clock_timestamp() AT TIME ZONE 'Asia/Dhaka', 'YYYY-MM-DD HH24:MI:SS.US') || '+06'" >/root/pitr.time
  sleep 1
  mark 'DELETE FROM ops_marker WHERE n = 1; INSERT INTO ops_marker VALUES (3)'
  yes_ "WAL: archive e gelo" archived

  # retention: purono nakol dump (40 din, 14 mash) boshiye abar backup
  local month_file before
  month_file=$(find $store/dump/monthly -name '*.age' 2>/dev/null | head -n 1)
  before=$(stat -c %Y.%s "$month_file")
  for f in $(seq 0 39); do : >"$store/dump/daily/shop-$(date -d "2025-01-01 +$f day" +%F)-0200.dump.age"; done
  for f in $(seq 0 13); do : >"$store/dump/monthly/shop-$(date -d "2024-01-01 +$f month" +%Y-%m).dump.age"; done
  : >$store/dump/daily/hate-rakha.txt
  chown -R postgres:postgres $store
  sleep 60 # daily dump er naam minute porjonto
  echo chobi-2 >/var/backups/images-src/p/b.webp
  rm /var/backups/images-src/p/a.webp
  yes_ "backup: ditiyo bar" run_backup
  is "retention: 30 tarikh er daily (aj er 2 file) ar ochena file" "31 yes" \
    "$(ndump daily) $([ -f $store/dump/daily/hate-rakha.txt ] && echo yes)"
  no_ "retention: shobcheye purono 11 daily geche" test -e $store/dump/daily/shop-2025-01-11-0200.dump.age
  yes_ "retention: 12 tomo daily ache" test -e $store/dump/daily/shop-2025-01-12-0200.dump.age
  is "retention: 12 monthly" 12 "$(ndump monthly)"
  is "monthly: ei masher ta overwrite hoy na" "$before" "$(stat -c %Y.%s "$month_file")"
  yes_ "chobi: source theke muche gele-o backup e thake" test -f $store/images/p/a.webp
  yes_ "chobi: notun ta jog" test -f $store/images/p/b.webp
  is "base backup: 37 diner notun duitai thake" 2 "$(nbase)"

  # ekta dhap fail: baki cholbe, job fail dekhabe
  local d
  d=$(ndump daily)
  sleep 60
  sed -i 's#^IMAGES_SOURCE=.*#IMAGES_SOURCE=/var/backups/nai#' /etc/shop/backup.env
  no_ "backup: chobi copy fail hole job fail" run_backup
  is "backup: tobu dump hoyeche" $((d + 1)) "$(ndump daily)"
  backup_env "$key" "$rec"
  systemctl reset-failed shop-backup.service

  # shesh obostha: B er shathe milanor jonno
  mark 'INSERT INTO ops_marker VALUES (4)'
  counts shop >/root/counts.latest
  sleep 60
  yes_ "backup: shesh bar" run_backup
  yes_ "WAL: shesh archive" archived
  yes_ "log e key nai" bash -c "! journalctl -u shop-backup -u postgresql@16-main --no-pager | grep -qF '$key' && ! grep -rqF '$key' /var/log/postgresql"
  [ $fail = 0 ] || journalctl -u shop-backup -n 30 --no-pager
}

# wal-g retention (storage B te jawar por, karon eta purono PITR muche): ager sob base backup er file ke 40 diner
# purono banai, tarpor ek bar backup: cutoff (37 din) er purono gulo jay, notun ta thake
phase_walg_retention() {
  local old
  old=$(walg_ backup-list 2>/dev/null | awk '/^base_/ {print $1}')
  is "base backup: 37 diner notun gulo thake" 4 "$(nbase)"
  find $store/walg -exec touch -d '40 days ago' {} +
  sleep 60
  yes_ "backup: purono base backup shoho" run_backup
  is "wal-g retention: shudhu notun ta thake" 1 "$(nbase)"
  no_ "wal-g retention: purono naam nai" bash -c "runuser -u postgres -- /usr/local/sbin/shop-wal-g backup-list 2>/dev/null | grep -qF '$(head -n 1 <<<"$old")'"
}

# alada machine (B): shudhu storage er copy ar offline key
phase_restore() {
  local key rec
  key=$(cat /root/offline/walg.key)
  rec=$(age-keygen -y /root/offline/age.key)
  chown -R postgres:postgres "$store"
  backup_env "$key" "$rec"
  # notun cluster purono prefix e WAL pathale asol backup nosto hoy
  no_ "setup: backup thaka prefix e notun server archive chalu kore na" setup
  is "setup: tokhon archive off" off "$(psql_ -c 'SHOW archive_mode')"
  find $store -type f | sort >/root/store.before

  no_ "restore: --replace chhara na" shop-restore pitr
  backup_env "$(openssl rand -base64 32)" "$rec"
  no_ "restore: bhul key te data shoranor age fail" timeout 60 shop-restore pitr --replace
  is "restore: fail er por ager database chalu" 1 "$(psql_ -c 'SELECT 1' 2>&1)"
  is "restore: bhul key te data shoray ni" "" "$(find /var/lib/postgresql/16 -maxdepth 1 -name 'main.old-*')"
  backup_env "$key" "$rec"

  no_ "restore: timezone chhara shomoy na" shop-restore pitr --replace --time "2026-01-01 10:00:00"
  yes_ "restore: PITR $(cat /root/pitr.time)" shop-restore pitr --replace --time "$(cat /root/pitr.time)"
  is "PITR: shei muhurter row (1,2)" "1,2" "$(markers)"
  is "PITR: protiti table er row count" "$(cat /root/counts.pitr)" "$(counts shop)"
  is "PITR: shop ache" sobujbazar "$(psql_ -d shop -c 'SELECT slug FROM shops')"
  is "PITR: restore kora cluster e archive off" off "$(psql_ -c 'SHOW archive_mode')"

  yes_ "restore: shesh porjonto" shop-restore pitr --replace
  is "latest: row (2,3,4)" "2,3,4" "$(markers)"
  is "latest: protiti table er row count" "$(cat /root/counts.latest)" "$(counts shop)"
  yes_ "latest: shop_app diye pora jay (role ar grant)" bash -c \
    "PGPASSWORD=apppw psql -XtAq -h 127.0.0.1 -U shop_app -d shop -c 'SELECT count(*) FROM shops' | grep -qx 1"
  yes_ "restore: storage e kichu lekhe na" bash -c "find $store -type f | sort | cmp - /root/store.before"

  local dump
  dump=$(cd $store/dump && ls daily/shop-"$(date +%Y)"-*.dump.age | tail -n 1)
  yes_ "restore: dump $dump" shop-restore dump "$dump" /root/offline/age.key shop_copy
  is "dump: protiti table er row count" "$(cat /root/counts.latest)" "$(counts shop_copy)"
  is "dump: row (2,3,4)" "2,3,4" "$(markers shop_copy)"
  no_ "restore: thaka database e dhale na" shop-restore dump "$dump" /root/offline/age.key shop_copy
}

# --- deploy (13.6) ---
rid() { printf '%s' "$1" | sha1sum | cut -c1-40; } # test release er nakol git sha
cur() { basename "$(readlink /srv/current)"; }
tarball() { # $1 = naam, $2 = api (real|crash|nomigrate), $3 = web (real|crash); /root/rel/$1.tar.gz
  local d=/root/rel/$1
  mkdir -p "$d"
  tar -xzf /root/release.tar.gz --no-same-owner -C "$d"
  echo "$1" >"$d/admin/index.html"
  case $2 in
    crash) printf '#!/bin/sh\n[ "$1" = migrate ] && exit 0\nexit 1\n' >"$d/api/shop-api" ;;
    nomigrate) printf '#!/bin/sh\nexit 1\n' >"$d/api/shop-api" ;;
  esac
  [ "$3" != crash ] || printf '#!/bin/sh\nexit 1\n' >"$d/web/app"
  tar -C "$d" -czf "/root/rel/$1.tar.gz" api web admin
}
deploy() { /usr/local/sbin/shop-deploy "$(rid "$1")" <"/root/rel/$1.tar.gz"; }
exit_of() { "$@" >/tmp/deploy.out 2>&1; echo $?; }
fake_cloudflare() { # /tmp/cf.mode: ok ba fail; protiti request /tmp/cf.log e
  cat >/tmp/cf.py <<'PY'
import http.server
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0))).decode()
        open("/tmp/cf.log", "a").write(f'{self.path} {self.headers.get("Authorization")} {body}\n')
        ok = open("/tmp/cf.mode").read().strip() == "ok"
        self.send_response(200 if ok else 403)
        self.end_headers()
        self.wfile.write(b'{"success":true}' if ok else b'{"success":false}')
    def log_message(self, *a): pass
http.server.ThreadingHTTPServer(("127.0.0.1", 9999), H).serve_forever()
PY
  echo ok >/tmp/cf.mode
  : >/tmp/cf.log
  systemctl stop ops-cf 2>/dev/null
  systemd-run --quiet --collect --unit=ops-cf python3 -I /tmp/cf.py
  wait_http http://127.0.0.1:9999/ -X POST --data x
  : >/tmp/cf.log
}
purges() { grep -c . /tmp/cf.log; }
healthz() { curl -fs -m 5 -o /dev/null http://127.0.0.1:8080/healthz; }
web_up() { [[ $(curl -s -m 5 -o /dev/null -w '%{http_code}' -H "Host: $shop" http://127.0.0.1:8081/) =~ ^[234] ]]; }
deploy_env() { printf '%s\n' "$@" >/etc/shop/deploy.env; }

# SSH deploy er age: B er public key deploy user e (13.6)
phase_deploy_prep() { # $1 = public key
  rm -rf /root/rel
  tarball v1 real real
  install -d -o deploy -g deploy -m 700 /home/deploy/.ssh
  echo "restrict $1" >/home/deploy/.ssh/authorized_keys
  chown deploy:deploy /home/deploy/.ssh/authorized_keys
  chmod 600 /home/deploy/.ssh/authorized_keys
  yes_ "setup: abar (shop-deploy bose)" setup
  deploy_env
  cp /root/rel/v1.tar.gz /root/release-v1.tar.gz
}
phase_ssh() { # restore machine theke: CI er moto; $1 = server IP
  yes_ "ssh: deploy@server sudo shop-deploy <sha> < tarball" timeout 120 ssh -i /root/deploy.key -o BatchMode=yes \
    -o StrictHostKeyChecking=accept-new "deploy@$1" sudo /usr/local/sbin/shop-deploy "$(rid v1)" </root/release.tar.gz
  no_ "ssh: deploy user root command chalate pare na" timeout 30 ssh -i /root/deploy.key -o BatchMode=yes "deploy@$1" sudo -n cat /etc/shop/api.env
}

phase_deploy() {
  local v1 v2 id
  v1=$(rid v1) v2=$(rid v2)
  is "ssh deploy er por: current" "$v1" "$(cur)"
  yes_ "healthz" healthz
  is "release root er (service bodlate pare na)" "root:root 755" "$(mode /srv/releases/$v1/api/shop-api | sed 's/ .*//') $(stat -c %a /srv/releases/$v1/api/shop-api)"
  tarball v2 real real
  tarball crash-api crash real
  tarball crash-web real crash
  tarball nomigrate nomigrate real
  fake_cloudflare
  deploy_env "CF_ZONE_ID=zone1" "CF_API_TOKEN=tok-ops-test" "CF_API_BASE=http://127.0.0.1:9999"

  is "bhalo deploy: exit 0" 0 "$(exit_of deploy v2)"
  is "bhalo deploy: current notun" "$v2" "$(cur)"
  is "bhalo deploy: admin o bodlay" v2 "$(cat /srv/admin/index.html)"
  is "purge: ek bar, thik zone, token, purge_everything" \
    '/zones/zone1/purge_cache Bearer tok-ops-test {"purge_everything":true}' "$(cat /tmp/cf.log)"

  # bhanga binary: ager release e ferot
  for id in crash-api crash-web; do
    : >/tmp/cf.log
    is "$id: exit 1" 1 "$(exit_of deploy $id)"
    yes_ "$id: rollback bole" grep -q 'rollback' /tmp/deploy.out
    is "$id: current ager ta" "$v2" "$(cur)"
    yes_ "$id: healthz" healthz
    yes_ "$id: website uttor dey" web_up
    no_ "$id: bhanga release muche (ekoi sha abar pathano jay)" test -d "/srv/releases/$(rid $id)"
    is "$id: rollback er por o purge" 1 "$(purges)"
  done

  # migrate fail: kichu bodlay na
  local pid
  pid=$(systemctl show -p MainPID --value shop-api)
  is "migrate fail: exit 1" 1 "$(exit_of deploy nomigrate)"
  is "migrate fail: current ar process ager" "$v2 $pid" "$(cur) $(systemctl show -p MainPID --value shop-api)"
  no_ "migrate fail: release nai" test -d "/srv/releases/$(rid nomigrate)"
  # 14.2 test 42: applied migration er checksum na mille deploy thame
  local sum
  sum=$(psql_ -d shop -c "SELECT sha256 FROM schema_migrations WHERE version = '001_init'")
  psql_ -d shop -c "UPDATE schema_migrations SET sha256 = repeat('0', 64) WHERE version = '001_init'"
  tarball v3 real real
  is "migration checksum: exit 1" 1 "$(exit_of deploy v3)"
  yes_ "migration checksum: karon bole" grep -q 'sha256' /tmp/deploy.out
  is "migration checksum: current ager" "$v2" "$(cur)"
  psql_ -d shop -c "UPDATE schema_migrations SET sha256 = '$sum' WHERE version = '001_init'"
  is "migration checksum thik hole: ekoi sha abar jay, migrate ditiyo bar" 0 "$(exit_of deploy v3)"

  # manual rollback (13.9): migrate chara
  psql_ -d shop -c "UPDATE schema_migrations SET sha256 = repeat('0', 64) WHERE version = '001_init'"
  is "--rollback: exit 0 (migrate chole na)" 0 "$(exit_of /usr/local/sbin/shop-deploy --rollback "$v1")"
  is "--rollback: current v1" "$v1" "$(cur)"
  yes_ "--rollback: healthz" healthz
  psql_ -d shop -c "UPDATE schema_migrations SET sha256 = '$sum' WHERE version = '001_init'"
  no_ "--rollback: nai emon sha" /usr/local/sbin/shop-deploy --rollback "$(rid nai)"
  is "--rollback fail e current thake" "$v1" "$(cur)"

  # cache purge
  echo fail >/tmp/cf.mode
  : >/tmp/cf.log
  tarball v4 real real
  is "purge fail: exit 3" 3 "$(exit_of deploy v4)"
  is "purge fail: deploy thake, 3 bar cheshta" "$(rid v4) 3" "$(cur) $(purges)"
  no_ "purge fail: token output e na" grep -q tok-ops-test /tmp/deploy.out
  echo ok >/tmp/cf.mode
  is "purge: ekoi sha abar (tarball chara reuse) exit 0" 0 "$(exit_of deploy v4)"

  # production e purge config chara kichu hoy na
  sed -i 's/^APP_ENV=.*/APP_ENV=production/' /etc/shop/migrate.env
  deploy_env
  tarball v5 real real
  is "production, CF token nai: exit 1" 1 "$(exit_of deploy v5)"
  no_ "production, CF token nai: release khola hoy ni" test -d "/srv/releases/$(rid v5)"
  is "production, CF token nai: current ager" "$(rid v4)" "$(cur)"
  sed -i 's/^APP_ENV=.*/APP_ENV=staging/' /etc/shop/migrate.env
  is "staging, CF nai: purge bad diye ok" 0 "$(exit_of deploy v5)"

  # bhul input
  for id in "../etc" "v1" "ABCDEF1" "abc" ""; do
    no_ "id '$id' nibe na" bash -c '/usr/local/sbin/shop-deploy "$1" </root/rel/v1.tar.gz' _ "$id"
  done
  mkdir -p /root/rel/link && tar -xzf /root/rel/v1.tar.gz -C /root/rel/link && ln -sf /etc/shop/api.env /root/rel/link/admin/x
  tar -C /root/rel/link -czf /root/rel/link.tar.gz api web admin
  is "tarball e symlink: exit 1" 1 "$(exit_of deploy link)"
  yes_ "tarball e symlink: karon" grep -q 'link' /tmp/deploy.out
  tar -C /root/rel/link -czf /root/rel/partial.tar.gz api web
  is "tarball e admin nai: exit 1" 1 "$(exit_of deploy partial)"
  : >/root/rel/empty.tar.gz
  is "khali stdin: exit 1" 1 "$(exit_of deploy empty)"
  is "bhul input er por: current ager, .new folder nai" "$(rid v5) 0" "$(cur) $(find /srv/releases -maxdepth 1 -name '.new*' | wc -l)"

  # ek shathe duita na
  local out
  out=$(flock /run/lock/shop-deploy.lock bash -c "/usr/local/sbin/shop-deploy $v1 </dev/null 2>&1; true")
  yes_ "lock: arekta deploy cholte thakle na" grep -q 'arekta deploy' <<<"$out"

  # purono release: shesh 5
  for id in v6 v7; do
    tarball $id real real
    is "$id: exit 0" 0 "$(exit_of deploy $id)"
  done
  is "prune: shesh 5 release" 5 "$(find /srv/releases -mindepth 1 -maxdepth 1 -type d | wc -l)"
  yes_ "prune: chalu ar ager ta ache" test -d "/srv/releases/$(rid v7)" -a -d "/srv/releases/$(rid v6)"
  yes_ "shesh e healthz" healthz
  systemctl stop ops-cf
}

case ${1:-} in
  server) phase_server ;;
  keys) phase_keys ;;
  backup) phase_backup "$2" "$3" ;;
  restore) phase_restore ;;
  walg-retention) phase_walg_retention ;;
  deploy-prep) phase_deploy_prep "$2" ;;
  ssh) phase_ssh "$2" ;;
  deploy) phase_deploy ;;
  firewall) phase_firewall "$2" ;;
  probe-prep) phase_probe_prep ;;
  probe) phase_probe "$2" "$3" ;;
  *) echo "ochena phase ${1:-}" >&2; exit 2 ;;
esac
exit $fail
