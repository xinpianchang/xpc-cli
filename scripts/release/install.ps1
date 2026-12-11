# 新片场 CLI（xpc）安装：Windows PowerShell。在解压后的目录里运行
#   powershell -ExecutionPolicy Bypass -File install.ps1
# 安装 xpc.exe 到 %USERPROFILE%\.local\bin，并把 Skill 装到 Claude Code 与 Codex 的 Skill 目录。不会登录。
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot
if (-not [Environment]::Is64BitOperatingSystem) { throw "只支持 64 位 Windows" }
$dest = Join-Path $env:USERPROFILE ".local\bin"
New-Item -ItemType Directory -Force -Path $dest | Out-Null
Copy-Item "bin\xpc-windows-amd64.exe" (Join-Path $dest "xpc.exe") -Force

$claudeBase = if ($env:CLAUDE_CONFIG_DIR) { $env:CLAUDE_CONFIG_DIR } else { Join-Path $env:USERPROFILE ".claude" }
foreach ($d in @((Join-Path $claudeBase "skills"), (Join-Path $env:USERPROFILE ".agents\skills"))) {
  New-Item -ItemType Directory -Force -Path $d | Out-Null
  Remove-Item -Recurse -Force (Join-Path $d "xinpianchang") -ErrorAction SilentlyContinue
  Copy-Item -Recurse "skills\xinpianchang" (Join-Path $d "xinpianchang")
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($userPath -notlike "*$dest*") {
  [Environment]::SetEnvironmentVariable("Path", "$userPath;$dest", "User")
  Write-Host "已把 $dest 加入用户 PATH；新开的终端生效，当前会话可用完整路径 $dest\xpc.exe"
}
& (Join-Path $dest "xpc.exe") --version
Write-Host "下一步：运行  xpc auth login --begin  ，按提示在浏览器里授权。"
