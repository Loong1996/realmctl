#!/bin/sh
# Start only inside the disposable, internal-network Docker fixture.
set -eu
test -f /.dockerenv && test "$REALMCTL_QEMU_FIXTURE" = isolated && test -d /guest/boot
test -f /tmp/front.pub && test -f /tmp/ix.pub
umask 077
install -d -m 0700 /guest/root/.ssh
install -m 0600 /tmp/ix.pub /guest/root/.ssh/authorized_keys
ssh-keygen -q -N '' -t ed25519 -f /guest/etc/ssh/ssh_host_ed25519_key
ssh-keygen -q -N '' -t ed25519 -f /tmp/front-host
usermod -p '*' node
install -d -m 0700 -o node -g node /home/node/.ssh
install -m 0600 -o node -g node /tmp/front.pub /home/node/.ssh/authorized_keys
cat >/tmp/sshd-front.conf <<'CFG'
ListenAddress 0.0.0.0
Port 2222
HostKey /tmp/front-host
PidFile /tmp/front-sshd.pid
AllowUsers node
PasswordAuthentication no
KbdInteractiveAuthentication no
AllowAgentForwarding no
AllowTcpForwarding local
PermitOpen 127.0.0.1:2223
PermitTTY no
MaxSessions 0
UseDNS no
CFG
# Optional isolated test only. Each VM starts with independent random
# credentials. No password is passed on a command line or written to a log.
if test "${REALMCTL_LAB_PASSWORD:-0}" = 1; then
    node -e 'process.stdout.write(require("node:crypto").randomBytes(24).toString("hex"))' > /tmp/front-login
    node -e 'process.stdout.write(require("node:crypto").randomBytes(24).toString("hex"))' > /tmp/ix-login
    { printf 'node:'; cat /tmp/front-login; printf '\n'; } | chpasswd
    { printf 'root:'; cat /tmp/ix-login; printf '\n'; } | chroot /guest /usr/sbin/chpasswd
    sed -i 's/^PasswordAuthentication no/PasswordAuthentication yes/' /tmp/sshd-front.conf
    printf 'PasswordAuthentication yes\nPermitRootLogin yes\n' >/guest/etc/ssh/sshd_config.d/00-test.conf
fi
if test "${REALMCTL_LAB_NO_FORWARD:-0}" = 1; then
    printf 'AllowTcpForwarding no\n' >/guest/etc/ssh/sshd_config.d/00-block.conf
fi
/usr/sbin/sshd -f /tmp/sshd-front.conf
truncate -s 2400M /tmp/disk.ext4
mkfs.ext4 -Fq -L LAB -d /guest /tmp/disk.ext4
exec qemu-system-aarch64 -accel tcg -cpu max -machine virt -smp 2 -m 1024 \
  -nographic -no-reboot -kernel /guest/boot/vmlinuz-* -initrd /guest/boot/initrd.img-* \
  -append 'console=ttyAMA0 root=/dev/vda rw rootwait loglevel=4 systemd.show_status=1' \
  -drive if=none,id=hd,format=raw,file=/tmp/disk.ext4 -device virtio-blk-device,drive=hd \
  -device virtio-rng-device -netdev user,id=nic,restrict=on,hostfwd=tcp:127.0.0.1:2223-:22 \
  -device virtio-net-device,netdev=nic
