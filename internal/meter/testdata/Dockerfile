# Local fixture only. Build the regular and legacy targets separately.
FROM node:24-bookworm-slim AS regular
RUN mkdir -p /etc/ssl/certs && \
    node -e 'process.stdout.write(require("node:tls").rootCertificates.join("\n")+"\n")' > /etc/ssl/certs/ca-certificates.crt && \
    sed -i 's|http://deb.debian.org/|https://deb.debian.org/|g' /etc/apt/sources.list.d/debian.sources && \
    apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      nftables iproute2 iptables python3 ca-certificates && rm -rf /var/lib/apt/lists/*

FROM regular AS legacy
RUN update-alternatives --set iptables /usr/sbin/iptables-legacy && \
    update-alternatives --set ip6tables /usr/sbin/ip6tables-legacy && \
    mv /usr/sbin/nft /usr/sbin/nft-unavailable
