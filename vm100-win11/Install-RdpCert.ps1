<#
.SYNOPSIS
  Gives this PC's Remote Desktop a publicly trusted Let's Encrypt certificate
  for a DNS name, renewed automatically.

.DESCRIPTION
  Run once, in PowerShell as Administrator, from the folder that holds this
  script and Set-RdpCert.ps1.
  - Installs simple-acme (the maintained successor of win-acme) and its
    Cloudflare DNS plugin into C:\Program Files\simple-acme, after checking
    their SHA-256 hashes.
  - Asks for a Cloudflare API token (typed or pasted by you, never echoed) and
    keeps it in simple-acme's encrypted secret store.
  - Requests a certificate for -HostName with a DNS-01 challenge, stores it in
    LocalMachine\My and runs Set-RdpCert.ps1 to bind it to RDP.
  - simple-acme's scheduled task renews it about every 55 days and reruns
    Set-RdpCert.ps1, so the binding follows each new certificate.
  - Makes sure Network Level Authentication is required.
  Safe to rerun: it reuses what is already installed.

.PARAMETER AllowFrom
  Optional list of subnets (CIDR) allowed to reach RDP. Scopes the built-in
  "Remote Desktop" Windows Firewall rules to them; everything else is refused.

.PARAMETER HostName
  The DNS name you will type in the Remote Desktop client, e.g. win11.lan.example.com.
  It must be in a Cloudflare zone the token can edit.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File .\Install-RdpCert.ps1 -HostName win11.lan.example.com
  powershell -ExecutionPolicy Bypass -File .\Install-RdpCert.ps1 -HostName win11.lan.example.com -AllowFrom 10.0.0.0/24,10.0.1.0/24
#>
param(
    [Parameter(Mandatory = $true)]
    [string]$HostName,
    [string]$VaultKey = 'cloudflare-dns',
    # Optional: only accept RDP from these networks (Windows Firewall), e.g. LAN + VPN subnets.
    [string[]]$AllowFrom
)
$ErrorActionPreference = 'Stop'

$principal = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run this from PowerShell opened with "Run as administrator".'
}

# Pinned release. Hashes checked 2026-12-04 against simple-acme.com/download.
$version  = 'v2.4.1'
$base     = "https://github.com/simple-acme/simple-acme/releases/download/$version"
$packages = @(
    @{ File = 'simple-acme.v2.4.1.2444.win-x64.pluggable.zip';    Sha256 = '5D5E9FF6A7CD49DA1578B48EE376446289D31CCAE01A342D81B26914551E1264' },
    @{ File = 'plugin.validation.dns.cloudflare.v2.4.1.2444.zip'; Sha256 = 'A077C43537711A795D444494C5396F9BBBBAC70A252FDFE2D978483A1CDC9C10' }
)
$installDir = Join-Path $env:ProgramFiles 'simple-acme'
$wacs       = Join-Path $installDir 'wacs.exe'
$hookDir    = Join-Path $installDir 'Scripts'
$hook       = Join-Path $hookDir 'Set-RdpCert.ps1'

# 1. Install simple-acme + Cloudflare plugin (admin-only folder, so the SYSTEM
#    renewal task never loads files a normal user could change).
if (-not (Test-Path $wacs) -or -not (Test-Path (Join-Path $installDir 'PKISharp.WACS.Plugins.ValidationPlugins.Cloudflare.dll'))) {
    Write-Host "Installing simple-acme $version to $installDir"
    New-Item -ItemType Directory -Force -Path $installDir | Out-Null
    $tmp = Join-Path $env:TEMP "simple-acme-$version"
    New-Item -ItemType Directory -Force -Path $tmp | Out-Null
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    foreach ($p in $packages) {
        $zip = Join-Path $tmp $p.File
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$($p.File)" -OutFile $zip
        $hash = (Get-FileHash -Algorithm SHA256 $zip).Hash
        if ($hash -ne $p.Sha256) { throw "Hash mismatch for $($p.File): $hash" }
        Expand-Archive -Path $zip -DestinationPath $installDir -Force
    }
    Get-ChildItem $installDir -Recurse -File | Unblock-File
    Remove-Item $tmp -Recurse -Force
}

