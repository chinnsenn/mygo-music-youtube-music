$ErrorActionPreference = 'Stop'
# 所有路径、资源、协议和归档校验由同一个无依赖 Node 入口执行。
$Node = (Get-Command node -ErrorAction Stop).Source
& $Node (Join-Path $PSScriptRoot 'build-plugin.mjs') @args
exit $LASTEXITCODE
