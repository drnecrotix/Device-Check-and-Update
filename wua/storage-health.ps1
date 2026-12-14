$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)

function Counter($counter, [string]$name) {
    if ($null -eq $counter) { return $null }
    $p = $counter.PSObject.Properties[$name]
    if ($null -eq $p -or $null -eq $p.Value -or [string]$p.Value -eq '') { return $null }
    return [uint64]$p.Value
}
function SameIdentity($d, $p) {
    $id = ([string]$d.UniqueId).Trim()
    $pidValue = ([string]$p.UniqueId).Trim()
    if ($id -and $pidValue -and $id -eq $pidValue -and [uint64]$d.Size -eq [uint64]$p.Size) { return $true }
    $serial = ([string]$d.SerialNumber).Trim()
    return ($serial.Length -ge 4 -and $serial -notmatch '^(0+|unknown|none)$' -and
        $serial -eq ([string]$p.SerialNumber).Trim() -and [uint64]$d.Size -eq [uint64]$p.Size)
}

$physical = @()
$disks = @()
$legacy = @()
$partitions = @()
$inventoryRead = $false
try {
    $disks = @(Get-Disk -ErrorAction Stop | Where-Object { $_.Size -gt 0 -and [string]$_.BusType -notmatch '^(File Backed Virtual|Virtual|iSCSI|15|14|9)$' })
    $inventoryRead = $true
} catch {}
try { $physical = @(Get-PhysicalDisk -ErrorAction Stop) } catch {}
try {
    $legacy = @(Get-CimInstance -ClassName Win32_DiskDrive -Property Index,Model,Size,InterfaceType,MediaType -ErrorAction Stop |
        Where-Object { $_.Size -gt 0 -and $_.Index -lt [uint32]::MaxValue })
    $inventoryRead = $true
} catch {}
try { $partitions = @(Get-Partition -ErrorAction Stop | Where-Object { [string]$_.DriveLetter -match '^[A-Za-z]$' }) } catch {}
if (-not $inventoryRead) { throw 'Storage inventory unavailable' }

$rows = @()
$limit = 24
if ($disks.Count -gt 0) {
    foreach ($d in ($disks | Sort-Object Number | Select-Object -First $limit)) {
        $old = @($legacy | Where-Object { $_.Index -eq $d.Number })
        $paired = @($physical | Where-Object { SameIdentity $d $_ })
        $p = $null
        if ($paired.Count -eq 1) {
            $candidate = $paired[0]
            if (@($disks | Where-Object { SameIdentity $_ $candidate }).Count -eq 1) { $p = $candidate }
        }
        $c = $null
        try { $c = Get-StorageReliabilityCounter -Disk $d -ErrorAction Stop | Select-Object -First 1 } catch {}
        if ($null -eq $c -and $null -ne $p) {
            try { $c = Get-StorageReliabilityCounter -PhysicalDisk $p -ErrorAction Stop | Select-Object -First 1 } catch {}
        }
        $bus = ([string]$d.BusType).Trim()
        $media = ''
        switch -Regex ([string]$p.MediaType) {
            '^(SSD|4)$' { $media = 'SSD'; break }
            '^(HDD|3)$' { $media = 'HDD'; break }
        }
        if (-not $media -and $bus -match '^(NVMe|17)$') { $media = 'SSD' }
        $removable = $old.Count -eq 1 -and ([string]$old[0].MediaType -match 'removable')
        $letters = @($partitions | Where-Object { $_.DiskNumber -eq $d.Number } | ForEach-Object { ([string]$_.DriveLetter).ToUpperInvariant()+':' } | Sort-Object -Unique)
        $rows += [pscustomobject]@{
            Number = [uint32]$d.Number; Name = ([string]$d.FriendlyName).Trim(); Serial = ([string]$d.SerialNumber).Trim()
            Bytes = [uint64]$d.Size; Bus = $bus; Media = $media; Removable = [bool]$removable; Letters = @($letters)
            Health = ([string]$d.HealthStatus).Trim(); Operational = (@($d.OperationalStatus) -join ', ')
            Temperature = (Counter $c 'Temperature'); TemperatureLimit = (Counter $c 'TemperatureMax')
            Wear = (Counter $c 'Wear'); Hours = (Counter $c 'PowerOnHours')
            ReadUncorrected = (Counter $c 'ReadErrorsUncorrected'); WriteUncorrected = (Counter $c 'WriteErrorsUncorrected')
        }
    }
} elseif ($legacy.Count -gt 0) {
    foreach ($d in ($legacy | Sort-Object Index | Select-Object -First $limit)) {
        $letters = @($partitions | Where-Object { $_.DiskNumber -eq $d.Index } | ForEach-Object { ([string]$_.DriveLetter).ToUpperInvariant()+':' } | Sort-Object -Unique)
        $rows += [pscustomobject]@{
            Number = [uint32]$d.Index; Name = ([string]$d.Model).Trim(); Bytes = [uint64]$d.Size
            Bus = $(if ([string]$d.InterfaceType -eq 'USB') { 'USB' } else { '' })
            Removable = [bool]([string]$d.MediaType -match 'removable')
            Letters = @($letters)
        }
    }
}
[Console]::WriteLine((ConvertTo-Json -Compress -Depth 5 -InputObject ([pscustomobject]@{Disks=@($rows); Truncated=([Math]::Max($disks.Count, $legacy.Count) -gt $limit)})))
