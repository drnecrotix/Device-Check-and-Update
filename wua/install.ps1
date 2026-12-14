$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
try {
 $session=New-Object -ComObject Microsoft.Update.Session
 $search=$session.CreateUpdateSearcher()
 $updates=$search.Search("IsInstalled=0 and IsHidden=0 and Type='Driver'").Updates
 $chosen=New-Object -ComObject Microsoft.Update.UpdateColl
 foreach($r in $plan){
  $match=$null
  for($i=0;$i -lt $updates.Count;$i++){
   $x=$updates.Item($i)
   if($x.Identity.UpdateID -eq $r.ID -and $x.Identity.RevisionNumber -eq $r.Revision){$match=$x;break}
  }
  if($null -eq $match){exit 43}
  if($match.DriverClass -match 'firmware' -or $match.Title -match '\b(firmware|UEFI|BIOS)\b' -or -not $match.EulaAccepted -or $match.InstallationBehavior.CanRequestUserInput){exit 43}
  if($plan.Count -gt 1 -and $match.InstallationBehavior.Impact -eq 2){exit 43}
  [void]$chosen.Add($match)
 }
 if($chosen.Count -eq 0){exit 43}
 $download=$session.CreateUpdateDownloader()
 $download.Updates=$chosen
 $downloadResult=$download.Download()
 $ready=New-Object -ComObject Microsoft.Update.UpdateColl
 for($i=0;$i -lt $chosen.Count;$i++){if($chosen.Item($i).IsDownloaded){[void]$ready.Add($chosen.Item($i))}}
 if($ready.Count -eq 0){exit 44}
 $install=$session.CreateUpdateInstaller()
 if($install.IsBusy){exit 45}
 $install.ForceQuiet=$false
 $install.AllowSourcePrompts=$false
 $install.Updates=$ready
 $outcome=$install.Install()
 if($outcome.RebootRequired){exit 32}
 if($outcome.ResultCode -eq 2 -and $ready.Count -eq $chosen.Count){exit 0}
 if($outcome.ResultCode -eq 2 -or $outcome.ResultCode -eq 3){exit 42}
 if($outcome.ResultCode -eq 5){exit 2}
 exit 44
}catch{exit 44}
