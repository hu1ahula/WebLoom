#Requires -Version 7.4
# Bootstrap before the launcher has parsed any YAML. Give the compiler only
# the system and Go toolchain settings it needs, never the full caller env.
param(
    [Parameter(Mandatory)][string]$OutputPath,
    [ValidateSet('.', './test/kafka-e2e')][string]$Package = '.'
)
$ErrorActionPreference = 'Stop'
$build = [Diagnostics.ProcessStartInfo]::new((Get-Command go -CommandType Application | Select-Object -First 1).Source)
$build.WorkingDirectory = $PSScriptRoot
$build.UseShellExecute = $false
foreach ($key in @($build.Environment.Keys)) {
    if ($key -notmatch '^(PATH|PATHEXT|SYSTEMROOT|WINDIR|COMSPEC|USERPROFILE|HOMEDRIVE|HOMEPATH|APPDATA|LOCALAPPDATA|HOME|TMPDIR|TEMP|TMP|LANG|LC_ALL|XDG_CACHE_HOME|XDG_CONFIG_HOME|GOROOT|GOPATH|GOCACHE|GOMODCACHE|GOPROXY|GOSUMDB|GONOSUMDB|GOPRIVATE|GONOPROXY|GOTOOLCHAIN|GOENV|GOFLAGS|CGO_ENABLED|CC|CXX|SSL_CERT_FILE|SSL_CERT_DIR|HTTPS?_PROXY|NO_PROXY)$') {
        [void]$build.Environment.Remove($key)
    }
}
foreach ($arg in @('build','-o',$OutputPath,$Package)) { $build.ArgumentList.Add($arg) }
$compiler = [Diagnostics.Process]::Start($build)
try {
    $compiler.WaitForExit()
    if ($compiler.ExitCode -ne 0) { throw '编译启动程序失败' }
} finally {
    $compiler.Dispose()
}
