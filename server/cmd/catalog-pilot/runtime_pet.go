package main

import (
	"bytes"
	"fmt"

	"github.com/TheOpenSRO/OpenSRO/server/internal/assetfs"
)

// HudCosWindow binds three pickup flags. The multi-mode layout places
// exclusions and auto-move in the same space as those three targets.
func writePetSetup(w *assetfs.PackWriter, src source) error {
	const key = "resinfo/ifcossetup.txt"
	raw, err := src.ReadPath(key)
	if err != nil {
		return err
	}
	for _, prefix := range []string{"EXCEPT_TARGET_", "AUTO_MOVE_"} {
		if bytes.Contains(raw, []byte("GDR_COS_SETUP_"+prefix)) {
			return fmt.Errorf("%s: expected the three-category pickup layout", key)
		}
	}
	for _, name := range []string{
		"ONOFF_RADIOBTN", "SCOPE_RADIOBTN", "OK_BTN", "CANCEL_BTN",
		"TARGET_CHECKBOX_1", "TARGET_CHECKBOX_2", "TARGET_CHECKBOX_3",
		"TARGET_STA_1", "TARGET_STA_2", "TARGET_STA_3",
	} {
		if bytes.Count(raw, []byte("GDR_COS_SETUP_"+name+":")) != 1 {
			return fmt.Errorf("%s: expected one %s control", key, name)
		}
	}
	return addBytes(w, key, raw)
}
