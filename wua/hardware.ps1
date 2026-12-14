$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$cpu=@();$gpu=@();$disk=@();$mem=[uint64]0;$os='';$build='';$sys=$null;$notice='';$modules=@();$board=''
try {
 $cpu=@(Get-CimInstance Win32_Processor | Select-Object -First 8 | ForEach-Object {
  [pscustomobject]@{Name=([string]$_.Name).Trim();Cores=[int]$_.NumberOfCores;Threads=[int]$_.NumberOfLogicalProcessors}
 })
}catch{}
try {
 $gpu=@(Get-CimInstance Win32_VideoController | Select-Object -First 12 | ForEach-Object {([string]$_.Name).Trim()} | Where-Object {$_} | Select-Object -Unique)
}catch{}
try {
 $ram=@(Get-CimInstance Win32_PhysicalMemory -Property Capacity,ConfiguredClockSpeed)
 $mem=[uint64]($ram | Measure-Object -Property Capacity -Sum).Sum
 $modules=@($ram | Where-Object {[uint64]$_.Capacity -gt 0} | Select-Object -First 32 | ForEach-Object {
  [pscustomobject]@{Bytes=[uint64]$_.Capacity;Speed=[int]$_.ConfiguredClockSpeed}
 })
}catch{}
if($mem -eq 0){
 try{$mem=[uint64](Get-CimInstance Win32_ComputerSystem -Property TotalPhysicalMemory).TotalPhysicalMemory}catch{}
}
try{
 $b=Get-CimInstance Win32_BaseBoard -Property Manufacturer,Product | Select-Object -First 1
 $maker=([string]$b.Manufacturer).Trim()
 $part=([string]$b.Product).Trim()
 if($part -and $part -notmatch '^(Default string|To be filled by O.E.M.|Not Available|Unknown|None)$'){
  if($maker -match '^(Default string|To be filled by O.E.M.|Not Available|Unknown|None)$'){$maker=''}
  $board=("$maker $part").Trim()
 }
}catch{}
try{
 $disk=@(Get-PhysicalDisk -ErrorAction Stop | Where-Object {[uint64]$_.Size -gt 0} | Select-Object -First 24 | ForEach-Object {
  $media=switch -Regex ([string]$_.MediaType) {'^(SSD|4)$'{'SSD';break} '^(HDD|3)$'{'HDD';break} '^(SCM|5)$'{'SCM';break} default{''}}
  [pscustomobject]@{Name=([string]$_.FriendlyName).Trim();Media=[string]$media;Bus=[string]$_.BusType;Bytes=[uint64]$_.Size}
 })
}catch{}
if($disk.Count -eq 0){
 try{
  $disk=@(Get-CimInstance Win32_DiskDrive | Where-Object {[uint64]$_.Size -gt 0} | Select-Object -First 24 | ForEach-Object {
   [pscustomobject]@{Name=([string]$_.Model).Trim();Media='';Bus='';Bytes=[uint64]$_.Size}
  })
 }catch{}
}
try{
 $w=Get-CimInstance Win32_OperatingSystem -Property Caption,BuildNumber
 $os=([string]$w.Caption).Trim() -replace '^Microsoft\s+',''
 $build=[string]$w.BuildNumber
}catch{}
try{
 $v=Get-CimInstance Win32_LogicalDisk -Filter ("DeviceID='" + $env:SystemDrive + "'")
 if($v -and $v.Size -gt 0){
  $sys=[pscustomobject]@{Letter=[string]$v.DeviceID;Bytes=[uint64]$v.Size;Free=[uint64]$v.FreeSpace}
 }
}catch{}
if($cpu.Count -eq 0 -or $gpu.Count -eq 0 -or $disk.Count -eq 0 -or $mem -eq 0 -or -not $os){
 $notice='Windows не предостави всички данни. Липсващите стойности не са попълнени по догадка.'
}
[Console]::WriteLine((ConvertTo-Json -Compress -Depth 5 -InputObject ([pscustomobject]@{CPU=@($cpu);GPU=@($gpu);Disk=@($disk);Memory=$mem;MemoryModules=@($modules);Board=$board;System=$sys;OS=$os;Build=$build;Notice=$notice})))
