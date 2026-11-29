#!/usr/bin/env bash
# Server er firewall (13.3): 80/443 shudhu Cloudflare er range theke (na hole WAF ar DDoS shurokkha edano jay),
# SSH khola kintu ufw limit ar shudhu key diye. Range /etc/shop/caddy.env er CF_IP_RANGES (Caddy er trusted_proxies
# er sathe ek file). Range bodlale abar chalao.
#   sudo bash infra/server/firewall.sh      ufw ar sshd bosay (ager ufw rule muche notun kore)
#   bash infra/server/firewall.sh --check   shudhu range jachai (root lage na)
set -euo pipefail
env=${CADDY_ENV:-/etc/shop/caddy.env}
die() { echo "firewall: $*" >&2; exit 1; }

[ -r "$env" ] || die "$env pora jay na"
ranges=$(sed -n 's/^CF_IP_RANGES=//p' "$env" | tail -n 1 | tr -d "\"'")
read -r -a list <<<"$ranges" || true
[ ${#list[@]} -gt 0 ] || die "CF_IP_RANGES khali ($env)"
v4='^([0-9]{1,3}\.){3}[0-9]{1,3}/([0-9]{1,2})$' v6='^[0-9a-fA-F]*:[0-9a-fA-F:]*/([0-9]{1,3})$'
for r in "${list[@]}"; do
  # prefix er shima: 0.0.0.0/0 ba tar kachakachi dile firewall thaka na thaka ek. Cloudflare er shobcheye boro /13, /29.
  if [[ $r =~ $v4 ]]; then
    len=${BASH_REMATCH[2]}
    { [ "$len" -ge 8 ] && [ "$len" -le 32 ]; } || die "IPv4 prefix /8 theke /32: $r"
  elif [[ $r =~ $v6 ]]; then
    len=${BASH_REMATCH[1]}
    { [ "$len" -ge 16 ] && [ "$len" -le 128 ]; } || die "IPv6 prefix /16 theke /128: $r"
  else
    die "CIDR na: $r"
  fi
done
[ "${1:-}" != --check ] || exit 0
[ $# -eq 0 ] || die "argument: --check ba kichu na"
[ "$(id -u)" = 0 ] || die "root lagbe (sudo)"

# lockout pahara: je login diye admin kaj kore tar key na thakle password bondho korbo na
admin=${SUDO_USER:-root}
keys="$(getent passwd "$admin" | cut -d: -f6)/.ssh/authorized_keys"
grep -qE '^[^#]*(ssh|ecdsa|sk)-' "$keys" 2>/dev/null ||
  die "$admin er SSH key nai ($keys): age key dao, na hole server e ar dhuka jabe na"

# sshd te prothom man jite, tai 00- (cloud-init er 50- file password on rakhte pare)
mkdir -p /run/sshd
printf 'PasswordAuthentication no\nKbdInteractiveAuthentication no\n' >/etc/ssh/sshd_config.d/00-shop.conf
sshd -t
eff=$(sshd -T)
grep -qx 'passwordauthentication no' <<<"$eff" || die "sshd e password login ekhono on: /etc/ssh/sshd_config dekho"
systemctl try-reload-or-restart ssh
mapfile -t ports < <(sed -n 's/^port //p' <<<"$eff")

ufw --force reset >/dev/null
ufw default deny incoming >/dev/null
ufw default allow outgoing >/dev/null
for p in "${ports[@]}"; do ufw limit "$p/tcp" >/dev/null; done # SSH age, tarpor enable
for r in "${list[@]}"; do ufw allow proto tcp from "$r" to any port 80,443 >/dev/null; done
ufw --force enable >/dev/null
ufw status verbose
