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
wg-tcp-gateway -listen 0.0.0.0:8443 -local 192.0.2.1 \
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
