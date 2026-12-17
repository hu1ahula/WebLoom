#requires -Version 7.4
[CmdletBinding(DefaultParameterSetName='All')]
param(
    [string]$Config = (Join-Path $PSScriptRoot 'config/config.yaml'),
    [Parameter(ParameterSetName='All')]
    [Parameter(ParameterSetName='Control')]
    [Parameter(ParameterSetName='Sink')]
    [switch]$Check,
    [Parameter(ParameterSetName='Control')][switch]$ControlPlane,
    [Parameter(ParameterSetName='Sink')][switch]$DataSink,
    [Parameter(ParameterSetName='Migration')][switch]$Migrate
)
$ErrorActionPreference = 'Stop'
if (!(Test-Path -LiteralPath $Config -PathType Leaf)) {
    throw '未找到统一配置。请按 docs/operations.md 将原参数迁至 config/config.yaml，凭证放在同目录 .env。'
}
$path = (Resolve-Path -LiteralPath $Config).ProviderPath
$temp = [IO.Directory]::CreateTempSubdirectory('crawler-start-')
try {
    $launcher = Join-Path $temp.FullName $(if ($IsWindows) { 'launcher.exe' } else { 'launcher' })
    & (Join-Path $PSScriptRoot 'launcher/build.ps1') -OutputPath $launcher
    $flags = @('-root', $PSScriptRoot, '-config', $path)
    if ($Check) { $flags += '-check' }
    if ($ControlPlane) { $flags += '-control-plane' }
    if ($DataSink) { $flags += '-data-sink' }
    if ($Migrate) { $flags += '-migrate' }
    & $launcher @flags
    if ($LASTEXITCODE -ne 0) { throw '统一启动或配置检查失败，详见上方日志' }
} finally {
    # Only the executables created by this invocation live here.
    Remove-Item -LiteralPath $temp.FullName -Recurse -Force -ErrorAction SilentlyContinue
}
