# Beszel agent on the Proxmox host (node1)

The agent runs on the host itself, not in a container, because only the host sees the CPU
and NVMe sensors, the ZFS pool and both NVIDIA GPUs. It is a single static binary run by
systemd as an unprivileged `beszel` user.

## Install

1. In the hub: **Add system** → name `node1`, host `<node1-ip>`, port `45876`. Copy the
   public key (also in `beszel_data/id_ed25519.pub` on CT 106).
2. On node1, as root:
   ```sh
   curl -sL https://get.beszel.dev -o /tmp/install-agent.sh
   less /tmp/install-agent.sh            # read before running
   sh /tmp/install-agent.sh -p 45876 -k "<hub-public-key>"
   ```
3. Tune it with a drop-in (`systemctl edit beszel-agent`), then restart:
   ```ini
   [Service]
   # NVML lets idle GPUs drop to low power; nvidia-smi polling can keep them awake.
   Environment="GPU_COLLECTOR=nvml"
   # Show the ZFS pool and the containers' thin pool as extra disks.
   Environment="EXTRA_FILESYSTEMS=<zfs-pool-mountpoint>"
   # Let the sandboxed unit open the GPU device nodes.
   DeviceAllow=/dev/nvidiactl rw
   DeviceAllow=/dev/nvidia0 rw
   DeviceAllow=/dev/nvidia1 rw
   DeviceAllow=/dev/nvidia-uvm rw
   # SMART: raw disk access for SATA (SYS_RAWIO) and NVMe admin commands (SYS_ADMIN).
   AmbientCapabilities=CAP_SYS_RAWIO CAP_SYS_ADMIN
   CapabilityBoundingSet=CAP_SYS_RAWIO CAP_SYS_ADMIN
   DeviceAllow=/dev/sda r
   DeviceAllow=/dev/nvme0 r
   DeviceAllow=/dev/nvme0n1 r
   # ...one line per disk from `smartctl --scan`
   ```
   Also install `lm-sensors` for CPU and board temperatures. If
   `runuser -u beszel -- smartctl -H /dev/nvme0` still says permission denied, add the
   agent user to the `disk` group.

## Why port 45876 is safe

The hub connects to the agent over SSH and the agent only accepts the hub's key. The agent
reads metrics; it cannot run commands.
