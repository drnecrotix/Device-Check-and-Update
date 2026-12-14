package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"time"
)

//go:embed wua/hardware.ps1
var hardwarePS string

func readSystemOverview() (systemOverview, error) {
	var r systemOverview
	b, err := nativeScript(hardwarePS, 35*time.Second)
	if err != nil || json.Unmarshal(b, &r) != nil {
		return r, fmt.Errorf("Windows не върна информация за компютъра. Опитай пак.")
	}
	if len(r.CPU)+len(r.GPU)+len(r.Disk) == 0 && r.Memory == 0 && r.OS == "" && r.System.Bytes == 0 {
		return r, fmt.Errorf("Windows не предостави данни за този компютър.")
	}
	return r, nil
}
