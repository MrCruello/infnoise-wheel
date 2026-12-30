# Installs the real Windows service and uses it like an administrator would.
# TEST MACHINES ONLY: with -FakeKey it puts a stand-in ftd2xx.dll in System32.
param([Parameter(Mandatory)][string]$Exe, [string]$FakeKey)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true

function Check($condition, $what) {
    if (-not $condition) { throw "FAILED: $what" }
    Write-Host "ok: $what"
}
function WaitFor($what, [scriptblock]$test, $seconds = 90) {
    $end = (Get-Date).AddSeconds($seconds)
    while (-not (& $test)) {
        if ((Get-Date) -gt $end) { throw "TIMED OUT: $what" }
        Start-Sleep -Milliseconds 300
    }
    Write-Host "ok: $what"
}

$data = "$env:ProgramData\InfnoiseWheel"
try {
    & $Exe install --public-port 18080 --admin-port 18081
    $service = Get-CimInstance Win32_Service -Filter "Name='InfnoiseWheel'"
    Check ($service.State -eq 'Running') 'the service runs'
    Check ($service.StartName -eq 'NT AUTHORITY\LocalService') 'it runs with few rights'
    Check ($service.StartMode -eq 'Auto') 'it starts with Windows'
    $others = (Get-Acl $data).Access.IdentityReference.Value | Where-Object { $_ -notmatch 'SYSTEM|Administrators|LOCAL SERVICE' }
    Check (-not $others) "other users cannot read the data ($others)"

    $public = 'http://127.0.0.1:18080'; $admin = 'http://127.0.0.1:18081'
    $code = (Get-Content "$data\setup-code.txt").Trim()
    $login = Invoke-RestMethod "$admin/api/setup" -Method Post -ContentType application/json -SessionVariable s `
        -Body (@{ code = $code; password = 'correct horse' } | ConvertTo-Json)
    $post = { param($path, $body) Invoke-RestMethod "$admin/api/$path" -Method Post -ContentType application/json -WebSession $s -Headers @{ 'X-CSRF-Token' = $login.csrf } -Body ($body | ConvertTo-Json) }
    & $post names @{ names = @('Ana', 'Bob') } | Out-Null
    & $post settings @{ spinSeconds = 2; showNist = $true } | Out-Null

    # Without a driver or key, draws fall back to Windows and say so.
    & $post spin @{} | Out-Null
    WaitFor 'a draw without a key finishes' { (Invoke-RestMethod "$public/api/state").winners.Count -eq 1 }
    Check ((Invoke-RestMethod "$public/api/state").winners[0].source -eq 'fallback') 'it is marked as not drawn by the TRNG'

    & $post settings @{ hideFallback = $true } | Out-Null
    $state = Invoke-RestMethod "$public/api/state"
    Check ($state.winners[0].source -eq '' -and $state.source -eq '' -and $null -eq $state.nist) 'the public page can stay silent about computer draws'
    Check ((Invoke-RestMethod "$admin/api/state" -WebSession $s).winners[0].source -eq 'fallback') 'the administrator still sees the real source'
    & $post settings @{ hideFallback = $false; requireKey = $true } | Out-Null
    $refused = try { & $post spin @{} | Out-Null; $false } catch { $_.ErrorDetails.Message -match 'no_trng' }
    Check $refused 'draws without a key can be refused'
    Check ((Invoke-RestMethod "$public/api/state").winners.Count -eq 1) 'a refused draw adds no winner'

    if ($FakeKey) {
        & $Exe stop
        Copy-Item $FakeKey "$env:SystemRoot\System32\ftd2xx.dll"
        & $Exe start
        WaitFor 'the key is found and healthy' { (Invoke-RestMethod "$public/api/state").key -eq 'healthy' }
        $login = Invoke-RestMethod "$admin/api/login" -Method Post -ContentType application/json -SessionVariable s -Body '{"password":"correct horse"}'
        $state = Invoke-RestMethod "$admin/api/state" -WebSession $s
        Check ($state.status.serial -eq 'FAKE0001') 'the right device was opened'
        & $post spin @{} | Out-Null
        WaitFor 'a draw with the key finishes' { (Invoke-RestMethod "$public/api/state").winners.Count -eq 2 }
        Check ((Invoke-RestMethod "$public/api/state").winners[0].source -eq 'trng') 'it is marked as drawn by the TRNG'
        & $post nist @{} | Out-Null
        WaitFor 'the entropy assessment finishes' { $null -ne (Invoke-RestMethod "$public/api/state").nist.result }
        $nist = (Invoke-RestMethod "$public/api/state").nist
        Check ($nist.verdict -eq 'passed') "the public page shows the result ($($nist.result.minEntropy))"
    }

    & $post settings @{ publicPort = 18090 } | Out-Null
    Check ((Invoke-WebRequest 'http://127.0.0.1:18090/').StatusCode -eq 200) 'the public port moved without a restart'

    & $Exe stop
    Check ((Get-Service InfnoiseWheel).Status -eq 'Stopped') 'the service stops'
    & $Exe uninstall
    Check (-not (Get-Service InfnoiseWheel -ErrorAction SilentlyContinue)) 'the service is removed'
    Check (Test-Path "$data\state.json") 'the data is kept'
} catch {
    if (Test-Path "$data\wheel.log") { Get-Content "$data\wheel.log" }
    throw
}
