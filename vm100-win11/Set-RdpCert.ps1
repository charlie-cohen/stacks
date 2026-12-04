<#
.SYNOPSIS
  Points the Windows Remote Desktop listener at a certificate in LocalMachine\My.

.DESCRIPTION
  simple-acme runs this after every issue and renewal, passing the new thumbprint.
  1. Gives NETWORK SERVICE (the account Remote Desktop Services runs as) read
     access to the certificate's private key. Without it, RDP silently falls
     back to its self-signed certificate.
  2. Sets SSLCertificateSHA1Hash on the RDP-Tcp listener through WMI, the
     supported way to choose the RDP certificate. New connections use it at once.

.EXAMPLE
  .\Set-RdpCert.ps1 -Thumbprint 0123456789ABCDEF0123456789ABCDEF01234567
#>
param(
    [Parameter(Mandatory = $true, Position = 0)]
    [string]$Thumbprint
)
$ErrorActionPreference = 'Stop'

$cert = Get-Item "Cert:\LocalMachine\My\$Thumbprint"
if (-not $cert.HasPrivateKey) { throw "Certificate $Thumbprint has no private key." }

# Find the private key file (CNG or legacy CryptoAPI) and grant NETWORK SERVICE read.
$rsa = [System.Security.Cryptography.X509Certificates.RSACertificateExtensions]::GetRSAPrivateKey($cert)
if ($rsa -is [System.Security.Cryptography.RSACng]) {
    $keyName = $rsa.Key.UniqueName
} else {
    $keyName = $rsa.CspKeyContainerInfo.UniqueKeyContainerName
}
$keyFile = @(
    (Join-Path $env:ProgramData "Microsoft\Crypto\Keys\$keyName"),
    (Join-Path $env:ProgramData "Microsoft\Crypto\RSA\MachineKeys\$keyName")
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $keyFile) { throw "Private key file for $Thumbprint not found." }
& icacls.exe $keyFile /grant '*S-1-5-20:(R)' | Out-Null   # S-1-5-20 = NETWORK SERVICE
if ($LASTEXITCODE -ne 0) { throw "icacls failed on $keyFile" }

# Point the RDP listener at the certificate.
$listener = Get-CimInstance -Namespace root\cimv2\TerminalServices -ClassName Win32_TSGeneralSetting -Filter "TerminalName='RDP-Tcp'"
Set-CimInstance -InputObject $listener -Property @{ SSLCertificateSHA1Hash = $Thumbprint }

$check = (Get-CimInstance -Namespace root\cimv2\TerminalServices -ClassName Win32_TSGeneralSetting -Filter "TerminalName='RDP-Tcp'").SSLCertificateSHA1Hash
if ($check -ne $Thumbprint) { throw "RDP listener still reports $check" }
Write-Output "RDP listener now uses $Thumbprint ($($cert.Subject), valid until $($cert.NotAfter))."
