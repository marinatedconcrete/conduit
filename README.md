# Conduit

Conduit forwards TCP streams to one IPv4 address and port through one WireGuard peer.
The application controls TLS. Conduit copies the bytes in both directions.
A single target can serve many TLS hostnames. Restrict client access separately.

## Start the gateway

Mount the private key as a read-only file. Give UID 65532 or its group read access.
Use mode 0400 or 0440. The file must contain one canonical base64 encoding of 32 bytes.
One final LF is optional. Conduit rejects world access, group writes, execute bits and zero keys.
Set PEER_PUBLIC_KEY to the peer public key in the same encoding, without a newline.

```sh
conduit -listen 0.0.0.0:8443 -local 192.0.2.1 \
  -endpoint 198.51.100.1:51820 -peer-key "$PEER_PUBLIC_KEY" \
  -private-key-file /run/secrets/key -target 192.0.2.2:443 -mtu 1280
```

Only `-listen` and `-mtu` have defaults. The example shows both defaults.
Use decimal ports from 1 to 65535. Use an MTU from 576 to 65472 bytes.
Allow space for the outer UDP and WireGuard headers on the network path.
Use literal unicast IPv4 addresses. Only the listener accepts a wildcard or loopback address.
The local tunnel address and target must differ. The target supplies the only allowed /32.
The endpoint uses UDP on the host network. The target uses TCP inside the tunnel.
Conduit has no DNS resolver, proxy negotiation, inbound tunnel listener or control socket.

Restart the process to change settings. Invalid input, tunnel setup errors and bind errors cause a nonzero exit.
The process logs startup, shutdown and failure categories. It limits stream error messages to one per second.
A listening socket indicates local readiness. Use an application request to check the remote path.
Keep remote availability out of liveness checks.

## Run a container

The examples use Linux amd64. Replace the documentation addresses with your assigned values.
Configure the peer to route the local tunnel address back to Conduit.
Set `KEY_FILE` to the absolute path of your private key. Set `PEER_PUBLIC_KEY` to the remote public key.

### Docker

Use a key file owned by your non-root account with mode 0400.
This example uses Docker Engine on Linux with the host UID and GID.
Only local clients can reach the published port.

```sh
docker run -d --name conduit --user "$(id -u):$(id -g)" \
  --read-only --cap-drop ALL --security-opt no-new-privileges \
  --stop-timeout 30 -p 127.0.0.1:8443:8443 \
  --mount "type=bind,source=${KEY_FILE:?},target=/run/secrets/key,readonly" \
  ghcr.io/marinatedconcrete/conduit:v0.1.1 \
  -local 192.0.2.1 -endpoint 198.51.100.1:51820 \
  -peer-key "${PEER_PUBLIC_KEY:?}" -private-key-file /run/secrets/key \
  -target 192.0.2.2:443
```

### Kubernetes

Each release includes [conduit.yaml](https://github.com/marinatedconcrete/conduit/releases/download/v0.1.1/conduit.yaml).
It contains a single-replica Deployment and a ClusterIP Service. The image reference includes the release digest.
The Deployment uses the Recreate strategy so two pods do not share one WireGuard identity during an update.

Use a dedicated namespace. Apply your network policies before you start Conduit.
Allow TCP 8443 only from approved clients. Allow outbound UDP only to the peer endpoint.
The manifest leaves these site-specific rules to the operator.

```sh
kubectl create namespace conduit
kubectl -n conduit create secret generic conduit --from-file="key=${KEY_FILE:?}"
kubectl -n conduit create configmap conduit \
  --from-literal=LOCAL_IP=192.0.2.1 \
  --from-literal=PEER_ENDPOINT=198.51.100.1:51820 \
  --from-literal=PEER_PUBLIC_KEY="${PEER_PUBLIC_KEY:?}" \
  --from-literal=TARGET=192.0.2.2:443 \
  --from-literal=MTU=1280

version=v0.1.1
kubectl -n conduit apply -f "https://github.com/marinatedconcrete/conduit/releases/download/$version/conduit.yaml"
kubectl -n conduit rollout status deployment/conduit
```

Use `conduit.conduit.svc` on port 443 from other namespaces.
Map the original TLS hostname to the Service address for clients that verify the server certificate.
After a Secret or ConfigMap change, run `kubectl -n conduit rollout restart deployment/conduit`.
To upgrade, change `version` and repeat the apply and rollout commands.

### Verify HTTPS through the tunnel

For Kubernetes, run `kubectl -n conduit port-forward service/conduit 8443:443` in a separate terminal.
For Docker, use the published port directly.
Replace `app.example.com` with the original server hostname. This command preserves the hostname for TLS and HTTP.

```sh
curl --fail --show-error --max-time 20 \
  --connect-to app.example.com:443:127.0.0.1:8443 https://app.example.com/
```

## Connection limits

Conduit closes new connections above 64 concurrent streams.
Each connection has one tunnel dial with a 10-second timeout.
A failed dial closes the client. WireGuard manages handshakes and rekeying.
After a peer restart, new dials can fail until the next handshake.
Conduit never retries on the host network.

Backpressure slows the sender. A successful write in either direction restarts the five-minute idle timer.
There is no stream lifetime limit. A TCP half-close permits a response after the request ends.
A hard error closes both sides. SIGTERM and SIGINT stop accepts and cancel pending dials.
Active streams have 20 seconds to finish before Conduit closes them and the tunnel.

## Development

```sh
devcontainer up --workspace-folder .
devcontainer exec --workspace-folder . just format
devcontainer exec --workspace-folder . just check
devcontainer exec --workspace-folder . govulncheck ./...
```

Run `just build-image` and `just smoke` on the host with Docker Buildx.
Use `just build-image podman` and `just smoke podman` for rootless Podman.
The Linux amd64 image needs no capabilities, TUN device, service account, writable root or forwarding sysctl.
Restrict ingress to approved TCP clients. Restrict egress to the peer UDP endpoint.
Keep site addresses, credentials and deployment policies in the consumer project.

### Kubernetes end-to-end test

Run `just e2e` on a Linux amd64 host with Docker Buildx, Kind, kubectl, curl and jq.
Use a Buildx builder with the docker-container driver for OCI export.
Run `just e2e v0.1.1` to test the published manifest and image.
The CI workflow also accepts a release tag when you start it manually.

The test creates a disposable Kind cluster with a separate kubeconfig.
It applies the manifest in a namespace that enforces Restricted Pod Security.
A test pod runs the WireGuard peer, HTTPS server and client with temporary keys.
The client checks the certificate, tunnel source, outage recovery and active transfer during shutdown.
The script deletes the cluster on exit.

## Releases

Enable the organization release app before setting the repository variable `RELEASE_ENABLED` to `true`.
Release Please prepares the changelog and version PR on main pushes.
Merge the PR to create a release and publish `ghcr.io/marinatedconcrete/conduit:vX.Y.Z`.
Use the Release workflow on main with an existing release tag to retry publication.
The retry checks the published image labels and runs the smoke test by digest.
If the pull fails, the job rebuilds the release commit. The publisher refuses to replace a different image.
Limit registry writes to the publisher. Check pull access and pin the published digest before deployment.

## Dependency checks

Renovate uses the MC presets. Review all dependency PRs manually.
Renovate did not find newer WireGuard and gVisor pseudo-versions in the local lookup.
The weekly CI run also runs `just check-network`. It compares both pins with the latest WireGuard module and its gVisor requirement.
Review changes together. Run the race tests and vulnerability check before you update the pins.
