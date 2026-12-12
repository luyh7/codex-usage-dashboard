package engine

import "golang.org/x/sys/windows/registry"

// Avoid starting a console process from the desktop application.
func machineIdentity() (string, string) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "win", ""
	}
	defer key.Close()
	guid, _, _ := key.GetStringValue("MachineGuid")
	return "win", guid
}
