#!/bin/bash
# Loosebox: network = "offline" (runs as root, once, at box creation; the unit
# it installs runs at every boot and before every session).
#
# Lima has no network-less VM — host→guest SSH rides the user-mode network — so
# "offline" is enforced inside the guest: nftables rejects every outbound packet
# except to the Lima gateway subnet (the Mac at host.lima.internal, DNS), and the
# box user's blanket sudo grant is removed so the agent cannot undo it. The
# scoped sudoers entries for `systemctl restart loosebox-*.service` stay: they
# are the launcher's only root need and each unit is idempotent.
#
# Lockdown waits for the end-of-provisioning marker so toolchains and agents can
# still download during the first boot (and on `rebuild`, which recreates the VM).
set -euo pipefail

install -d -m 0755 /etc/loosebox

cat >/etc/loosebox/offline.nft <<'NFT_EOF'
table inet loosebox_offline {
  chain output {
    type filter hook output priority 0; policy drop;
    oifname "lo" accept
    ct state established,related accept
    ip daddr 192.168.5.0/24 accept
    reject
  }
  chain forward {
    type filter hook forward priority 0; policy drop;
  }
}
NFT_EOF

cat >/opt/loosebox/bin/loosebox-offline <<'OFFLINE_EOF'
#!/bin/bash
# usage: loosebox-offline   (root; reads /etc/loosebox/offline.conf)
set -euo pipefail
# shellcheck disable=SC1091
. /etc/loosebox/offline.conf

# Wait for this boot's provisioning to finish (the last user-mode step writes
# the current boot_id), up to 15 minutes; a rebuild that hangs stays online
# only until then. A stale marker from a previous boot or a golden clone does
# not count.
boot_id=$(cat /proc/sys/kernel/random/boot_id)
deadline=$((SECONDS + 900))
until grep -qsx "$boot_id" /home/*/.loosebox/provisioned; do
  if ((SECONDS >= deadline)); then
    echo "loosebox-offline: provisioning marker not seen after 900s; locking down anyway" >&2
    break
  fi
  sleep 3
done

nft delete table inet loosebox_offline 2>/dev/null || true
nft -f /etc/loosebox/offline.nft

# Remove the blanket sudo grant and the root-equivalent groups (docker);
# keep the scoped loosebox-* restart entries. Installed by drop-privileges.sh.
/opt/loosebox/bin/loosebox-drop-privileges

echo "loosebox-offline: egress rejected (except 192.168.5.0/24); sudo grant removed"
OFFLINE_EOF
chmod 0755 /opt/loosebox/bin/loosebox-offline

cat >/etc/systemd/system/loosebox-offline.service <<'EOF2'
[Unit]
# Restarted before every session; systemd's default 5-starts-per-10s limit would refuse the 6th.
StartLimitIntervalSec=0
# Ordered after provisioning, not inside multi-user.target: a oneshot wanted by
# multi-user.target blocks that target until it exits, cloud-final.service (which
# runs the provision scripts that write the marker this script waits for) is
# ordered after multi-user.target, and the boot deadlocks for the 900 s fallback.
# cloud-init.target is ordered after both, so the marker is already there.
After=network.target cloud-final.service
Description=Loosebox: offline mode (reject egress, drop sudo)

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/opt/loosebox/bin/loosebox-offline

[Install]
WantedBy=cloud-init.target
EOF2

cat >/etc/sudoers.d/loosebox-offline <<'EOF3'
ALL ALL=(root) NOPASSWD: /usr/bin/systemctl restart loosebox-offline.service
EOF3
chmod 0440 /etc/sudoers.d/loosebox-offline

systemctl daemon-reload
systemctl disable loosebox-offline.service >/dev/null 2>&1 || true
systemctl enable loosebox-offline.service >/dev/null 2>&1
# Start without waiting: on first boot this blocks until provisioning is done.
systemctl start --no-block loosebox-offline.service
echo "[loosebox] offline mode installed (applies once provisioning finishes)"
