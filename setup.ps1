param(
  [ValidateSet("Install","Update","Rollback","Remove")][string]$Action="Install",
  [switch]$Web,
  [switch]$TestInstall
)
$ErrorActionPreference="Stop"
$source=Join-Path $PSScriptRoot "kiki-desktop.exe"
$base=[Environment]::GetFolderPath("LocalApplicationData")
$menu=[Environment]::GetFolderPath("Programs")
if($TestInstall){$base=Join-Path $PSScriptRoot ".cache\setup-test";$menu=$base}
if($Web){
 $target=Join-Path $base "KIKI Editor Web"
 $installed=Join-Path $target "kiki-web.exe"
 $previous=Join-Path $target "kiki-web.previous.exe"
 $source=Join-Path $PSScriptRoot "kiki-web.exe"
 foreach($entry in @($target,$installed,$previous,$source)){
   if((Test-Path -LiteralPath $entry) -and (Get-Item -LiteralPath $entry -Force).LinkType){throw "Unexpected link: $entry"}
 }
 if($Action -eq "Remove"){
   foreach($file in @($installed,$previous)){
     if(Test-Path -LiteralPath $file -PathType Leaf){Remove-Item -LiteralPath $file}
   }
   Write-Output "Web binaries removed. Settings and projects retained."
   return
 }
 if($Action -eq "Install"){
   if(Test-Path -LiteralPath $installed){throw "Use Update for an existing installation"}
   New-Item -ItemType Directory -Path $target -Force | Out-Null
 }elseif(!(Test-Path -LiteralPath $installed -PathType Leaf)){throw "Install first"}
 if($Action -eq "Rollback"){$source=$previous}
 if(!(Test-Path -LiteralPath $source -PathType Leaf)){throw "Release or rollback binary missing"}
 $expected=(Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash
 if($Action -ne "Rollback"){
   $checksum=Join-Path $PSScriptRoot "kiki-web.exe.sha256"
   if(!(Test-Path -LiteralPath $checksum) -or (Get-Content -LiteralPath $checksum -Raw).Trim() -ne $expected){throw "Release checksum mismatch"}
 }
 $temp=Join-Path $target ([guid]::NewGuid().ToString()+".new")
 Copy-Item -LiteralPath $source -Destination $temp
 if((Get-FileHash -LiteralPath $temp).Hash -ne $expected){throw "Checksum mismatch"}
 if($Action -eq "Install"){[IO.File]::Move($temp,$installed)}else{[IO.File]::Replace($temp,$installed,$previous)}
 Write-Output "KIKI Editor Web $Action OK - $installed"
 return
}
if($Action -eq "Rollback"){throw "Rollback requires -Web"}
$target=Join-Path $base "KIKI Editor"
$installed=Join-Path $target "kiki-desktop.exe"
$link=Join-Path $menu "KIKI Editor.lnk"
foreach($entry in @($target,$installed,$link)){
 if((Test-Path -LiteralPath $entry) -and (Get-Item -LiteralPath $entry -Force).LinkType){throw "Unexpected link: $entry"}
}
if($Action -eq "Remove"){
 if(Test-Path -LiteralPath $installed){Remove-Item -LiteralPath $installed}
 if(Test-Path -LiteralPath $link){Remove-Item -LiteralPath $link}
 if((Test-Path -LiteralPath $target) -and !(Get-ChildItem -LiteralPath $target -Force)){Remove-Item -LiteralPath $target}
 Write-Output "KIKI Editor removed. User settings retained."
 return
}
if(!(Test-Path -LiteralPath $source)){throw "Missing kiki-desktop.exe"}
if($Action -eq "Update" -and !(Test-Path -LiteralPath $installed)){throw "Install first"}
if($Action -eq "Install" -and (Test-Path -LiteralPath $installed)){throw "Use Update for an existing installation"}
New-Item -ItemType Directory -Path $target -Force | Out-Null
$temp=Join-Path $target ([guid]::NewGuid().ToString()+".new")
Copy-Item -LiteralPath $source -Destination $temp
if((Get-FileHash -LiteralPath $source).Hash -ne (Get-FileHash -LiteralPath $temp).Hash){throw "Checksum mismatch"}
if($Action -eq "Update"){$backup=$temp+".bak";[IO.File]::Replace($temp,$installed,$backup);Remove-Item -LiteralPath $backup}else{[IO.File]::Move($temp,$installed)}
$shortcut=(New-Object -ComObject WScript.Shell).CreateShortcut($link)
$shortcut.TargetPath=$installed
$shortcut.Arguments="-desktop"
$shortcut.WorkingDirectory=$target
$shortcut.Save()
Write-Output "KIKI Editor $Action OK"
