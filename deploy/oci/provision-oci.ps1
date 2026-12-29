<#
  Retries provisioning an Always Free OCI VM until host capacity frees up for
  either VM.Standard.A1.Flex (1 OCPU / 6 GB RAM) or VM.Standard.E2.1.Micro
  (1/8 OCPU / 1 GB RAM), then attaches your reserved public IPv4.

  Requires an active OCI session (`oci session authenticate`) or API key config.
  Pass your own OCIDs via parameters or environment variables.
#>
param(
  [Parameter(Mandatory = $true)][string]$TenancyId,
  [Parameter(Mandatory = $true)][string]$SubnetId,
  [Parameter(Mandatory = $true)][string]$AvailabilityDomain,
  [Parameter(Mandatory = $true)][string]$NsgId,
  [Parameter(Mandatory = $true)][string]$ReservedIpId,
  [Parameter(Mandatory = $true)][string]$ReservedIp,
  [Parameter(Mandatory = $true)][string]$AmdImageId,
  [Parameter(Mandatory = $true)][string]$ArmImageId,
  [string]$OciExe = "C:\Program Files (x86)\Oracle\oci_cli\oci.exe",
  [string]$PubKeyPath = "$env:USERPROFILE\.ssh\id_ed25519.pub",
  [string]$DisplayName = "phleet-edge",
  [string]$Profile = "DEFAULT",
  [ValidateSet("security_token", "api_key")]
  [string]$Auth = "security_token",
  [int]$IntervalSec = 120,
  [int]$MaxAttempts = 60,
  [switch]$MicroOnly,
  [switch]$ArmOnly
)

$ErrorActionPreference = "Stop"
$authArgs = @("--profile", $Profile, "--no-retry")
if ($Auth -eq "security_token") { $authArgs += @("--auth", "security_token") }

$nsgf = Join-Path $env:TEMP "phleet-nsg-ids.json"
$shapef = Join-Path $env:TEMP "phleet-a1-shape.json"
ConvertTo-Json @($NsgId) -Compress | Set-Content -Path $nsgf -Encoding Ascii
@{ ocpus = 1; memoryInGBs = 6 } | ConvertTo-Json -Compress | Set-Content -Path $shapef -Encoding Ascii

function Attach-ReservedIP([string]$instanceId) {
  $vnics = (& $OciExe compute instance list-vnics --instance-id $instanceId @authArgs | ConvertFrom-Json).data
  $pips = (& $OciExe network private-ip list --vnic-id $vnics[0].id @authArgs | ConvertFrom-Json).data
  $pip = $pips | Where-Object { $_.'is-primary' } | Select-Object -First 1
  & $OciExe network public-ip update --public-ip-id $ReservedIpId --private-ip-id $pip.id @authArgs | Out-Null
  Write-Host "Attached Reserved IP $ReservedIp -> $($pip.'ip-address')" -ForegroundColor Green
}

try {
  for ($i = 1; $i -le $MaxAttempts; $i++) {
    $ts = Get-Date -Format "HH:mm:ss"
    $targets = @()
    if (-not $MicroOnly) { $targets += @{ shape = "VM.Standard.A1.Flex"; img = $ArmImageId; useShapeCfg = $true } }
    if (-not $ArmOnly)   { $targets += @{ shape = "VM.Standard.E2.1.Micro"; img = $AmdImageId; useShapeCfg = $false } }

    foreach ($tgt in $targets) {
      Write-Host "[$ts] Attempt $i/$MaxAttempts: trying $($tgt.shape)..."
      $cmdArgs = @(
        "compute", "instance", "launch",
        "--compartment-id", $TenancyId,
        "--availability-domain", $AvailabilityDomain,
        "--shape", $tgt.shape,
        "--display-name", $DisplayName,
        "--image-id", $tgt.img,
        "--subnet-id", $SubnetId,
        "--assign-public-ip", "false",
        "--nsg-ids", "file://$nsgf",
        "--ssh-authorized-keys-file", $PubKeyPath
      )
      if ($tgt.useShapeCfg) { $cmdArgs += @("--shape-config", "file://$shapef") }
      $cmdArgs += $authArgs

      $out = (& $OciExe @cmdArgs 2>&1)
      if ($LASTEXITCODE -eq 0) {
        $inst = ($out | ConvertFrom-Json).data
        Write-Host "SUCCESS! Launched $($tgt.shape): $($inst.id)" -ForegroundColor Green
        Start-Sleep -Seconds 45
        Attach-ReservedIP $inst.id
        Write-Host "DONE! Ready to deploy to $ReservedIp ($($tgt.shape))." -ForegroundColor Green
        exit 0
      }
      $msg = ($out | Out-String)
      if ($msg -match "Out of host capacity") {
        Write-Host "  Out of host capacity for $($tgt.shape)." -ForegroundColor Yellow
      } elseif ($msg -match "TooManyRequests") {
        Write-Host "  Rate limited (429); backing off extra 60s." -ForegroundColor Yellow
        Start-Sleep -Seconds 60
      } elseif ($msg -match "NotAuthenticated") {
        Write-Host "  Session expired! Re-run: & '$OciExe' session authenticate" -ForegroundColor Red
        exit 2
      } else {
        Write-Host "  Error: $msg" -ForegroundColor Red
      }
    }
    if ($i -lt $MaxAttempts) {
      Start-Sleep -Seconds $IntervalSec
    }
  }
  Write-Host "Exhausted $MaxAttempts attempts without finding capacity." -ForegroundColor Red
  exit 1
} finally {
  Remove-Item $nsgf, $shapef -ErrorAction SilentlyContinue
}
