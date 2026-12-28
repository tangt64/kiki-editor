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
$target=Join-Path $base "KIKI Editor"
$installed=Join-Path $target "kiki-desktop.exe"
$previous=Join-Path $target "kiki-desktop.previous.exe"
$previousHash="$previous.sha256"
$link=Join-Path $menu "KIKI Editor.lnk"
foreach($entry in @($target,$installed,$previous,$previousHash,$link,$source,"$source.sha256")){
  $item=Get-Item -LiteralPath $entry -Force -ErrorAction SilentlyContinue
  if($item -and ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)){throw "Unexpected link: $entry"}
}
if($Action -eq "Remove"){
  foreach($file in @($installed,$previous,$previousHash,$link)){
    if(Test-Path -LiteralPath $file -PathType Leaf){Remove-Item -LiteralPath $file}
  }
  Write-Output "KIKI Editor removed. User settings and projects retained."
  return
}
if([Runtime.InteropServices.RuntimeInformation]::OSArchitecture -ne [Runtime.InteropServices.Architecture]::X64){
  throw "This package requires Windows x64."
}
$client='{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
$registryPaths=@(
  "HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\$client",
  "HKCU:\SOFTWARE\Microsoft\EdgeUpdate\Clients\$client"
)
$runtime=foreach($reg in $registryPaths){
  $pv=Get-ItemPropertyValue -LiteralPath $reg -Name 'pv' -ErrorAction SilentlyContinue
  $detected=$null
  if([version]::TryParse($pv,[ref]$detected) -and $detected -gt [version]'0.0.0.0'){$detected}
}
if(!$runtime){
  throw "Microsoft Edge WebView2 Evergreen Runtime is required. Install it from https://developer.microsoft.com/microsoft-edge/webview2/#download-section and run setup again."
}
if($Action -eq "Install"){
  if(Test-Path -LiteralPath $installed){throw "Use Update for an existing installation"}
}elseif(!(Test-Path -LiteralPath $installed -PathType Leaf)){
  throw "Install first"
}
if($Action -eq "Rollback"){$source=$previous}
$checksum="$source.sha256"
if(!(Test-Path -LiteralPath $source -PathType Leaf) -or !(Test-Path -LiteralPath $checksum -PathType Leaf)){
  throw "Release or rollback binary and checksum are required"
}
$expected=(Get-Content -LiteralPath $checksum -Raw).Trim()
if($expected -notmatch '^[a-fA-F0-9]{64}$' -or (Get-FileHash -LiteralPath $source).Hash -ne $expected){
  throw "Release checksum mismatch"
}
New-Item -ItemType Directory -Path $target -Force | Out-Null
$temp=Join-Path $target ([guid]::NewGuid().ToString()+".new")
$backupHashTemp="$temp.sha256"
try{
  Copy-Item -LiteralPath $source -Destination $temp
  if((Get-FileHash -LiteralPath $temp).Hash -ne $expected){throw "Copied file checksum mismatch"}
  if($Action -eq "Install"){
    [IO.File]::Move($temp,$installed)
  }else{
    (Get-FileHash -LiteralPath $installed).Hash | Set-Content -LiteralPath $backupHashTemp -Encoding ascii
    [IO.File]::Replace($temp,$installed,$previous)
    Move-Item -LiteralPath $backupHashTemp -Destination $previousHash -Force
  }
}finally{
  foreach($file in @($temp,$backupHashTemp)){
    if(Test-Path -LiteralPath $file){Remove-Item -LiteralPath $file}
  }
}
$shortcut=(New-Object -ComObject WScript.Shell).CreateShortcut($link)
$shortcut.TargetPath=$installed
$shortcut.Arguments="-desktop"
$shortcut.WorkingDirectory=$target
$shortcut.Save()
Write-Output "KIKI Editor Desktop $Action OK - $installed"
