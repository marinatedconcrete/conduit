#!/bin/bash
set -euo pipefail
umask 077
work=$(mktemp -d)
cluster="conduit-${work##*.}"
cluster=${cluster,,}
export KUBECONFIG="$work/kubeconfig"
export KIND_EXPERIMENTAL_PROVIDER=docker
cleanup() {
    if [[ -s $KUBECONFIG && $? != 0 ]]; then
        kubectl -n test get pods -o wide || true
        kubectl -n test get events --field-selector type=Warning || true
        kubectl -n test logs peer || true
        kubectl -n test logs deployment/conduit --pod-running-timeout=2s || true
    fi
    kind delete cluster --name "$cluster"
    rm -rf "$work"
}
trap cleanup EXIT

kind create cluster --name "$cluster" --wait 120s --kubeconfig "$KUBECONFIG"
kubectl create namespace test
kubectl label namespace test pod-security.kubernetes.io/enforce=restricted
k() { kubectl --namespace test --request-timeout=15s "$@"; }

docker buildx build --load -f Containerfile --target peer -t localhost/conduit-peer:test .
kind load docker-image --name "$cluster" localhost/conduit-peer:test
if [[ -n ${1:-} ]]; then
    [[ $1 =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
    curl -fsSL "https://github.com/marinatedconcrete/conduit/releases/download/$1/conduit.yaml" -o "$work/conduit.yaml"
else
    # Let the node resolve the imported image digest. Keep the release template unchanged.
    image=ghcr.io/marinatedconcrete/conduit:kind
    docker buildx build -f Containerfile --provenance=false --output "type=oci,dest=$work/image.tar" -t "$image" .
    kind load image-archive --name "$cluster" "$work/image.tar"
    node="$cluster-control-plane"
    digest=$(tar -xOf "$work/image.tar" index.json | jq -er '.manifests[0].digest')
    ref="${image%:*}@$digest"
    docker exec "$node" ctr -n k8s.io images tag --force "$image" "$ref"
    docker exec "$node" crictl inspecti "$ref" | jq -e '.status.repoDigests'
    ./scripts/manifest.sh v0.0.0 "$digest" > "$work/conduit.yaml"
fi

k apply -f deploy/peer.yaml
kubectl -n test wait --for=condition=Ready pod/peer --timeout=60s
k exec peer -- sh -c 'until test -f /tmp/ready; do sleep 1; done'
k exec peer -- cat /tmp/key > "$work/key"
k exec peer -- cat /tmp/config > "$work/config"
k create secret generic conduit --from-file="key=$work/key"
k create configmap conduit --from-env-file="$work/config"
k apply -f "$work/conduit.yaml"
kubectl -n test rollout status deployment/conduit --timeout=60s
pod=$(k get pods -l app.kubernetes.io/name=conduit -o jsonpath='{.items[0].metadata.name}')
ip=$(k get pod "$pod" -o jsonpath='{.status.podIP}')
printf "%s:8443\n" "$ip" | k exec -i peer -- sh -c "cat > /tmp/listener"
kubectl -n test logs -f "$pod" > "$work/log" &
logs=$!
timeout 100 kubectl -n test exec peer -- sh -c 'until test -f /tmp/draining; do sleep 1; done'
k scale deployment/conduit --replicas=0
kubectl -n test wait --for=jsonpath='{.status.phase}'=Succeeded pod/peer --timeout=30s
kubectl -n test wait --for=delete "pod/$pod" --timeout=35s
wait "$logs"
grep -F stopped "$work/log"
k logs peer > "$work/result"
cat "$work/result"
grep -qF 'active response drained' "$work/result"
