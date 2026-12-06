# Tailscale gateway — publishes the private Rolebook MongoDB onto your Tailnet
# over raw TCP, so Mongo needs no public Railway TCP proxy. Mirrors the tabshare
# gateway, but forwards TCP (via socat) instead of HTTP (via Caddy).
#
#   you (on your Tailnet) ──TCP 27017──> tailscale serve --tcp ──> socat (localhost)
#                                                                    └─> mongodb.railway.internal:27017
#
# Pinned for reproducible builds. To upgrade, bump the tag to a newer release
# from https://github.com/tailscale/tailscale/releases and push — the watch path
# (deploy/tailscale-gateway/**) triggers a rebuild on Railway.
FROM tailscale/tailscale:v1.106.4

# socat bridges localhost -> mongodb.railway.internal. The tailscale image is
# Alpine-based, so apk is available at build time.
RUN apk add --no-cache socat

RUN mkdir -p /var/run/tailscale /var/lib/tailscale

COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh

ENTRYPOINT ["/entrypoint.sh"]
