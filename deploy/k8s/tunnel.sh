#!/usr/bin/env bash
#
# Paste a local URL, get a public https URL that tunnels to it.
#
#   ./tunnel.sh                  # prompts for the URL, defaulting to the cluster ingress
#   ./tunnel.sh http://localhost:3000
#
# Uses a Cloudflare *quick* tunnel: no account, no domain, no credentials. The
# public hostname is randomly assigned and changes on every run, which is why the
# client's next.config.ts has `*.trycloudflare.com` in allowedDevOrigins -- a fixed
# hostname cannot be listed in advance, and a hostname that is not listed fails
# quietly: the HTML still returns 200 while every dev asset and the HMR endpoint come
# back 403, leaving a page that renders and never hydrates.
#
# Point it at the ingress rather than a NodePort. The ingress serves the site and its
# API on one origin, and a quick tunnel forwards exactly one port -- so the ingress is
# what makes the whole app reachable through a single URL.
set -euo pipefail

INGRESS_NS="ingress-nginx"
INGRESS_SVC="ingress-nginx-controller"
MINIKUBE_PROFILE="tellmi"

die() { echo "error: $*" >&2; exit 1; }

# The ingress NodePort, discovered rather than hardcoded. Minikube reassigns
# NodePorts when a Service is recreated, so a hardcoded 31625 in a script is right
# only until the next apply.
discover_ingress_url() {
  command -v minikube >/dev/null 2>&1 || return 1
  minikube -p "$MINIKUBE_PROFILE" status 2>/dev/null | grep -q "host: Running" || return 1

  local port ip
  port="$(kubectl get svc -n "$INGRESS_NS" "$INGRESS_SVC" \
    -o jsonpath='{.spec.ports[?(@.name=="http")].nodePort}' 2>/dev/null || true)"
  [ -n "$port" ] || return 1
  ip="$(minikube -p "$MINIKUBE_PROFILE" ip 2>/dev/null || true)"
  [ -n "$ip" ] || return 1

  echo "http://$ip:$port"
}

# Accepts what a person would actually paste, and rejects the rest before a tunnel
# is opened. Trailing slashes are stripped because cloudflared would otherwise treat
# "http://host:3000/" and "http://host:3000" as different services and print a
# subtly wrong origin in its own output.
normalise() {
  local u="$1"
  u="${u%/}"
  [[ "$u" =~ ^https?:// ]] || u="http://$u"
  echo "$u"
}

DEFAULT_URL="$(discover_ingress_url || true)"

echo
echo "  Cloudflare quick tunnel"
echo
if [ -n "$DEFAULT_URL" ]; then
  echo "  Cluster ingress: $DEFAULT_URL"
else
  echo "  Cluster ingress: unavailable (is minikube '$MINIKUBE_PROFILE' running"
  echo "                    with the ingress addon enabled?)"
fi
echo

if [ $# -ge 1 ]; then
  TARGET="$(normalise "$1")"
  echo "  Target: $TARGET"
else
  # `|| true`: read exits non-zero on EOF, which under `set -e` would kill the
  # script instead of falling back to the default.
  printf '  URL to tunnel to [%s]: ' "${DEFAULT_URL:-http://localhost:3000}" >&2
  read -r ANSWER || ANSWER=""
  TARGET="$(normalise "${ANSWER:-${DEFAULT_URL:-http://localhost:3000}}")"
  echo "  Target: $TARGET"
fi

command -v cloudflared >/dev/null 2>&1 \
  || die "cloudflared is not on PATH (install: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/)"

# Checked before opening the tunnel, because a tunnel to an unreachable target
# produces a public URL that returns 502 for everything -- which looks like a
# tunnel problem and is not one.
#
# Any HTTP status counts as reachable. Only a refused connection, a DNS failure or
# a timeout means the target is not there, and a 404 still proves something answered:
# the app may legitimately have no route at "/".
CODE="$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 "$TARGET" 2>/dev/null || true)"
if [ -z "$CODE" ] || [ "$CODE" = "000" ]; then
  echo "  warning: nothing answered at $TARGET" >&2
  echo "           the tunnel will come up but serve 502 for every request." >&2
  printf '           Tunnel it anyway? [y/N] ' >&2
  read -r GO || GO=""
  case "$GO" in
    [yY]|[yY][eE][sS]) ;;
    *) die "aborted" ;;
  esac
else
  echo "  Reachable: HTTP $CODE"
fi

echo
echo "  Starting tunnel -- the public URL appears below and changes every run."
echo "  Ctrl-C to stop."
echo

# exec so cloudflared becomes this process: it then receives Ctrl-C directly and
# there is no wrapper left holding the terminal. Its banner is left intact, since
# that banner is the only place the assigned hostname is printed.
exec cloudflared tunnel \
  --no-autoupdate \
  --url "$TARGET"
