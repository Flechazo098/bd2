#Requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet('dev', 'beta')][string]$Target,
    [ValidateSet('deploy', 'status', 'rollback')][string]$Action = 'deploy',
    [string]$SourceRoot = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path,
    [string]$ConfigPath = (Join-Path $PSScriptRoot 'deploy.local.json'),
    [string]$PatchFile,
    [switch]$BuildOnly,
    [switch]$Wait
)
$ErrorActionPreference = 'Stop'
if ($BuildOnly -and $Action -ne 'deploy') { throw 'BuildOnly requires the deploy action' }
if ($PatchFile) {
    if ($Target -ne 'dev' -or $Action -ne 'deploy') { throw 'Temporary source patches are restricted to dev deployments' }
    $PatchFile = (Resolve-Path -LiteralPath $PatchFile).Path
}
$settings = Get-Content -LiteralPath $ConfigPath -Raw | ConvertFrom-Json
$destination = $settings.targets.$Target
if (!$destination) { throw "Missing deployment target '$Target' in $ConfigPath" }
if ($destination.host -notmatch '^[a-zA-Z0-9_.-]+@[a-zA-Z0-9_.:-]+$') { throw 'Invalid SSH destination' }
if ($destination.hostScript -notmatch '^/[a-zA-Z0-9_./-]+$') { throw 'Invalid remote deployment script path' }
$keyPath = (Resolve-Path -LiteralPath $destination.identityFile).Path
$sshOptions = @('-o', 'BatchMode=yes', '-o', 'ConnectTimeout=10', '-i', $keyPath)
function Invoke-Ssh([string]$Command) {
    & ssh @sshOptions $destination.host $Command
    if ($LASTEXITCODE -ne 0) { throw "SSH command failed ($LASTEXITCODE)" }
}
if ($Action -ne 'deploy') {
    Invoke-Ssh "sudo $($destination.hostScript) --target $Target $Action"
    return
}
$SourceRoot = (Resolve-Path -LiteralPath $SourceRoot).Path
$paths = & git -C $SourceRoot -c core.quotepath=false ls-files --cached --others --exclude-standard
if ($LASTEXITCODE -ne 0) { throw 'Cannot enumerate local source files' }
$paths = @($paths | Where-Object {
    ($_ -match '^go/(cmd|internal|seed)/' -and $_ -notmatch '(^|/)(\.cache|logs|data)/' -and $_ -notmatch '_test\.go$') -or
    $_ -in @('go/go.mod', 'go/go.sum', 'Dockerfile.server', 'Dockerfile.server.dockerignore', 'tools/server/bd2-docker-entrypoint.sh', 'tools/server/bd2-host.sh', 'tools/server/compose.yaml') -or
    $_ -match '^schedules/'
})
$paths += @('versions.json', 'CHANGELOG.md', 'CHANGELOG.md.sig', 'UPDATE_FINGERPRINT.json')
$id = [Guid]::NewGuid().ToString('N')
$remote = "/tmp/bd2-deploy-$Target-$id"
$archive = Join-Path ([IO.Path]::GetTempPath()) "bd2-deploy-$id.tar.gz"
$runner = Join-Path ([IO.Path]::GetTempPath()) "bd2-deploy-$id.sh"
try {
    $stream = [IO.File]::Create($archive)
    $gzip = [IO.Compression.GZipStream]::new($stream, [IO.Compression.CompressionLevel]::Fastest, $false)
    $writer = [System.Formats.Tar.TarWriter]::new($gzip, $false)
    try {
        if ($PatchFile) {
            $entry = [System.Formats.Tar.PaxTarEntry]::new([System.Formats.Tar.TarEntryType]::RegularFile, '.bd2-deploy.patch')
            $entry.Mode = [IO.UnixFileMode]420
            $entry.DataStream = [IO.File]::OpenRead($PatchFile)
            try { $writer.WriteEntry($entry) } finally { $entry.DataStream.Dispose() }
        }
        foreach ($relative in ($paths | Sort-Object -Unique)) {
            if ($relative.Contains('..') -or [IO.Path]::IsPathRooted($relative)) { throw "Invalid source path: $relative" }
            $full = Join-Path $SourceRoot $relative
            if (!(Test-Path -LiteralPath $full -PathType Leaf)) { continue }
            if ((Get-Item -LiteralPath $full).LinkType) { throw "Source links are not allowed: $relative" }
            $entry = [System.Formats.Tar.PaxTarEntry]::new([System.Formats.Tar.TarEntryType]::RegularFile, $relative.Replace('\', '/'))
            $entry.Mode = [IO.UnixFileMode]420
            if ($relative.EndsWith('.sh')) {
                $unixText = [IO.File]::ReadAllText($full).Replace("`r`n", "`n")
                $entry.DataStream = [IO.MemoryStream]::new([Text.UTF8Encoding]::new($false).GetBytes($unixText))
            } else {
                $entry.DataStream = [IO.File]::OpenRead($full)
            }
            try { $writer.WriteEntry($entry) } finally { $entry.DataStream.Dispose() }
        }
    } finally { $writer.Dispose() }
    # Current uncommitted source; Linux shell newlines are normalized in the archive only.
    $script = @"
#!/bin/sh
set -eu
source_dir=$remote
log=$remote.log
result=$remote.result
cleanup() { code=`$?; printf '%s\n' "`$code" >"`$result"; rm -rf -- '$remote'; rm -f -- '$remote.tar.gz' '$remote.sh'; }
trap cleanup EXIT
trap 'exit 143' HUP INT TERM
mkdir -m 755 "`$source_dir"
tar -xzf '$remote.tar.gz' -C "`$source_dir"
if [ -f "`$source_dir/.bd2-deploy.patch" ]; then
    cd "`$source_dir"
    patch --batch --fuzz=0 -p1 < .bd2-deploy.patch
    rm .bd2-deploy.patch
fi
if [ '$([int]$BuildOnly.IsPresent)' = '1' ]; then
    docker build --quiet -f "`$source_dir/Dockerfile.server" "`$source_dir"
    exit
fi
sh "`$source_dir/tools/server/bd2-host.sh" --target $Target install "`$source_dir"
set +e
'$($destination.hostScript)' --target $Target deploy "`$source_dir"
code=`$?
printf '%s\n' "`$code" >"`$result"
exit "`$code"
"@
    [IO.File]::WriteAllText($runner, $script.Replace("`r", ''), [Text.UTF8Encoding]::new($false))
    & scp @sshOptions -q $archive "$($destination.host):$remote.tar.gz"
    if ($LASTEXITCODE -ne 0) { throw 'Source upload failed' }
    & scp @sshOptions -q $runner "$($destination.host):$remote.sh"
    if ($LASTEXITCODE -ne 0) { throw 'Deployment runner upload failed' }
    Invoke-Ssh "sudo sh -c 'nohup sh $remote.sh >$remote.log 2>&1 </dev/null & echo deployment_pid=`$!'"
    Write-Host "Temporary deployment started: $Target"
    Write-Host "Log: ssh $($destination.host) sudo tail -f $remote.log"
    if ($Wait) {
        $deadline = [DateTime]::UtcNow.AddMinutes(30)
        do {
            Start-Sleep -Seconds 5
            $state = & ssh @sshOptions $destination.host "sudo sh -c 'if test -f $remote.result; then cat $remote.result; else echo running; fi'"
            if ($LASTEXITCODE -ne 0) { throw 'Cannot read deployment state; deployment continues on the host' }
            if ($state -ne 'running') { break }
        } while ([DateTime]::UtcNow -lt $deadline)
        Invoke-Ssh "sudo tail -n 50 $remote.log"
        if ($state -eq 'running') { throw 'Deployment is still running; inspect the printed remote log' }
        if ($state -ne '0') { throw "Deployment failed ($state); remote log retained" }
        if (!$BuildOnly) { Invoke-Ssh "sudo $($destination.hostScript) --target $Target status" }
        Invoke-Ssh "sudo rm -f -- $remote.log $remote.result"
    }
} finally {
    [IO.File]::Delete($archive)
    [IO.File]::Delete($runner)
}
