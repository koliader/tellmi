#!/usr/bin/env bash
# Run from the deploy/k8s/ directory. Assumes minikube profile "tellmi" is running.
#
# App images (koliader/tellmi-users, tellmi-posts, tellmi-gateway) are pulled
# from Docker Hub (imagePullPolicy defaults to IfNotPresent). If you prefer
# locally built images, build them into minikube first via:
#   eval $(minikube -p tellmi docker-env)
#   docker build -f services/Dockerfile --build-arg SERVICE=users -t koliader/tellmi-users:v0.1.0 .
#   docker build -f services/Dockerfile --build-arg SERVICE=posts -t koliader/tellmi-posts:v0.1.0 .
#   docker build -f services/Dockerfile --build-arg SERVICE=gateway --target service -t koliader/tellmi-gateway:v0.1.0 .
# The client builds from its own directory instead, since it needs nothing from
# the repo root:
#   docker build -t koliader/tellmi-client:v0.1.0 web
# For a fast first run, pre-load the public images from host docker:
#   minikube -p tellmi image load postgres:16-alpine rabbitmq:4.3.4-management-alpine \
#     grafana/grafana:11.6.0 prom/prometheus:v3.6.0 grafana/tempo:2.7.1 \
#     grafana/loki:3.6.0 otel/opentelemetry-collector-contrib:0.131.0
set -euo pipefail

# Resolve paths relative to this script's location and to the repo root
# (two levels up, from deploy/k8s/), so it works no matter which
# directory you call it from.
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

# Wait for a deployment to become Available, polling up to TIMEOUT seconds.
# First-run image pulls (or slow registries) can take a few minutes, so the
# timeout is generous; the script fails only if readiness is never reached.
wait_for_avail() {
  local dep="$1"
  local timeout="${2:-300}"
  local deadline=$((SECONDS + timeout))
  while ! kubectl wait --for=condition=available --timeout=5s "deployment/$dep" >/dev/null 2>&1; do
    if ((SECONDS >= deadline)); then
      echo "ERROR: deployment/$dep not available within ${timeout}s"
      kubectl get pods -l "app=${dep%-microservice}" 2>/dev/null || kubectl get pods 2>/dev/null | grep "$dep" || true
      return 1
    fi
    echo "  waiting for deployment/$dep..."
    sleep 5
  done
  echo "  deployment/$dep available"
}

# Secrets (users-pg-secret, users-secret, posts-pg-secret, posts-secret) are
# declared inline in the manifests via stringData (no base64 needed).
# The JWT signing key is the exception: it is generated here on the first run and
# kept afterwards, so issued tokens stay valid and the key never enters git.
if [ -z "$(kubectl get secret token-secret --ignore-not-found -o name)" ]; then
  echo "==> Generating the JWT signing key"
  token_key="$(openssl rand -base64 32)"
  kubectl create secret generic token-secret --from-literal=TOKEN_KEY="$token_key"
fi

echo "==> Migration ConfigMaps"
kubectl create configmap users-migrations-config --from-file="$REPO_ROOT/services/users/internal/store/db/migration" --dry-run=client -o yaml | kubectl apply -f -
kubectl create configmap posts-migrations-config --from-file="$REPO_ROOT/services/posts/internal/store/db/migration" --dry-run=client -o yaml | kubectl apply -f -

