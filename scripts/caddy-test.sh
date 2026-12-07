#!/usr/bin/env bash
# Production Caddyfile er local proman (13.3, 14.2 test 18, 14.3 item 13): self-signed cert, echo upstream
# (arekta Caddy), shudhu loopback. Sheshe Caddyfile.local er log filter o. Chalu Caddy (make https, 8443, admin
# 2019) ar nijer config folder e hat dey na.
# Lage: caddy, openssl, curl. Port busy hole CADDY_TEST_PORT_BASE bodlao (porpor 5 ta port).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
src="$root/infra/caddy/Caddyfile"
src_local="$root/infra/caddy/Caddyfile.local"
tmp=$(mktemp -d)
pids=()
cleanup() {
  for p in ${pids[@]+"${pids[@]}"}; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT

base=${CADDY_TEST_PORT_BASE:-18440}
https=$base http=$((base + 1)) web=$((base + 2)) api=$((base + 3)) lhttps=$((base + 4))
shop=shop.test apid=api.shop.test admin=admin.shop.test img=img.shop.test
fail=0
ok() { printf 'ok   %s\n' "$1"; }
bad() { printf 'FAIL %s\n' "$1"; [ $# -lt 2 ] || printf '%s\n' "$2" | sed 's/^/     /'; fail=1; }

openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj "/CN=$shop" \
  -addext "subjectAltName=DNS:$shop,DNS:www.$shop,DNS:$apid,DNS:$admin" \
  -keyout "$tmp/key.pem" -out "$tmp/cert.pem" 2>/dev/null

export XDG_CONFIG_HOME="$tmp/config" XDG_DATA_HOME="$tmp/data"
export SHOP_DOMAIN=$shop API_DOMAIN=$apid ADMIN_DOMAIN=$admin IMAGE_DOMAIN=$img
export ORIGIN_CERT="$tmp/cert.pem" ORIGIN_KEY="$tmp/key.pem"
export CF_IP_RANGES="192.0.2.0/24" # loopback Cloudflare na
unset HSTS_MAX_AGE

# --- config: env chhara fail, cert path er default ---
if out=$(caddy validate --config "$src" --adapter caddyfile 2>&1); then ok "validate: shob env"; else bad "validate: shob env" "$(tail -n 3 <<<"$out")"; fi
for v in SHOP_DOMAIN API_DOMAIN ADMIN_DOMAIN IMAGE_DOMAIN CF_IP_RANGES; do
  if env -u "$v" caddy validate --config "$src" --adapter caddyfile >/dev/null 2>&1; then
    bad "validate: $v chhara fail kora uchit"
  else ok "validate: $v chhara fail"; fi
done
json=$(env -u ORIGIN_CERT -u ORIGIN_KEY caddy adapt --config "$src" --adapter caddyfile 2>/dev/null) || json=
if grep -qF '/etc/caddy/origin.pem' <<<"$json" && grep -qF '/etc/caddy/origin.key' <<<"$json"; then
  ok "cert path er default /etc/caddy/origin.{pem,key}"
else bad "cert path er default /etc/caddy/origin.{pem,key}"; fi

# --- test copy: shudhu port, upstream, admin folder bodlay ---
for want in 127.0.0.1:8080 127.0.0.1:8081 /srv/admin; do
  grep -qF "$want" "$src" || bad "Caddyfile e $want nai (test er sed milbe na)"
done
awk -v h="$https" -v p="$http" '
  !done && $0 == "{" {
    print; print "  admin off\n  local_certs\n  skip_install_trust\n  default_bind 127.0.0.1"
    print "  https_port " h "\n  http_port " p; done = 1; next
  } { print }' "$src" |
  sed -e "s#127\.0\.0\.1:8081#127.0.0.1:$web#g" -e "s#127\.0\.0\.1:8080#127.0.0.1:$api#g" \
    -e "s#/srv/admin#$tmp/admin#g" >"$tmp/Caddyfile"

mkdir -p "$tmp/admin/assets"
for f in index.html main.dart.js flutter_bootstrap.js assets/logo.png; do echo "$f" >"$tmp/admin/$f"; done

# web upstream Jaspr er moto nijei nosniff ar Cache-Control dey
cat >"$tmp/upstream" <<EOF
{
  admin off
}
http://:$web {
  bind 127.0.0.1
  header X-Content-Type-Options nosniff
  header Cache-Control "private, no-store"
  header /_/preview Set-Cookie "preview=SECRETTOKEN; HttpOnly; Secure"
  # BFF er 303 er Location e token (10.13 item 7), session shesh hole login er next param e
  header /_/confirm/* Location "/confirm/SECRETTOKEN"
  header /_/orders/* Location "/login?next=%2Forder%2FSECRETTOKEN"
  header /_/review/* Location "/order/SECRETTOKEN/review"
  respond "web real={header.X-Real-IP} client={header.X-Client-IP} auth={header.X-Internal-Auth};"
}
http://:$api {
  bind 127.0.0.1
  respond "api real={header.X-Real-IP} client={header.X-Client-IP} auth={header.X-Internal-Auth};"
}
EOF

req() { # $1 = host, $2 = path, baki curl er arg; header + body; $port e proxy (default $https)
  local host=$1 path=$2 p=${port:-$https}; shift 2
  curl -sS -i --noproxy '*' --max-time 10 --cacert "$tmp/cert.pem" \
    --resolve "$host:$p:127.0.0.1" "$@" "https://$host:$p$path" 2>&1 | tr -d '\r'
}
start() { # $1 = log file, $2 = config; pid $last e
  caddy run --config "$2" --adapter caddyfile >"$1" 2>&1 &
  last=$!; pids+=("$last")
}
wait_up() { # $1 = pid, $2 = log, baki = curl arg
  local pid=$1 log=$2; shift 2
  for _ in $(seq 50); do
    kill -0 "$pid" 2>/dev/null || break
    if curl -s --noproxy '*' --max-time 2 -o /dev/null "$@"; then
      kill -0 "$pid" 2>/dev/null && return 0
    fi
    sleep 0.2
  done
  echo "FAIL caddy chalu holo na (port busy? CADDY_TEST_PORT_BASE):"; grep -F '"level":"error"' "$log" | tail -n 3; tail -n 1 "$log"; exit 1
}
start_proxy() { # $1 = log
  start "$1" "$tmp/Caddyfile"
  proxy=$last
  wait_up "$proxy" "$1" --cacert "$tmp/cert.pem" --resolve "$shop:$https:127.0.0.1" "https://$shop:$https/"
}
# $1 = naam, $2 = response, $3 = header (choto hat), $4 = puro man; thik ek bar thakte hobe
header_is() {
  local got
  got=$(awk -v n="$3" 'NF == 0 {exit} {i = index($0, ":"); if (i && tolower(substr($0, 1, i - 1)) == n) print substr($0, i + 2)}' <<<"$2")
  if [ "$got" = "$4" ]; then ok "$1"; else bad "$1" "chai: $3: $4
pelam: ${got:-(nai)}"; fi
}
has() { if grep -qF -- "$3" <<<"$2"; then ok "$1"; else bad "$1" "nai: $3
$(head -n 12 <<<"$2")"; fi; }

start "$tmp/upstream.log" "$tmp/upstream"
upstream=$last
wait_up "$upstream" "$tmp/upstream.log" "http://127.0.0.1:$api/"

# --- run 1: production HSTS, loopback bishsasto na ---
export HSTS_MAX_AGE=31536000
start_proxy "$tmp/proxy.log"

r=$(req "www.$shop" "/p/rice?a=1")
has "www: 301" "$r" " 301"
header_is "www: apex e, path ar query shoho" "$r" location "https://$shop/p/rice?a=1"

spoof=(-H 'X-Real-IP: 6.6.6.6' -H 'X-Client-IP: 7.7.7.7' -H 'X-Internal-Auth: guess' -H 'CF-Connecting-IP: 8.8.8.8')
s=$(req "$shop" / "${spoof[@]}")
a=$(req "$apid" /healthz "${spoof[@]}")
has "shop: bairer client IP header mane na" "$s" "web real=127.0.0.1 client= auth=;"
has "api: bairer client IP header mane na" "$a" "api real=127.0.0.1 client= auth=;"
header_is "shop: upstream er Cache-Control hubohu" "$s" cache-control "private, no-store"

m=$(req "$admin" /)
for pair in "www:$(req "www.$shop" /)" "shop:$s" "api:$a" "admin:$m"; do
  n=${pair%%:*} res=${pair#*:}
  header_is "$n: HSTS (includeSubDomains/preload chhara)" "$res" strict-transport-security "max-age=31536000"
done
for pair in "shop:$s" "api:$a" "admin:$m"; do
  header_is "${pair%%:*}: nosniff ekbar" "${pair#*:}" x-content-type-options nosniff
done

header_is "admin: CSP (api ar chobir domain env theke)" "$m" content-security-policy \
  "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self' https://$apid; img-src 'self' data: blob: https://$img; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'"
header_is "admin: Referrer-Policy" "$m" referrer-policy strict-origin-when-cross-origin
for p in / /index.html /main.dart.js /flutter_bootstrap.js /orders /orders/12; do
  header_is "admin: $p no-cache" "$(req "$admin" "$p")" cache-control no-cache
done
has "admin: SPA route e index.html" "$(req "$admin" /orders)" "index.html"
header_is "admin: asset e no-cache na" "$(req "$admin" /assets/logo.png)" cache-control ""

secret=SECRETTOKEN phone=01712345678
q="token=$secret&q=$phone&keep=KEPT"
req "$shop" "/print/invoice?$q" >/dev/null
req "$shop" "/api/print?$q" >/dev/null
# preview token: query te, tarpor cookie ar Set-Cookie te (11.8 item 3); API domain e o
cookie=(-H "Cookie: preview=$secret")
has "shop: preview er Set-Cookie browser pay" "$(req "$shop" "/_/preview?$q" "${cookie[@]}")" "preview=$secret"
req "$apid" "/api/settings/preview?$q" "${cookie[@]}" >/dev/null
# path e token (10.1: order, confirm, invoice; BFF; Go API)
for p in "/order/$secret" "/order/$secret/done" "/en/order/$secret" "/en/order/$secret/done?keep=KEPT" \
  "/order/$secret/review" "/confirm/$secret" "/en/confirm/$secret" "/invoice/$secret" "//order//$secret" \
  "/login?next=%2Forder%2F$secret&keep=NEXT" "/account/orders?keep=ACC"; do
  req "$shop" "$p" >/dev/null
done
req "$shop" "/_/orders/$secret/cancel?lang=en" -X POST >/dev/null
req "$shop" "/_/confirm/$secret" -X POST >/dev/null
req "$shop" "/_/review/$secret?lang=en" -X POST >/dev/null
req "www.$shop" "/confirm/$secret" >/dev/null
for p in "/api/orders/$secret" "/api/orders/$secret/cancel" "/api/orders/$secret/reviews" "/api/orders/$secret/invoice" "/api/confirm/$secret"; do req "$apid" "$p" >/dev/null; done
# upstream bondho: error log o uri dey
kill "$upstream"; wait "$upstream" 2>/dev/null || true
has "shop: upstream down e 502" "$(req "$shop" "/down-shop?$q")" " 502"
has "api: upstream down e 502" "$(req "$apid" "/down-api?$q")" " 502"
has "api: preview upstream down e 502" "$(req "$apid" "/api/settings/preview?$q" "${cookie[@]}")" " 502"
has "shop: preview upstream down e 502" "$(req "$shop" "/_/preview?$q" "${cookie[@]}")" " 502"
for p in "/order/$secret" "/en/confirm/$secret" "/_/orders/$secret/cancel" "/_/confirm/$secret" "/_/review/$secret"; do
  has "shop: token path down e 502 (${p%%$secret*})" "$(req "$shop" "$p")" " 502"
done
for p in "/api/orders/$secret/cancel" "/api/orders/$secret/reviews" "/api/orders/$secret/invoice" "/api/confirm/$secret" "/api/admin/orders/12"; do
  has "api: path down e 502 (${p%%$secret*})" "$(req "$apid" "$p")" " 502"
done
kill "$proxy"; wait "$proxy" 2>/dev/null || true # log flush

log=$(cat "$tmp/proxy.log")
access=$(grep -F '"logger":"http.log.access' <<<"$log" || true)
errors=$(grep -F '"logger":"http.log.error' <<<"$log" || true)
has "access log: print request ache (baki query thake)" "$access" '/print/invoice?keep=KEPT'
has "error log: shop er 502 ache" "$errors" '/down-shop?keep=KEPT'
has "error log: api er 502 ache" "$errors" '/down-api?keep=KEPT'
has "access log: preview request ache" "$access" '/_/preview?keep=KEPT'
has "error log: preview er 502 ache" "$errors" '/api/settings/preview?keep=KEPT'
for want in '/order/REDACTED"' '/order/REDACTED/done"' '/en/order/REDACTED"' '/en/order/REDACTED/done?keep=KEPT' \
  '/order/REDACTED/review' '/confirm/REDACTED"' '/en/confirm/REDACTED' '/invoice/REDACTED' '//order//REDACTED' \
  '/login?keep=NEXT' '/account/orders?keep=ACC' '/_/orders/REDACTED/cancel?lang=en' '/_/confirm/REDACTED' '/_/review/REDACTED?lang=en'; do
  has "access log: $want" "$access" "$want"
done
for want in '/order/REDACTED"' '/en/confirm/REDACTED' '/_/orders/REDACTED/cancel' '/_/confirm/REDACTED' \
  '/api/orders/REDACTED/cancel' '/_/review/REDACTED"' '/api/orders/REDACTED/reviews' '/api/orders/REDACTED/invoice' '/api/confirm/REDACTED' '/api/admin/orders/12'; do
  has "error log: $want" "$errors" "$want"
done
if leak=$(grep -E "$secret|$phone" <<<"$log"); then bad "log e token/q nai" "$(head -n 3 <<<"$leak" | cut -c1-300)"; else ok "log e token/q nai"; fi

# --- run 2: loopback = Cloudflare; HSTS env na dile choto (staging) ---
unset HSTS_MAX_AGE
export CF_IP_RANGES="192.0.2.0/24 127.0.0.1/32"
start "$tmp/upstream.log" "$tmp/upstream"
upstream=$last
wait_up "$upstream" "$tmp/upstream.log" "http://127.0.0.1:$api/"
start_proxy "$tmp/proxy2.log"
spoof[7]='CF-Connecting-IP: 203.0.113.9'
s=$(req "$shop" / "${spoof[@]}")
has "shop: Cloudflare theke CF-Connecting-IP" "$s" "web real=203.0.113.9 client= auth=;"
has "api: Cloudflare theke CF-Connecting-IP" "$(req "$apid" / "${spoof[@]}")" "api real=203.0.113.9 client= auth=;"
header_is "HSTS default choto" "$s" strict-transport-security "max-age=300"
kill "$proxy"; wait "$proxy" 2>/dev/null || true

# --- run 3: Caddyfile.local (make https) er log e o token/q na ---
export LOCAL_SHOP_HOSTS=$shop LOCAL_API="127.0.0.1:$api"
for want in 127.0.0.1:8081 'https_port 8443'; do
  grep -qF "$want" "$src_local" || bad "Caddyfile.local e $want nai (test er sed milbe na)"
done
awk '!done && $0 == "{" { print; print "  admin off"; done = 1; next } { print }' "$src_local" |
  sed -e "s#127\.0\.0\.1:8081#127.0.0.1:$web#g" -e "s#https_port 8443#https_port $lhttps#" >"$tmp/Caddyfile.local"
start "$tmp/local.log" "$tmp/Caddyfile.local"
proxy=$last
wait_up "$proxy" "$tmp/local.log" -k --resolve "$shop:$lhttps:127.0.0.1" "https://$shop:$lhttps/"
port=$lhttps # Caddy er nijer CA, tai -k
has "local: shop er preview request Jaspr e jay" "$(req "$shop" "/_/preview?$q" -k "${cookie[@]}")" "web real=127.0.0.1"
has "local: BFF er Location browser pay" "$(req "$shop" "/_/confirm/$secret" -k -X POST)" "/confirm/$secret"
kill "$upstream"; wait "$upstream" 2>/dev/null || true
has "local: upstream down e 502" "$(req "$shop" "/_/preview?$q" -k "${cookie[@]}")" " 502"
has "local: token path down e 502" "$(req "$shop" "/en/order/$secret/done" -k)" " 502"
has "local: admin /api token path down e 502" "$(req admin.localhost "/api/confirm/$secret" -k)" " 502"
kill "$proxy"; wait "$proxy" 2>/dev/null || true # log flush
log=$(cat "$tmp/local.log")
has "local access log: preview request ache" "$(grep -F '"logger":"http.log.access' <<<"$log" || true)" '/_/preview?keep=KEPT'
has "local error log: 502 ache" "$(grep -F '"logger":"http.log.error' <<<"$log" || true)" '/_/preview?keep=KEPT'
has "local access log: token path mask" "$(grep -F '"logger":"http.log.access' <<<"$log" || true)" '/_/confirm/REDACTED'
has "local error log: shop token path mask" "$(grep -F '"logger":"http.log.error' <<<"$log" || true)" '/en/order/REDACTED/done'
has "local error log: admin /api token path mask" "$(grep -F '"logger":"http.log.error' <<<"$log" || true)" '/api/confirm/REDACTED'
if leak=$(grep -E "$secret|$phone" <<<"$log"); then bad "local log e token/q nai" "$(head -n 3 <<<"$leak" | cut -c1-300)"; else ok "local log e token/q nai"; fi

[ $fail -eq 0 ] && echo "caddy test: ok"
exit $fail
