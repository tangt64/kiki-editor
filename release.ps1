param([switch]$Full,[string]$PriorExecutable)
$ErrorActionPreference="Stop"
Push-Location $PSScriptRoot
$before=@{}
foreach($name in "GOOS","GOARCH","CGO_ENABLED","KIKI_TEST_EXE","KIKI_GIT_INTEGRATION","KIKI_INTEGRATION","PATH","GOCACHE"){
 $before[$name]=[Environment]::GetEnvironmentVariable($name,"Process")
}
function Invoke-KikiCheck([string]$Program,[string[]]$Params){
 & $Program @Params
 if($LASTEXITCODE){throw "$Program failed with $LASTEXITCODE"}
}
try{
 $env:PATH="$PSScriptRoot\go\bin;$env:PATH"
 $env:GOCACHE=Join-Path $PSScriptRoot ".cache"
 $env:GOARCH="amd64";$env:GOOS="windows";$env:CGO_ENABLED="0"
 if($Full){
   if(!$env:KIKI_WSL){throw "Set KIKI_WSL for isolated regression tests"}
   $env:KIKI_GIT_INTEGRATION="1";$env:KIKI_INTEGRATION="1"
 }
 Invoke-KikiCheck npm.cmd @("run","build")
 Invoke-KikiCheck go @("test",".","./internal/lab","./internal/release")
 Invoke-KikiCheck go @("vet",".","./internal/lab","./internal/release")
 $flags=@("build","-trimpath","-buildvcs=false","-o")
 Invoke-KikiCheck go ($flags+@("kiki-web.exe","."))
 $env:KIKI_TEST_EXE=Join-Path $PSScriptRoot "kiki-web.exe"
 $version=(& $env:KIKI_TEST_EXE -version).Split(" ")[-1]
 if($version -notmatch '^\d+\.\d+\.\d+(-beta\.[1-9]\d*)?$'){throw "Invalid release version"}
 $env:GOOS="linux"
 Invoke-KikiCheck go ($flags+@(".cache/release/kiki","."))
 $env:GOOS="windows"
 if($Full){
   foreach($suite in "review.test.mjs","local-session.test.mjs","restart.test.mjs","beta.test.mjs","drafts.test.mjs","maker.test.mjs","studio.test.mjs","playground.test.mjs","coach.test.mjs","settings.test.mjs","projects.test.mjs","storage.test.mjs","access.test.mjs","performance.test.mjs","terminal.test.mjs","terminal-ssh.test.cjs","remote.test.cjs","evidence.test.mjs"){
     Invoke-KikiCheck node @("web/$suite")
   }
   Invoke-KikiCheck node @("web/evidence.test.mjs","--interactive")
 }
 Invoke-KikiCheck go @("run","./internal/release",$version)
 & .\test-install.ps1 -Archive "dist\KIKI-Editor-Web-$version-windows-amd64.zip" -PriorExecutable $PriorExecutable
}finally{
 foreach($name in $before.Keys){[Environment]::SetEnvironmentVariable($name,$before[$name],"Process")}
 Pop-Location
}
