<#
.SYNOPSIS
  Script deploy otomatis ERP Farmasi ke VPS Hostinger (Ubuntu + Docker + Caddy HTTPS + WA Gateway).
  Dijalankan dari laptop Windows Anda sendiri — password/SSH key tidak pernah dibagikan ke mana pun.

.EXAMPLE
  .\deploy\deploy-vps.ps1 -VpsHost "root@123.45.67.89" -Domain "erp.domainanda.com"
  .\deploy\deploy-vps.ps1 -VpsHost "root@123.45.67.89" -Domain "erp.domainanda.com" -MigrateLocalDb:$false
#>

param(
    [Parameter(Mandatory = $true)]
    [string]$VpsHost,

    [Parameter(Mandatory = $true)]
    [string]$Domain,

    [bool]$MigrateLocalDb = $true,

    [string]$RemoteDir = "/opt/erp"
)

$ErrorActionPreference = "Stop"
$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$TmpDir = Join-Path $env:TEMP ("erp-deploy-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Path $TmpDir -Force | Out-Null

function Assert-Command($name) {
    if (-not (Get-Command $name -ErrorAction SilentlyContinue)) {
        throw "Perintah '$name' tidak ditemukan. Pastikan OpenSSH / tar bawaan Windows aktif."
    }
}

try {
    Assert-Command "ssh"
    Assert-Command "scp"
    Assert-Command "tar"

    Write-Host "=== 1. Mengemas source code dari $RepoRoot ===" -ForegroundColor Cyan
    $srcTar = Join-Path $TmpDir "erp-src.tar.gz"
    Push-Location $RepoRoot
    try {
        tar `
            --exclude="node_modules" `
            --exclude=".next" `
            --exclude="uploads" `
            -czf $srcTar backend frontend deploy docker-compose.yml
        if ($LASTEXITCODE -ne 0) { throw "Gagal membuat arsip source code." }
    } finally {
        Pop-Location
    }

    $dumpFile = Join-Path $TmpDir "erp.dump"
    $hasDump = $false
    if ($MigrateLocalDb) {
        $pgRunning = docker ps --filter "name=erp-farmasi-postgres-1" --format "{{.Names}}" 2>$null
        if ($pgRunning) {
            Write-Host "=== 2. Membuat dump database lokal (tanpa sesi WA) ===" -ForegroundColor Cyan
            cmd /c "docker exec erp-farmasi-postgres-1 pg_dump -U postgres -Fc --exclude-schema=wa_gateway erp_farmasi > `"$dumpFile`""
            if ($LASTEXITCODE -eq 0 -and (Get-Item $dumpFile).Length -gt 0) {
                $hasDump = $true
                Write-Host "    Dump siap: $([math]::Round((Get-Item $dumpFile).Length / 1MB, 2)) MB"
            } else {
                Write-Warning "Dump database gagal atau kosong, proses deploy lanjut tanpa dump."
            }
        } else {
            Write-Warning "Container erp-farmasi-postgres-1 tidak berjalan; melewati dump database lokal."
        }
    }

    $uploadsDir = Join-Path $RepoRoot "backend\uploads"
    $uploadsTar = Join-Path $TmpDir "erp-uploads.tar.gz"
    $hasUploads = $false
    if ($MigrateLocalDb -and (Test-Path $uploadsDir) -and ((Get-ChildItem $uploadsDir -Force | Measure-Object).Count -gt 0)) {
        Write-Host "=== 2b. Mengemas folder backend/uploads ===" -ForegroundColor Cyan
        tar -C $uploadsDir -czf $uploadsTar .
        if ($LASTEXITCODE -eq 0) { $hasUploads = $true }
    }

    Write-Host "=== 3. Mengunggah file ke $VpsHost (/tmp) ===" -ForegroundColor Cyan
    $filesToSend = @($srcTar)
    if ($hasDump) { $filesToSend += $dumpFile }
    if ($hasUploads) { $filesToSend += $uploadsTar }
    scp @filesToSend "${VpsHost}:/tmp/"
    if ($LASTEXITCODE -ne 0) { throw "Gagal upload file via scp." }

    Write-Host "=== 4. Menjalankan setup & Docker Compose di VPS ===" -ForegroundColor Cyan
    $hasDumpFlag = if ($hasDump) { "1" } else { "0" }
    $hasUploadsFlag = if ($hasUploads) { "1" } else { "0" }

    $remoteScript = @'
set -e
export DEBIAN_FRONTEND=noninteractive

if ! command -v docker >/dev/null 2>&1; then
  echo "[VPS] Menginstal Docker..."
  curl -fsSL https://get.docker.com | sh
fi

if command -v ufw >/dev/null 2>&1; then
  ufw allow OpenSSH || true
  ufw allow 80/tcp || true
  ufw allow 443 || true
fi

mkdir -p "__REMOTE_DIR__"
tar -xzf /tmp/erp-src.tar.gz -C "__REMOTE_DIR__"
rm -f /tmp/erp-src.tar.gz
cd "__REMOTE_DIR__"

if [ ! -f .env ]; then
  echo "[VPS] Membuat .env produksi untuk domain __DOMAIN__..."
  sh deploy/buat-env.sh "__DOMAIN__"
else
  echo "[VPS] .env sudah ada, memperbarui DOMAIN=__DOMAIN__..."
  sed -i "s|^DOMAIN=.*|DOMAIN=__DOMAIN__|" .env
fi

if [ "__HAS_DUMP__" = "1" ] && [ -f /tmp/erp.dump ]; then
  echo "[VPS] Menyalakan postgres dan memulihkan erp.dump..."
  docker compose up -d postgres
  for i in $(seq 1 30); do
    if docker compose exec -T postgres pg_isready -U postgres -d erp_farmasi >/dev/null 2>&1; then
      break
    fi
    sleep 2
  done
  docker compose exec -T postgres pg_restore -U postgres -d erp_farmasi --no-owner --clean --if-exists < /tmp/erp.dump || true
  rm -f /tmp/erp.dump
fi

if [ "__HAS_UPLOADS__" = "1" ] && [ -f /tmp/erp-uploads.tar.gz ]; then
  echo "[VPS] Memulihkan berkas uploads..."
  docker compose create backend
  mkdir -p /tmp/erp-uploads-unpack
  tar -xzf /tmp/erp-uploads.tar.gz -C /tmp/erp-uploads-unpack
  docker compose cp /tmp/erp-uploads-unpack/. backend:/app/uploads/
  rm -rf /tmp/erp-uploads-unpack /tmp/erp-uploads.tar.gz
fi

echo "[VPS] Build dan menyalakan seluruh layanan (postgres, backend, frontend, caddy, backup)..."
docker compose up -d --build
docker compose ps
'@
    $remoteScript = $remoteScript.Replace("__REMOTE_DIR__", $RemoteDir).Replace("__DOMAIN__", $Domain).Replace("__HAS_DUMP__", $hasDumpFlag).Replace("__HAS_UPLOADS__", $hasUploadsFlag)

    $remoteScriptLf = $remoteScript -replace "`r`n", "`n"
    $remoteScriptLf | ssh $VpsHost "bash -s"
    if ($LASTEXITCODE -ne 0) { throw "Proses deploy di VPS gagal." }

    Write-Host "`n=== SELESAI ===" -ForegroundColor Green
    Write-Host "Aplikasi Anda akan aktif di: https://$Domain" -ForegroundColor Green
    Write-Host "Langkah terakhir di browser:"
    Write-Host "  1. Login sebagai admin/owner (setup Authenticator jika diminta)."
    Write-Host "  2. Buka Pengaturan > Persetujuan & WhatsApp > Sambungan WhatsApp -> Tampilkan QR lalu scan."
}
finally {
    if (Test-Path $TmpDir) {
        Remove-Item -Recurse -Force $TmpDir -ErrorAction SilentlyContinue
    }
}
