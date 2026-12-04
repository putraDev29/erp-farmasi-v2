Set-Location "d:\project\erp-farmasi-v2\backend"
Write-Host "Building backend..."
go build -o farmasi-backend-v2.exe .
if ($LASTEXITCODE -eq 0) {
    Write-Host "Build OK. Restarting..."
    Stop-Process -Name "farmasi-backend-v2" -Force -ErrorAction SilentlyContinue
    Start-Sleep -Seconds 1
    Start-Process -FilePath "d:\project\erp-farmasi-v2\backend\farmasi-backend-v2.exe" -WorkingDirectory "d:\project\erp-farmasi-v2\backend"
    Write-Host "Backend restarted successfully."
} else {
    Write-Host "Build FAILED."
}
