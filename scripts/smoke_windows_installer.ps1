[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$InstallerPath
)

$ErrorActionPreference = "Stop"
$PSNativeCommandUseErrorActionPreference = $true

$resolvedInstaller = (Resolve-Path -LiteralPath $InstallerPath).Path
$installDir = Join-Path $env:SystemDrive ("librikit-smoke-" + [System.Guid]::NewGuid().ToString("N").Substring(0, 8))
$uninstallRegPath = "HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\maybkLibriKit"

try {
    Write-Host "==> Running silent NSIS installer: $resolvedInstaller -> $installDir"
    $installProc = Start-Process -FilePath $resolvedInstaller -ArgumentList @("/S", "/D=$installDir") -Wait -PassThru
    if ($installProc.ExitCode -ne 0) {
        throw "NSIS silent install failed with exit code $($installProc.ExitCode)"
    }

    foreach ($file in @("librikit.exe", "uninstall.exe")) {
        $fullPath = Join-Path $installDir $file
        if (-not (Test-Path -LiteralPath $fullPath -PathType Leaf)) {
            throw "Expected installed file missing: $fullPath"
        }
    }

    $uninstProps = Get-ItemProperty -LiteralPath $uninstallRegPath -ErrorAction Stop
    if ($uninstProps.InstallLocation -ne $installDir -or [string]::IsNullOrWhiteSpace($uninstProps.DisplayVersion)) {
        throw "Expected InstallLocation='$installDir' and non-empty DisplayVersion on $uninstallRegPath"
    }
    if ($uninstProps.NoModify -ne 1 -or $uninstProps.NoRepair -ne 1) {
        throw "Expected NoModify=1 and NoRepair=1 on $uninstallRegPath"
    }

    Write-Host "==> Verifying NSIS upgrade removes leftover .old files and respects /WAITPID"
    $legacyBackup = Join-Path $installDir "librikit.exe.old"
    Set-Content -LiteralPath $legacyBackup -Value "leftover-backup" -Encoding Ascii
    $shellExe = (Get-Process -Id $PID).Path
    $waitTarget = Start-Process -FilePath $shellExe -ArgumentList @("-NoProfile", "-Command", "Start-Sleep -Milliseconds 600") -PassThru
    $upgradeProc = Start-Process -FilePath $resolvedInstaller -ArgumentList @("/S", "/WAITPID=$($waitTarget.Id)", "/D=$installDir") -Wait -PassThru
    if ($upgradeProc.ExitCode -ne 0) {
        throw "NSIS silent upgrade failed with exit code $($upgradeProc.ExitCode)"
    }
    if (-not $waitTarget.HasExited) {
        $waitTarget.WaitForExit(5000) | Out-Null
        throw "NSIS upgrade did not wait for /WAITPID process $($waitTarget.Id) to exit"
    }
    if (Test-Path -LiteralPath $legacyBackup) {
        throw "Expected leftover backup to be removed during upgrade: $legacyBackup"
    }
    $installedExe = Join-Path $installDir "librikit.exe"
    $runningFromSmoke = Get-Process -Name "librikit" -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $installedExe }
    if ($null -ne $runningFromSmoke) {
        throw "Silent NSIS upgrade must not launch GUI process: $installedExe"
    }
    $upgradeProps = Get-ItemProperty -LiteralPath $uninstallRegPath -ErrorAction Stop
    if ($upgradeProps.InstallLocation -ne $installDir -or [string]::IsNullOrWhiteSpace($upgradeProps.DisplayVersion)) {
        throw "Expected InstallLocation='$installDir' and non-empty DisplayVersion after upgrade on $uninstallRegPath"
    }

    $uninstaller = Join-Path $installDir "uninstall.exe"
    Write-Host "==> Running silent NSIS uninstaller: $uninstaller"
    $uninstallProc = Start-Process -FilePath $uninstaller -ArgumentList @("/S", "_?=$installDir") -Wait -PassThru
    if ($uninstallProc.ExitCode -ne 0) {
        throw "NSIS silent uninstall failed with exit code $($uninstallProc.ExitCode)"
    }

    if (Test-Path -LiteralPath $installedExe) {
        throw "Installed binary still exists after silent uninstall: $installedExe"
    }
    if (Test-Path -LiteralPath $uninstallRegPath) {
        throw "Uninstall registry key still exists after silent uninstall: $uninstallRegPath"
    }
}
finally {
    $ErrorActionPreference = "Continue"
    $PSNativeCommandUseErrorActionPreference = $false
    Get-Process -Name "librikit" -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -eq (Join-Path $installDir "librikit.exe") } |
        Stop-Process -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $installDir -Recurse -Force -ErrorAction SilentlyContinue
}
