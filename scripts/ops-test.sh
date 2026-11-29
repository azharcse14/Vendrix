#!/usr/bin/env bash
# infra/server ar infra/backup er local proman (13.3–13.7): duita OrbStack Ubuntu 24.04 machine (systemd shoho),
# R2 ar Cloudflare er jaygay local file storage ar fake API. Asol server/domain er proman eta na.
#   bash scripts/ops-test.sh [local|server|backup|deploy|all]   (default all; local = machine chhara)
# backup ar deploy er age server lage. Ek ekta dhap: OPS_KEEP=1 ... server, tarpor OPS_KEEP=1 OPS_REUSE=1 ... backup
# Lage (all): orb, go, openssl, internet (apt, wal-g). Machine vendrix-ops-a, -b shuru te muche notun banay,
# shesh e muche; OPS_KEEP=1 hole rakhe (machine e dhuke dekhte). Binary committed code (HEAD) theke.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
phase=${1:-all}
A=vendrix-ops-a B=vendrix-ops-b
fail=0
ok() { printf 'ok   %s\n' "$1"; }
bad() { printf 'FAIL %s\n' "$1"; [ $# -lt 2 ] || printf '%s\n' "$2" | sed 's/^/     /'; fail=1; }
yes_() { local n=$1 out; shift; if out=$("$@" 2>&1); then ok "$n"; else bad "$n" "$(tail -n 5 <<<"$out")"; fi; }
no_() { local n=$1 out; shift; if out=$("$@" 2>&1); then bad "$n (fail howa uchit)" "$(tail -n 3 <<<"$out")"; else ok "$n"; fi; }

# --- machine chhara: syntax ar pure logic ---
local_checks() {
  local f
  for f in "$root"/infra/server/*.sh "$root"/infra/backup/*.sh "$root"/scripts/ops-test*.sh; do
    [ -f "$f" ] || continue
    yes_ "syntax: ${f#"$root"/}" bash -n "$f"
  done

  local fw="$root/infra/server/firewall.sh" env
  env=$(mktemp)
  ranges() { printf 'CF_IP_RANGES=%s\n' "$1" >"$env"; CADDY_ENV=$env bash "$fw" --check; }
  yes_ "firewall --check: IPv4 ar IPv6 range" ranges "173.245.48.0/20 104.16.0.0/13 2400:cb00::/32 2a06:98c0::/29"
  yes_ "firewall --check: quote kora man" ranges '"173.245.48.0/20 103.21.244.0/22"'
  local r
  for r in "" "0.0.0.0/0" "::/0" "1.0.0.0/7" "2000::/3" "10.0.0.1" "10.0.0.0/33" "any" "173.245.48.0/20 bhul" '173.245.48.0/20;reboot'; do
    no_ "firewall --check: '$r' bad" ranges "$r"
  done
  rm -f "$env"

  # retention (13.7 item 2): <keep> ta notun tarikh thake; baki-r modhe shudhu cutoff (lock) er age gulo muche
  local b="$root/infra/backup/backup.sh"
  prune() { # $1 = keep, $2 = cutoff, $3 = naam er majher ongsho
    # shellcheck disable=SC2086
    printf 'shop-%s.dump.age\n' $3 | bash "$b" prune-list "$1" "$2" | sed 's/^shop-//; s/\.dump\.age$//' | sort | paste -sd' ' -
  }
  gives() { # $1 = naam, $2 = chai, baki = prune er arg
    local got
    if got=$(prune "$3" "$4" "$5" 2>&1) && [ "$got" = "$2" ]; then ok "$1"; else bad "$1" "chai: $2
pelam: $got"; fi
  }
  gives "prune: notun 2 tarikh thake" "2026-01-01-0200 2026-01-02-0200" 2 2026-06-01 \
    "2026-01-03-0200 2026-01-01-0200 2026-01-04-0200 2026-01-02-0200"
  gives "prune: ek dine duita file ek tarikh" "2026-01-01-0200" 2 2026-06-01 \
    "2026-01-01-0200 2026-01-02-0200 2026-01-02-1400 2026-01-03-0200"
  gives "prune: cutoff er notun kokhono na (bucket lock)" "2026-01-01-0200" 1 2026-01-02 \
    "2026-01-01-0200 2026-01-02-0200 2026-01-03-0200"
  gives "prune: keep er kom hole kichu na" "" 30 2026-06-01 "2026-01-01-0200 2026-01-02-0200"
  gives "prune: monthly" "2025-01 2025-02" 2 2025-12 "2025-01 2025-02 2025-03 2025-04"
  gives "prune: ochena naam muche na" "" 0 2030-01-01 "x 2026-01-01.bak 20260101"
}

# --- OrbStack machine ---
m() { local n=$1; shift; orb -m "$n" -u root "$@"; }
guest() { # $1 = machine, $2 = phase, baki = arg; output e FAIL thakle fail
  local n=$1; shift
  if ! m "$n" bash /root/src/scripts/ops-test-guest.sh "$@"; then fail=1; fi
}
push() { # repo er infra/ ar guest test machine e (machine Mac er file dekhe na)
  m "$1" mkdir -p /root/src
  COPYFILE_DISABLE=1 tar --no-xattrs -C "$root" -cf - infra scripts/ops-test-guest.sh | m "$1" tar -xf - -C /root/src
}
create() {
  orb delete -f "$1" >/dev/null 2>&1 || true
  orb create --isolated ubuntu:24.04 "$1" >/dev/null
  push "$1"
}
ip_of() { m "$1" bash -c "ip -4 -o addr show eth0 | awk '{split(\$4,a,\"/\"); print a[1]; exit}'"; }

build() { # committed code theke linux binary: working tree te onno kaj cholte pare
  local arch=arm64
  [ "$(uname -m)" = x86_64 ] && arch=amd64
  mkdir -p "$tmp/head" "$tmp/art/api" "$tmp/art/web" "$tmp/art/admin"
  git -C "$root" archive HEAD backend website packages | tar -xf - -C "$tmp/head"
  (cd "$tmp/head/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=$arch GOTOOLCHAIN="${GOTOOLCHAIN:-go1.27.4}" \
    go build -o "$tmp/art/api/shop-api" ./cmd/api)
  # asol Jaspr server binary (systemd hardening er niche Dart AOT chole kina); 3.13.7 (fvm) na thakle PATH er dart
  local dart="$HOME/fvm/versions/3.47.9/bin/dart"
  [ -x "$dart" ] || dart=dart
  local darch=$arch
  [ "$arch" = amd64 ] && darch=x64
  (cd "$tmp/head/website" && "$dart" pub get >/dev/null &&
    "$dart" compile exe --target-os=linux --target-arch="$darch" -Djaspr.flags.release=true \
      -o "$tmp/art/web/app" lib/main.server.dart >/dev/null)
  cp -R "$tmp/head/website/web" "$tmp/art/web/web"
  echo '<!doctype html><title>admin stub</title>' >"$tmp/art/admin/index.html"
  COPYFILE_DISABLE=1 tar --no-xattrs -C "$tmp/art" -czf "$tmp/release.tar.gz" api web admin
}

local_checks
if [ "$phase" != local ]; then
  tmp=$(mktemp -d)
  cleanup() {
    rm -rf "$tmp"
    [ "${OPS_KEEP:-}" = 1 ] || { orb delete -f $A >/dev/null 2>&1; orb delete -f $B >/dev/null 2>&1; } || true
  }
  trap cleanup EXIT
  if [ -z "${OPS_REUSE:-}" ]; then
    echo "--- build (HEAD $(git -C "$root" rev-parse --short HEAD))"
    build
    echo "--- machine: $A, $B (Ubuntu 24.04)"
    create $A
    create $B
    m $A bash -c 'cat >/root/release.tar.gz' <"$tmp/release.tar.gz"
  else
    push $A
    push $B
  fi
  a_ip=$(ip_of $A)
  b_ip=$(ip_of $B)
fi
if [ "$phase" = server ] || [ "$phase" = all ]; then
  echo "--- server: setup, systemd hardening, firewall (13.3, 13.4)"
  guest $A server
  guest $B probe-prep
  guest $A firewall "192.0.2.0/24"
  guest $B probe "$a_ip" closed
  guest $A firewall "192.0.2.0/24 $b_ip/32"
  guest $B probe "$a_ip" open
fi
if [ "$phase" = backup ] || [ "$phase" = all ]; then
  echo "--- backup (A), restore alada machine e (B) shudhu offline key diye (13.7)"
  guest $B keys
  walg_key=$(m $B cat /root/offline/walg.key)
  recipient=$(m $B age-keygen -y /root/offline/age.key)
  guest $A backup "$walg_key" "$recipient"
  m $A tar -C /var/backups -cf - shop | m $B tar -C /var/backups -xf -
  for f in pitr.time counts.pitr counts.latest; do m $A cat /root/$f | m $B bash -c "cat >/root/$f"; done
  guest $B restore
  guest $A walg-retention
fi

if [ "$phase" = deploy ] || [ "$phase" = all ]; then
  echo "--- deploy (13.6): prothom bar alada machine theke SSH diye, baki server e"
  m $B bash -c 'command -v ssh-keygen >/dev/null || { apt-get update -q && apt-get install -yq openssh-client; }
    [ -f /root/deploy.key ] || ssh-keygen -q -t ed25519 -N "" -f /root/deploy.key' >/dev/null
  guest $A deploy-prep "$(m $B cat /root/deploy.key.pub)"
  m $A cat /root/release.tar.gz | m $B bash -c 'cat >/root/release.tar.gz'
  guest $B ssh "$a_ip"
  guest $A deploy
fi

[ $fail -eq 0 ] && echo "ops test ($phase): ok"
exit $fail
