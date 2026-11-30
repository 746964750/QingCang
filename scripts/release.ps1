# 本地签名发布脚本：私钥只从本机 .keys/mygo-update.key 读取，不进入仓库。
# 用法：
#   powershell -ExecutionPolicy Bypass -File scripts/release.ps1 -NoUpload   # 只构建并生成更新清单
#   powershell -ExecutionPolicy Bypass -File scripts/release.ps1             # 构建并上传 GitHub draft release
param(
    [switch]$NoUpload
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

$keyPath = Join-Path $root ".keys\mygo-update.key"
if (-not (Test-Path $keyPath)) {
    throw "找不到更新私钥：$keyPath。先运行 npx mygo-cli keygen -o .keys"
}

$env:MYGO_UPDATER_PRIVATE_KEY = (Get-Content $keyPath -Raw).Trim()
if (-not $env:GH_TOKEN) {
    $env:GH_TOKEN = (gh auth token).Trim()
}

Write-Host "Building version $((Select-String -Path 'mygo.config.ts' -Pattern 'version: \"([^\"]+)\"').Matches.Groups[1].Value) ..."
if ($NoUpload) {
    bun run build
} else {
    bun run build -- -upload
}