# 2. Install the RDP hook next to wacs.exe.
New-Item -ItemType Directory -Force -Path $hookDir | Out-Null
Copy-Item -Force (Join-Path $PSScriptRoot 'Set-RdpCert.ps1') $hook
Unblock-File $hook

# 3. Store the Cloudflare token in simple-acme's encrypted secret store.
Write-Host ''
Write-Host "Paste the Cloudflare API token for this PC (Zone:Read + DNS:Edit). Leave empty to keep the one already stored as '$VaultKey'."
$secure = Read-Host -AsSecureString 'Token'
$bstr   = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
try {
    $plain = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr)
    if ($plain) {
        # --vaultkey takes the full vault URI; a bare name is rejected (but still exits 0).
        $out = & $wacs --vaultstore --vaultkey "vault://json/$VaultKey" --vaultsecret $plain 2>&1 | Out-String
        if ($LASTEXITCODE -ne 0 -or $out -match 'Argument --vault|\[EROR\]|error') { throw "simple-acme could not store the token:`n$out" }
        Write-Host "Token stored as vault://json/$VaultKey"
    }
} finally {
    [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr)
    Remove-Variable plain -ErrorAction SilentlyContinue
}

# 4. Issue the certificate, bind it to RDP and create the renewal.
& $wacs --source manual --host $HostName `
    --validationmode dns-01 --validation cloudflare --cloudflareapitoken "vault://json/$VaultKey" `
    --store certificatestore --certificatestore My `
    --installation script --script $hook --scriptparameters '{CertThumbprint}' `
    --accepttos
if ($LASTEXITCODE -ne 0) { throw 'simple-acme did not finish; see the log above.' }

# 5. Make sure the renewal task exists.
& $wacs --setuptaskscheduler
if ($LASTEXITCODE -ne 0) { Write-Warning 'Could not confirm the renewal scheduled task.' }

# 6. Require Network Level Authentication (sign-in happens before a session starts).
$ts = Get-CimInstance -Namespace root\cimv2\TerminalServices -ClassName Win32_TSGeneralSetting -Filter "TerminalName='RDP-Tcp'"
if ($ts.UserAuthenticationRequired -ne 1) {
    Invoke-CimMethod -InputObject $ts -MethodName SetUserAuthenticationRequired -Arguments @{ UserAuthenticationRequired = 1 } | Out-Null
}

# 7. Optionally limit who can reach RDP (built-in "Remote Desktop" rule group).
# (powershell -File passes "a,b,c" as one string, so split it here.)
$AllowFrom = @($AllowFrom -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })
if ($AllowFrom.Count -gt 0) {
    Get-NetFirewallRule -Group '@FirewallAPI.dll,-28752' | Set-NetFirewallRule -RemoteAddress $AllowFrom
}

# 8. Report.
$ts   = Get-CimInstance -Namespace root\cimv2\TerminalServices -ClassName Win32_TSGeneralSetting -Filter "TerminalName='RDP-Tcp'"
$cert = Get-Item "Cert:\LocalMachine\My\$($ts.SSLCertificateSHA1Hash)" -ErrorAction SilentlyContinue
$task = Get-ScheduledTask -TaskPath '\' -ErrorAction SilentlyContinue | Where-Object { $_.TaskName -like '*acme*' }
Write-Host ''
Write-Host "RDP certificate : $($cert.Subject)  issued by $($cert.Issuer)"
Write-Host "Valid until     : $($cert.NotAfter)"
Write-Host "NLA required    : $([bool]$ts.UserAuthenticationRequired)"
Write-Host "Renewal task    : $(($task | Select-Object -First 1).TaskName)"
$scope = (Get-NetFirewallRule -Group '@FirewallAPI.dll,-28752' | Where-Object Enabled -eq 'True' | Get-NetFirewallAddressFilter | Select-Object -First 1).RemoteAddress
Write-Host "RDP allowed from: $($scope -join ', ')"