echo "==> Observability ConfigMaps (adjust source paths if your layout differs)"
OBS_ROOT="$REPO_ROOT/deploy/observability"
kubectl create configmap otel-collector-config --from-file="$OBS_ROOT/configs/otel-collector/config.yaml" --dry-run=client -o yaml | kubectl apply -f -
kubectl create configmap prometheus-config       --from-file="$OBS_ROOT/configs/prometheus/prometheus.yml" --dry-run=client -o yaml | kubectl apply -f -
kubectl create configmap tempo-config             --from-file="$OBS_ROOT/configs/tempo/config.yaml"         --dry-run=client -o yaml | kubectl apply -f -
kubectl create configmap loki-config              --from-file="$OBS_ROOT/configs/loki/config.yaml"           --dry-run=client -o yaml | kubectl apply -f -
kubectl create configmap rabbitmq-config           --from-file="$OBS_ROOT/configs/rabbitmq/rabbitmq.conf"     --dry-run=client -o yaml | kubectl apply -f -
kubectl create configmap grafana-provisioning \
  --from-file=datasources.yml="$OBS_ROOT/grafana/provisioning/datasources/datasources.yml" \
  --from-file=dashboards.yml="$OBS_ROOT/grafana/provisioning/dashboards/dashboards.yml" \
  --dry-run=client -o yaml | kubectl apply -f -
kubectl create configmap grafana-dashboards        --from-file="$OBS_ROOT/grafana/dashboards"                 --dry-run=client -o yaml | kubectl apply -f -

echo "==> Databases first, wait for them to be ready"
kubectl apply -f "$SCRIPT_DIR/02-users-postgres.yaml"
kubectl apply -f "$SCRIPT_DIR/04-posts-postgres.yaml"
wait_for_avail users-postgres
wait_for_avail posts-postgres

echo "==> Environment: RabbitMQ + observability + redis, wait for them to be ready"
kubectl apply -f "$SCRIPT_DIR/06-observability.yaml"
kubectl apply -f "$SCRIPT_DIR/07-redis.yaml"
for dep in rabbitmq grafana prometheus tempo loki otel-collector redis redisinsight; do
  wait_for_avail "$dep"
done

echo "==> App services (initContainers will run migrations now that DBs are up; RabbitMQ is already available)"
kubectl apply -f "$SCRIPT_DIR/01-users.yaml"
kubectl apply -f "$SCRIPT_DIR/03-posts.yaml"
kubectl apply -f "$SCRIPT_DIR/05-gateway.yaml"
wait_for_avail users-microservice
wait_for_avail posts-microservice
wait_for_avail tellmi-gateway

# The client before the ingress, and only once the gateway is available: the
# ingress routes /api at the gateway, so a client published first would be handed
# traffic the gateway cannot answer yet.
echo "==> Web client"
kubectl apply -f "$SCRIPT_DIR/08-client.yaml"
wait_for_avail tellmi-client

# Last of all, because it fronts everything above. Two Ingress objects on purpose:
# `rewrite-target` is per-Ingress, so routing /api through the gateway with the
# prefix stripped cannot share an Ingress with the pass-through web route. See
# 09-ingress.yaml for exactly what goes wrong when it does.
echo "==> Ingress (one origin: /api -> gateway, / -> client)"
if ! kubectl get ingressclass nginx >/dev/null 2>&1; then
  echo "  nginx IngressClass missing; enabling the minikube ingress addon"
  minikube -p tellmi addons enable ingress
  # The controller needs a moment before it admits Ingress objects. Without this
  # wait the apply below succeeds and the routes silently do nothing.
  for _ in $(seq 1 30); do
    kubectl get pods -n ingress-nginx \
      -l app.kubernetes.io/component=controller --no-headers 2>/dev/null \
      | grep -q Running && break
    sleep 5
  done
fi
kubectl apply -f "$SCRIPT_DIR/09-ingress.yaml"

INGRESS_PORT="$(kubectl get svc -n ingress-nginx ingress-nginx-controller \
  -o jsonpath='{.spec.ports[?(@.name=="http")].nodePort}' 2>/dev/null || true)"

echo "==> Done. Check status with: kubectl get pods -w"
echo "==> Single origin -- this is what a tunnel should point at:"
echo "      http://$(minikube -p tellmi ip):${INGRESS_PORT:-<ingress nodePort>}"
echo "==> Direct, bypassing ingress:"
echo "      minikube -p tellmi service client-service   # web only"
echo "      minikube -p tellmi service gateway-service  # API only"
