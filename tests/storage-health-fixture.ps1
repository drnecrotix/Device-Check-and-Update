param([switch]$Fallback)
$ErrorActionPreference = 'Stop'
$readNumbers = [System.Collections.Generic.List[uint32]]::new()
function Get-Disk {
    if ($Fallback) { throw 'Fixture: storage cmdlets unavailable' }
    @(
        [pscustomobject]@{ Number=0; FriendlyName='NVMe Model'; Size=512000000000; BusType='NVMe'; UniqueId='nvme-abc'; SerialNumber='SSD-A'; HealthStatus='Healthy'; OperationalStatus=@('Online') }
        [pscustomobject]@{ Number=1; FriendlyName='HDD Model'; Size=1000000000000; BusType='SATA'; UniqueId='hdd-abc'; SerialNumber='HDD-A'; HealthStatus='Warning'; OperationalStatus=@('Online') }
        [pscustomobject]@{ Number=2; FriendlyName='USB stick'; Size=32000000000; BusType='USB'; UniqueId='usb-abc'; SerialNumber='USB-A'; HealthStatus='Healthy'; OperationalStatus=@('Online') }
        [pscustomobject]@{ Number=3; FriendlyName='Virtual VHD'; Size=3000000; BusType='File Backed Virtual' }
    )
}
function Get-PhysicalDisk {
    [pscustomobject]@{ UniqueId='nvme-abc'; SerialNumber='SSD-A'; Size=512000000000; MediaType='SSD' }
    [pscustomobject]@{ UniqueId='hdd-abc'; SerialNumber='HDD-A'; Size=1000000000000; MediaType='HDD' }
}
function Get-CimInstance {
    [pscustomobject]@{ Index=2; Model='USB stick'; Size=32000000000; InterfaceType='USB'; MediaType='Removable Media' }
}
function Get-Partition {
    [pscustomobject]@{ DiskNumber=0; DriveLetter='C' }
    [pscustomobject]@{ DiskNumber=2; DriveLetter='E' }
    [pscustomobject]@{ DiskNumber=2; DriveLetter=[char]0 }
}
function Get-StorageReliabilityCounter {
    [CmdletBinding()]
    param($Disk,$PhysicalDisk)
    if ($null -ne $Disk) {
        $readNumbers.Add([uint32]$Disk.Number)
        if ($Disk.Number -eq 0) { return [pscustomobject]@{ Wear=0; Hours=$null; PowerOnHours=760; Temperature=39; ReadErrorsUncorrected=0 } }
        throw 'Fixture: no direct counters'
    }
    if ($PhysicalDisk.SerialNumber -eq 'HDD-A') { return [pscustomobject]@{ PowerOnHours=13000; ReadErrorsUncorrected=2 } }
    throw 'Fixture: wrong physical disk matched'
}
$originalOutput = [Console]::Out
$writer = [IO.StringWriter]::new()
try {
    [Console]::SetOut($writer)
    & (Join-Path $PSScriptRoot '../wua/storage-health.ps1')
    $json = $writer.ToString()
} finally { [Console]::SetOut($originalOutput); $writer.Dispose() }
$out = $json | ConvertFrom-Json
if ($Fallback) {
    if ($out.Disks.Count -ne 1 -or $out.Disks[0].Bus -ne 'USB' -or $out.Disks[0].Letters[0] -ne 'E:') { throw ('Bad fallback: '+$json) }
} else {
    if ($out.Disks.Count -ne 3 -or $readNumbers.Count -ne 3) { throw ('Bad inventory: '+$json) }
    if ($out.Disks[0].Wear -ne 0 -or $out.Disks[0].Hours -ne 760 -or $out.Disks[0].Letters[0] -ne 'C:') { throw ('Bad SSD: '+$json) }
    if ($out.Disks[1].Media -ne 'HDD' -or $out.Disks[1].ReadUncorrected -ne 2) { throw ('Bad physical fallback: '+$json) }
    if ($null -ne $out.Disks[2].Wear -or $null -ne $out.Disks[2].ReadUncorrected -or -not $out.Disks[2].Removable -or $out.Disks[2].Letters.Count -ne 1) { throw ('Bad USB: '+$json) }
}
Write-Output 'Storage PowerShell fixture passed.'
