param(
 [Parameter(Mandatory=$true)][string]$Archive,
 [string]$PriorExecutable
)
$ErrorActionPreference="Stop"
$testDir=Join-Path $PSScriptRoot (".cache\distribution-"+[guid]::NewGuid().ToString())
Expand-Archive -LiteralPath $Archive -DestinationPath $testDir
$setup=Join-Path $testDir "setup.ps1"
$source=Join-Path $testDir "kiki-web.exe"
$installed=Join-Path $testDir ".cache\setup-test\KIKI Editor Web\kiki-web.exe"
function Test-KikiHash([string]$Path,[string]$Wanted){
 if((Get-FileHash -LiteralPath $Path).Hash -ne $Wanted){throw "Checksum mismatch"}
}
$current=(Get-FileHash -LiteralPath $source).Hash
Test-KikiHash (Join-Path $PSScriptRoot "kiki-web.exe") $current
& $setup -Web -Action Install -TestInstall
Test-KikiHash $installed $current
$settings=Join-Path $testDir "profile"
$previous=$current
if($PriorExecutable){
 $previous=(Get-FileHash -LiteralPath $PriorExecutable).Hash
 if($previous -eq $current){throw "Pass a different previous version"}
 Copy-Item -LiteralPath $PriorExecutable -Destination $installed -Force
}
function Invoke-KikiSmoke([string]$Mode){
 node (Join-Path $PSScriptRoot "web\distribution.test.mjs") $installed $testDir $settings $Mode
 if($LASTEXITCODE){throw "Distribution test failed"}
}
Invoke-KikiSmoke "prepare"
& $setup -Web -Action Update -TestInstall
Test-KikiHash $installed $current
Invoke-KikiSmoke "resume"
& $setup -Web -Action Rollback -TestInstall
Test-KikiHash $installed $previous
Invoke-KikiSmoke "settings"
& $setup -Web -Action Update -TestInstall
Test-KikiHash $installed $current
Set-Content -LiteralPath "$source.sha256" -Value "invalid"
$rejected=$false
try{& $setup -Web -Action Update -TestInstall}catch{if($_.Exception.Message -ne "Release checksum mismatch"){throw};$rejected=$true}
if(!$rejected){throw "Accepted invalid package"}
Test-KikiHash $installed $current
& $setup -Web -Action Remove -TestInstall
if((Test-Path -LiteralPath $installed) -or !(Test-Path -LiteralPath "$settings\preferences\user.json")){throw "Removal or retention failed"}
Write-Output "PASS Web package checksums, install, update, review recovery, rollback and removal"
