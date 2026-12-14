$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$items=@(
 Get-CimInstance -ClassName Win32_PnPSignedDriver | Where-Object {$_.DeviceName -and $_.DriverVersion} |
 Sort-Object DeviceName |
 Select-Object -First 700 | ForEach-Object {
  $date='';try{if($_.DriverDate){$date=([datetime]$_.DriverDate).ToString('yyyy-MM-dd')}}catch{}
  [pscustomobject]@{Device=[string]$_.DeviceName;Provider=[string]$_.DriverProviderName;Version=[string]$_.DriverVersion;Date=$date}
 }
)
[Console]::WriteLine((ConvertTo-Json -Compress -Depth 4 -InputObject $items))
