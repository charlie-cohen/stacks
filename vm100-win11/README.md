# VM 100: Windows 11 (Remote Desktop with a trusted certificate)

A Windows 11 VM on Proxmox that I reach with Remote Desktop, at home and over WireGuard. Out of the box, RDP uses a self-signed certificate, so every client shows a "certificate couldn't be verified" prompt and you have to trust it blindly. This folder replaces that with a publicly trusted Let's Encrypt certificate for a private DNS name, renewed automatically.

| | |
| --- | --- |
| Name | `<win11-name>` (a name under a private subdomain, e.g. `win11.lan.example.com`) |
| Resolves | Only on the LAN and VPN, through an AdGuard Home DNS rewrite to the VM's address. No public DNS record |
| Certificate | Let's Encrypt, DNS-01 challenge through the Cloudflare API, so the VM is never exposed to the internet |
| ACME client | [simple-acme](https://simple-acme.com) (the maintained successor of win-acme), pinned version, hashes checked |
| Renewal | simple-acme's scheduled task (runs as SYSTEM, renews about every 55 days) re-runs the bind hook |
| Bind hook | `Set-RdpCert.ps1`: grants NETWORK SERVICE read on the key, sets the listener's certificate through WMI |
| Sign-in | Network Level Authentication required |
| Reachable from | Optional `-AllowFrom` scopes the built-in Remote Desktop firewall rules to the LAN and VPN subnets; the router also only passes 3389 from those networks |

## Why this design

- **Native on Windows:** the certificate lives in the machine store and is bound with the `Win32_TSGeneralSetting` WMI class, the supported way to choose the RDP certificate. No registry hacks, no proxy in front of RDP.
- **No exposure:** DNS-01 means nothing has to answer on port 80 or 443. RDP itself is only reachable on the LAN and through WireGuard.
- **Small blast radius:** a single-name certificate (not the LAN wildcard), and its own Cloudflare token used only by this VM, kept in simple-acme's encrypted store.
- **No trust-on-first-use:** clients check the name and the chain like any website, so a changed or spoofed certificate shows an error instead of a prompt people learn to click through.

## Setup

1. **DNS:** add an AdGuard Home DNS rewrite `<win11-name>` → `<vm100-ip>`. An exact rewrite wins over a `*.lan` wildcard.
2. **Cloudflare token:** My Profile → API Tokens → Create Token → Custom. Permissions `Zone / DNS / Edit` and `Zone / Zone / Read`; zone resources "All zones from an account" (simple-acme looks the zone up by name, so a single-zone filter doesn't work). Set an expiry.
3. **On the VM**, in PowerShell as Administrator, from a folder holding both scripts:

   ```powershell
   powershell -ExecutionPolicy Bypass -File .\Install-RdpCert.ps1 -HostName <win11-name> -AllowFrom <lan-cidr>,<trusted-cidr>,<vpn-cidr>
   ```

   Paste the token when asked (it isn't echoed). The script installs simple-acme, issues the certificate, binds it, creates the renewal task and prints a summary.
4. **Client:** connect to `<win11-name>`, not the IP. The certificate prompt is gone; any future prompt means something is wrong.

## Checks

```powershell
# Certificate the listener uses
(Get-CimInstance -Namespace root\cimv2\TerminalServices -ClassName Win32_TSGeneralSetting -Filter "TerminalName='RDP-Tcp'").SSLCertificateSHA1Hash
# Renewals and their next run
& "$env:ProgramFiles\simple-acme\wacs.exe" --list
# Force a renewal now (issues a new certificate and re-runs the hook)
& "$env:ProgramFiles\simple-acme\wacs.exe" --renew --force
```

If RDP falls back to the self-signed certificate, the System event log (source `TermDD` / `Schannel`) usually says the key can't be read; rerun `Set-RdpCert.ps1 <thumbprint>`.
