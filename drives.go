package main

type driveEntry struct {
	Letter string
	Name   string
	Ref    string
}

type driveScreen struct {
	Drives    []string
	DriveInfo []driveEntry
}

func flashDrives(demo bool) driveScreen {
	d := driveScreen{}
	if demo {
		d.DriveInfo = []driveEntry{{"E:", "Kingston USB", portRef("demo-kingston")}, {"F:", "SanDisk USB", portRef("demo-sandisk")}}
	} else {
		for _, letter := range listDrives() {
			d.DriveInfo = append(d.DriveInfo, mountInfo(letter))
		}
	}
	for _, v := range d.DriveInfo {
		d.Drives = append(d.Drives, v.Letter)
	}
	return d
}
func resolveFlashDrive(demo bool, letter, ref string) bool {
	if ref == "" {
		return false
	}
	if demo {
		for _, x := range flashDrives(true).DriveInfo {
			if x.Letter == letter && x.Ref == ref {
				return true
			}
		}
		return false
	}
	return verifyDrive(letter) && mountInfo(letter).Ref == ref
}
