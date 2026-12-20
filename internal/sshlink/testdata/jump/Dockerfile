# Local arm64 validation only. No host keys or target data in the image.
FROM node:24-bookworm-slim AS base
ENV DEBIAN_FRONTEND=noninteractive
RUN mkdir -p /etc/ssl/certs && \
    node -e 'process.stdout.write(require("node:tls").rootCertificates.join("\n")+"\n")' >/etc/ssl/certs/ca-certificates.crt && \
    sed -i 's|http://deb.debian.org/|https://deb.debian.org/|g' /etc/apt/sources.list.d/debian.sources && \
    apt-get -o Acquire::Retries=3 update && \
    apt-get install -y --no-install-recommends ca-certificates openssh-server openssh-client iproute2 python3 && \
    rm -f /etc/ssh/ssh_host_* && mkdir -p /run/sshd

FROM base AS ix
RUN test "$(dpkg --print-architecture)" = arm64 && \
    apt-get install -y --no-install-recommends dbus systemd-sysv nftables iptables initramfs-tools gzip util-linux && \
    printf 'COMPRESS=gzip\n' >/etc/initramfs-tools/conf.d/compress && \
    apt-get install -y --no-install-recommends linux-image-arm64 && \
    rm -rf /var/lib/apt/lists/* && rm -f /etc/ssh/ssh_host_* && \
    printf 'realmctl-disposable-ix\n' >/etc/hostname && : >/etc/machine-id && \
    printf '[Match]\nName=en* eth*\n[Network]\nAddress=10.0.2.15/24\nGateway=10.0.2.2\nIPv6AcceptRA=no\n' >/etc/systemd/network/10-lab.network && \
    systemctl enable systemd-networkd.service ssh.service && systemctl mask systemd-networkd-wait-online.service && \
    echo virtio_net >/etc/modules-load.d/virtio.conf && \
    printf 'PasswordAuthentication no\nPermitRootLogin prohibit-password\nAllowTcpForwarding local\nPermitOpen 127.0.0.1:8688\nUseDNS no\n' >/etc/ssh/sshd_config.d/lab.conf

FROM base AS lab
RUN apt-get install -y --no-install-recommends qemu-system-arm qemu-utils e2fsprogs curl && rm -rf /var/lib/apt/lists/*
COPY --from=ix / /guest
