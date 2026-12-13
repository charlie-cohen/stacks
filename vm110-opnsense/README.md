# VM 110 OPNsense

The network router. OPNsense handles WAN-to-LAN routing, firewall rules, VLANs, and the WireGuard server for remote access.

## Hardware

QEMU VM on Proxmox node1: 4 vCPU, 4 GiB RAM, 16 GB disk, q35 machine type, seabios, VirtIO network and disk.

## Interfaces

| Interface | VLAN | IP | Role |
| --- | --- | --- | --- |
| WAN | - | dynamic (CGNAT) | ISP connection |
| LAN (OPT1) | - | <lan-gateway>/24 | Main LAN: Proxmox, servers |
| VLAN 20 (OPT2) | 20 | <vlan20-gateway>/24 | Services VLAN |
| VLAN 30 (OPT3) | 30 | <vlan30-gateway>/24 | IoT VLAN |
| VLAN 40 (OPT4) | 40 | <vlan40-gateway>/24 | Lab VLAN |
| WireGuard (OPT5) | - | <wireguard-gateway>/24 | Remote access |

## Routing

All LXC containers and VMs on node1 use <lan-gateway> as their default gateway. VLAN interfaces are tagged on vmbr0. The WireGuard server publishes a tunnel endpoint for remote devices to join the <wireguard-subnet> network.

## Notes

- SSH is not enabled on the LAN interface by default.
- Firewall rules control inter-VLAN traffic; the lab VLAN (40) is isolated from the main LAN.
- OPNsense manages DHCP for all VLANs.
