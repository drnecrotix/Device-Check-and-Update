$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$session=New-Object -ComObject Microsoft.Update.Session
$search=$session.CreateUpdateSearcher()
$result=$search.Search("IsInstalled=0 and IsHidden=0 and Type='Driver'")
$items=@(
 for($i=0;$i -lt [Math]::Min(300,$result.Updates.Count);$i++){
  $x=$result.Updates.Item($i)
  $review=$false;$blocked='';$exclusive=$false;$date='';$version=''
  $title=[string]$x.Title;$class=[string]$x.DriverClass
  if($class -match 'firmware' -or $title -match '\b(firmware|UEFI|BIOS)\b'){$blocked='Фърмуерът е изключен от инсталиране.'}
  elseif(-not $x.EulaAccepted){$review=$true;$blocked='Лиценз за преглед'}
  elseif($x.InstallationBehavior.CanRequestUserInput){$review=$true;$blocked='Може да поиска потвърждение'}
  $exclusive=($x.InstallationBehavior.Impact -eq 2)
  try{if($x.DriverVerDate){$date=([datetime]$x.DriverVerDate).ToString('yyyy-MM-dd')}}catch{}
  if($title -match '\b([0-9]+(?:\.[0-9]+){2,3})\s*$'){$version=$Matches[1]}
  [pscustomobject]@{ID=[string]$x.Identity.UpdateID;Revision=[int]$x.Identity.RevisionNumber;Title=$title;Provider=[string]$x.DriverProvider;Model=[string]$x.DriverModel;Class=$class;Date=$date;Version=$version;Blocked=$blocked;WindowsReview=$review;Exclusive=$exclusive;Downloaded=[bool]$x.IsDownloaded}
 }
)
[Console]::WriteLine((ConvertTo-Json -Compress -Depth 4 -InputObject $items))
