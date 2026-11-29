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
    for k in JASPR_INTERNAL_SECRET OTP_SECRET RECOVERY_SECRET CONFIRM_SECRET PRINT_SECRET CREDENTIALS_KEY TOTP_KEY; do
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

case ${1:-} in
  server) phase_server ;;
  firewall) phase_firewall "$2" ;;
  probe-prep) phase_probe_prep ;;
  probe) phase_probe "$2" "$3" ;;
  *) echo "ochena phase ${1:-}" >&2; exit 2 ;;
esac
exit $fail
