#!/usr/bin/env bash
# /usr/local/sbin/shop-deploy (13.6): release tarball (stdin) → migrate → switch → health → Cloudflare purge;
# fail hole ager release e ferot. CI: ssh deploy@host sudo shop-deploy <git sha> < release.tar.gz
#   shop-deploy <sha>              tarball e api/shop-api, web/app (ar web/web), admin/index.html
#   shop-deploy --rollback <sha>   server e thaka release e ferot (migrate chole na)
# Exit: 0 ok; 1 fail (kichu bodlay ni, ba ager release e ferot); 3 deploy hoyeche kintu cache purge hoy ni.
set -euo pipefail
trap '' HUP # SSH kete gele-o majhpothe thame na
umask 022
base=/srv/releases current=/srv/current
max_bytes=$((500 * 1024 * 1024)) keep=5
say() { echo "deploy: $*"; }
die() { echo "deploy: $*" >&2; exit 1; }
envval() { sed -n "s/^$2=//p" "$1" 2>/dev/null | tail -n 1 | tr -d "\"'"; }

rollback=0
if [ "${1:-}" = --rollback ]; then rollback=1; shift; fi
# id folder er naam hoy ar sudo diye bahir theke ashe: shudhu git sha
[ $# -eq 1 ] && [[ $1 =~ ^[0-9a-f]{7,40}$ ]] || die "shop-deploy [--rollback] <git sha (7-40 hex)>"
id=$1 rel=$base/$1
[ "$(id -u)" = 0 ] || die "root lagbe (sudo)"
exec 9>/run/lock/shop-deploy.lock
flock -n 9 || die "arekta deploy cholche"

app_env=$(envval /etc/shop/migrate.env APP_ENV)
zone=$(envval /etc/shop/deploy.env CF_ZONE_ID) token=$(envval /etc/shop/deploy.env CF_API_TOKEN)
cf_api=$(envval /etc/shop/deploy.env CF_API_BASE)
domain=$(envval /etc/shop/caddy.env SHOP_DOMAIN)
[ -n "$app_env" ] || die "/etc/shop/migrate.env e APP_ENV nai"
# purge chhara deploy e purono client JS cache e theke jay (16.1, M12 Q10)
if [ "$app_env" = production ] && { [ -z "$zone" ] || [ -z "$token" ]; }; then
  die "production e /etc/shop/deploy.env er CF_ZONE_ID ar CF_API_TOKEN lagbe"
fi

purge() {
  if [ -z "$zone" ] || [ -z "$token" ]; then
    say "cache purge bad (deploy.env e CF_ZONE_ID/CF_API_TOKEN nai)"
    return 0
  fi
  local out
  for _ in 1 2 3; do
    # token process list e jeno na dekhay: header stdin er config theke
    if out=$(curl -sS -m 20 --config - -H 'Content-Type: application/json' --data '{"purge_everything":true}' \
      "${cf_api:-https://api.cloudflare.com/client/v4}/zones/$zone/purge_cache" \
      <<<"header = \"Authorization: Bearer $token\"") && jq -e '.success == true' >/dev/null 2>&1 <<<"$out"; then
      say "cache purge: ok"
      return 0
    fi
    sleep 2
  done
  say "cache purge FAIL: ${out:-uttor nai}" >&2
  return 1
}

# 30 second er bhetore porpor 3 bar: API /healthz (database shoho) ar website er home (shop na thakle 404, 5xx na)
healthy() {
  local good=0 code end=$((SECONDS + 30))
  while [ $SECONDS -lt $end ]; do
    code=$(curl -s -m 5 -o /dev/null -w '%{http_code}' -H "Host: ${domain:-localhost}" http://127.0.0.1:8081/) || code=000
    if curl -fs -m 3 -o /dev/null http://127.0.0.1:8080/healthz && [[ $code =~ ^[234] ]] &&
      systemctl is-active --quiet shop-api shop-web; then
      good=$((good + 1))
      [ $good -lt 3 ] || return 0
    else
      good=0
    fi
    sleep 1
  done
  return 1
}

# $1 = release; ek rename e api, web, admin ek shathe bodlay
switch() {
  ln -sfn "releases/$1" "$current.new"
  mv -T "$current.new" "$current"
  systemctl restart shop-api shop-web
}

extracted=0 tmp=
cleanup() { [ -z "$tmp" ] || rm -rf "$tmp"; }
trap cleanup EXIT

if [ $rollback = 0 ] && [ ! -d "$rel" ]; then
  tmp=$(mktemp -d "$base/.new.XXXXXX")
  head -c $((max_bytes + 1)) >"$tmp/release.tar.gz"
  [ "$(stat -c %s "$tmp/release.tar.gz")" -le $max_bytes ] || die "release $((max_bytes >> 20)) MB er boro"
  # root e khulchi: shudhu sadharon file ar folder (symlink, hardlink, device na)
  list=$(tar -tvzf "$tmp/release.tar.gz") || die "tarball pora jay na"
  ! grep -qv '^[-d]' <<<"$list" || die "release e shudhu file ar folder thakbe (link ba device ache)"
  mkdir "$tmp/r"
  tar -xzf "$tmp/release.tar.gz" -C "$tmp/r" --no-same-owner --no-same-permissions
  chmod -R u=rwX,go=rX "$tmp/r"
  for f in api/shop-api web/app admin/index.html; do [ -f "$tmp/r/$f" ] || die "release e $f nai"; done
  chmod 755 "$tmp/r/api/shop-api" "$tmp/r/web/app"
  mv "$tmp/r" "$rel"
  extracted=1
fi
[ -x "$rel/api/shop-api" ] || die "release $id server e nai"

# fail hole notun release muche, jate ekoi sha abar pathano jay
drop() { [ $extracted = 0 ] || rm -rf "$rel"; }
prev=
[ ! -L "$current" ] || prev=$(basename "$(readlink "$current")")

# switch er age: migration samner dike compatible (13.6 item 5), tai purono binary cholte thake. Rollback e na:
# purono binary applied migration chine na.
if [ $rollback = 0 ]; then
  say "migrate ($app_env)"
  if ! systemd-run --quiet --wait --collect --pipe -p DynamicUser=yes -p EnvironmentFile=/etc/shop/migrate.env \
    "$rel/api/shop-api" migrate; then
    drop
    die "migrate fail; kichu bodlay ni"
  fi
fi

say "switch: ${prev:-(nai)} -> $id"
if ! switch "$id" || ! healthy; then
  say "health fail ($id)" >&2
  journalctl -u shop-api -u shop-web -n 20 --no-pager >&2 || true
  if [ -n "$prev" ] && [ "$prev" != "$id" ]; then
    if switch "$prev" && healthy; then
      say "rollback: $prev e ferot"
    else
      say "rollback er por-o health fail: server dekho" >&2
    fi
    drop
    purge || true # majhkhane notun JS cache hoye thakte pare
  else
    say "ager release nai" >&2
  fi
  exit 1
fi
touch "$rel" # purono release bachai er kram deploy er shomoy diye
say "ok: $id"

# purono release: shesh $keep ta, chalu ar ager ta shob shomoy
n=0
while read -r d; do
  n=$((n + 1))
  d=${d%/}
  [ $n -le $keep ] || [ "$d" = "$rel" ] || [ "$d" = "$base/$prev" ] || rm -rf "$d"
done < <(ls -1dt "$base"/*/)

purge || exit 3
