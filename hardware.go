package main

type systemCPU struct {
	Name           string
	Cores, Threads int
}
type systemDisk struct {
	Name, Media, Bus string
	Bytes            uint64
}
type systemVolume struct {
	Letter      string
	Bytes, Free uint64
}
type systemMemory struct {
	Bytes uint64
	Speed int
}
type systemOverview struct {
	CPU           []systemCPU
	GPU           []string
	Disk          []systemDisk
	Memory        uint64
	MemoryModules []systemMemory
	Board         string
	System        systemVolume
	OS, Build     string
	Notice        string
}

func demoOverview() systemOverview {
	return systemOverview{
		CPU:           []systemCPU{{"Примерен шестядрен процесор", 6, 12}},
		GPU:           []string{"Примерна видеокарта"},
		Disk:          []systemDisk{{"Системен SSD", "SSD", "NVMe", 1000000000000}, {"Диск за файлове", "HDD", "SATA", 2000000000000}},
		Memory:        16 << 30,
		MemoryModules: []systemMemory{{8 << 30, 3200}, {8 << 30, 3200}},
		Board:         "Примерна дънна платка",
		System:        systemVolume{"C:", 930 << 30, 388 << 30},
		OS:            "Windows 11 (демо)", Build: "26100",
	}
}
