# Installs the built .eap on a camera and starts it. The camera and account come from the file .env
# in this folder (never committed):
#   CAMERA=10.0.0.48
#   CAMERA_USER=root
#   CAMERA_PASS=...
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
if (-not (Test-Path .env)) { throw 'Create .env first (see .env.example)' }
$cfg = @{}
Get-Content .env | Where-Object { $_ -match '^\s*([A-Z_]+)\s*=\s*(.*)$' } | ForEach-Object { $cfg[$Matches[1]] = $Matches[2].Trim() }
$eap = Get-ChildItem acap -Filter *.eap | Sort-Object LastWriteTime | Select-Object -Last 1
if (-not $eap) { throw 'No .eap found. Run .\build.ps1 first' }
$auth = "$($cfg.CAMERA_USER):$($cfg.CAMERA_PASS)"
$base = "https://$($cfg.CAMERA)/axis-cgi/applications"

Write-Host "Installing $($eap.Name) on $($cfg.CAMERA)"
curl.exe -sS -k --anyauth -u $auth -F "packfil=@$($eap.FullName)" "$base/upload.cgi"
curl.exe -sS -k --anyauth -u $auth "$base/control.cgi?action=start&package=cameravms"
Write-Host ''
Write-Host "Open https://$($cfg.CAMERA)/local/cameravms/index.html"
