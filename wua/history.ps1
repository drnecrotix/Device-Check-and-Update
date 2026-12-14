$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$session=New-Object -ComObject Microsoft.Update.Session
$s=$session.CreateUpdateSearcher()
$items=@()
$n=[Math]::Min(250,$s.GetTotalHistoryCount())
if($n -gt 0){
 $entries=$s.QueryHistory(0,$n)
 $items=@(
  for($i=0;$i -lt $entries.Count;$i++){
   $x=$entries.Item($i)
   if([int]$x.Operation -ne 1 -or ([datetime]$x.Date).ToUniversalTime() -lt $start){continue}
   foreach($r in $plan){
    if($r.ID -eq $x.UpdateIdentity.UpdateID -and $r.Revision -eq $x.UpdateIdentity.RevisionNumber){
     [pscustomobject]@{ID=[string]$r.ID;Revision=[int]$r.Revision;Code=[int]$x.ResultCode;HResult=[int]$x.HResult};break
    }
   }
  }
 )
}
[Console]::WriteLine((ConvertTo-Json -Compress -Depth 4 -InputObject $items))
