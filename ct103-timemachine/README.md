# CT 103: Time Machine (Samba)

A small unprivileged Debian 13 LXC that gives Macs on the LAN a network Time Machine destination.

| | |
| --- | --- |
| Software | Samba with `vfs_fruit`, Avahi |
| Storage | Its own ZFS dataset on a 3-SSD raidz1 pool, mounted at `/srv/timemachine`. The mount point's size is a ZFS quota, so backups can't fill the pool |
| Access | LAN only, SMB3, one Samba user (`timemachine`) with no shell login |
| Discovery | Samba registers the share with Avahi, so it appears in Time Machine automatically |

## Why this design

- **Native on both sides:** Samba's own Time Machine support (`fruit:time machine`) and mDNS registration, no Docker or custom service files.
- **Can't fill the pool:** backups live on their own volume, so the cap is enforced by Proxmox. `fruit:time machine max size` sits a little below it so macOS deletes old snapshots first.
- **Tuned for sparsebundles:** the dataset uses `recordsize=1M` and `atime=off`, with the pool's compression on. Time Machine writes 8 MB band files, so large records cut overhead.
- **Not backed up twice:** the backup volume has `backup=0`, so Proxmox backups of the container skip it.

## Build

```bash
# On the Proxmox host
pct create 103 local:vztmpl/debian-13-standard_13.6-1_amd64.tar.zst \
  --hostname timemachine --unprivileged 1 --onboot 1 \
  --cores 1 --memory 1024 --swap 512 \
  --rootfs <pool>:8 \
  --mp0 <pool>:<cap-size-gb>,mp=/srv/timemachine,backup=0 \
  --net0 name=eth0,bridge=vmbr0,firewall=1,ip=<ct103-ip>/24,gw=<gateway-ip> \
  --features nesting=1 --tags backup\;samba --timezone <tz>
pct start 103
zfs set recordsize=1M atime=off <pool>/subvol-103-disk-1

# Inside the container
apt update && apt install -y samba avahi-daemon
useradd --system --no-create-home --shell /usr/sbin/nologin timemachine
chown timemachine:timemachine /srv/timemachine && chmod 700 /srv/timemachine
install -m 644 smb.conf /etc/samba/smb.conf
# then apply avahi-daemon.conf.snippet to /etc/avahi/avahi-daemon.conf
testparm -s
smbpasswd -a timemachine   # typed by the owner, never stored in this repo
systemctl enable --now smbd avahi-daemon
systemctl disable --now nmbd
```

## On the Mac

System Settings > General > Time Machine > Add Backup Disk, pick **TimeMachine on timemachine**, sign in as `timemachine`. Or from Terminal:

```bash
sudo tmutil setdestination -a 'smb://timemachine@<ct103-ip>/TimeMachine'
```
