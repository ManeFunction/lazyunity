# Installs or updates lazyunity on Windows:
#   irm https://lazyunity.dev/install.ps1 | iex
#
# Takes the latest GitHub release, verifies its SHA-256, puts lazyunity.exe into
# %LOCALAPPDATA%\Programs\lazyunity and adds that folder to the user's PATH.
# Set LAZYUNITY_INSTALL_DIR to use another folder, and LAZYUNITY_KEEP_PATH to leave the
# PATH alone, as lazyunity does when it updates itself.
#
# Works in Windows PowerShell 5.1 with the default Restricted policy, so it uses .NET
# in place of Expand-Archive and Get-FileHash, which come from script modules. Errors
# are thrown: `exit` would close the user's window.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # the progress bar makes 5.1 downloads very slow
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $releases = 'https://github.com/ManeFunction/lazyunity/releases'

    # the machine's own architecture: $env: shows the emulated one in an x64 shell on ARM
    $machine = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment').PROCESSOR_ARCHITECTURE
    $arch = switch ($machine) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw "lazyunity: there is no build for $machine" }
    }

    $dir = $env:LAZYUNITY_INSTALL_DIR
    if (-not $dir) { $dir = Join-Path $env:LOCALAPPDATA 'Programs\lazyunity' }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('lazyunity-' + [Guid]::NewGuid())
    New-Item -ItemType Directory $tmp | Out-Null

    try {
        # checksums.txt also names the archives, so the version comes from it
        $sums = Join-Path $tmp 'checksums.txt'
        Invoke-WebRequest -UseBasicParsing "$releases/latest/download/checksums.txt" -OutFile $sums
        $match = Get-Content $sums | Select-String "^([0-9a-f]{64})\s+(lazyunity_(.+)_windows_$arch\.zip)$" | Select-Object -First 1
        if (-not $match) { throw "lazyunity: the latest release has no build for windows $arch" }
        $want, $archive, $version = $match.Matches[0].Groups[1..3].Value

        Write-Host "Installing lazyunity $version (windows $arch) into $dir"
        $zip = Join-Path $tmp $archive
        Invoke-WebRequest -UseBasicParsing "$releases/download/v$version/$archive" -OutFile $zip
        $sha = [Security.Cryptography.SHA256]::Create()
        $got = [BitConverter]::ToString($sha.ComputeHash([IO.File]::ReadAllBytes($zip))) -replace '-'
        if ($got -ne $want) { throw "lazyunity: the checksum of $archive does not match, nothing was installed" }

        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $unpacked = Join-Path $tmp 'unpacked'
        [IO.Compression.ZipFile]::ExtractToDirectory($zip, $unpacked)

        New-Item -ItemType Directory -Force $dir | Out-Null
        $exe = Join-Path $dir 'lazyunity.exe'
        # Windows can't overwrite a running .exe, but it can rename one. The name is new
        # each time: an earlier old version may still run, and then it can't be removed.
        $old = "$exe.$([Guid]::NewGuid()).old"
        if (Test-Path $exe) { Move-Item $exe $old }
        try {
            Copy-Item (Join-Path $unpacked 'lazyunity.exe') $exe
        } catch {
            if (Test-Path $old) { Move-Item -Force $old $exe }
            throw
        }
        # the ones that still run stay; a later update removes them
        Get-ChildItem $dir -Filter 'lazyunity.exe*.old' | Remove-Item -Force -ErrorAction SilentlyContinue
    } finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }

    & $exe --version

    if (-not $env:LAZYUNITY_KEEP_PATH) {
        # read and written unexpanded, so entries such as %USERPROFILE%\bin stay as they are
        $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
        try {
            $path = [string]$key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
            $entries = @($path -split ';' | Where-Object { $_ })
            if ($entries -notcontains $dir) {
                $key.SetValue('Path', (($entries + $dir) -join ';'), 'ExpandString')
                # tells Windows that the environment changed, which a registry write doesn't
                [Environment]::SetEnvironmentVariable('LAZYUNITY_PATH_REFRESH', $null, 'User')
                Write-Host "Added $dir to your PATH. Other open terminals need a restart to see it."
            }
        } finally {
            $key.Close()
        }
        if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$env:Path;$dir" }
    }

    $found = (Get-Command lazyunity -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
    if ($found -and $found -ne $exe) { Write-Host "Another lazyunity comes first on your PATH: $found" }
}
