package laptop

import (
	"os"
	"path/filepath"
	"testing"
)

func files(t *testing.T, list map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range list {
		at := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRead(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  Facts
	}{
		"nothing known": {nil, Facts{Charger: true, Charge: -1}},
		"on battery": {map[string]string{
			"power_supply/BAT0/type": "Battery", "power_supply/BAT0/capacity": "57", "power_supply/BAT0/status": "Discharging",
			"power_supply/AC/type": "Mains", "power_supply/AC/online": "0",
			"power_supply/mouse/type": "Battery", "power_supply/mouse/scope": "Device", "power_supply/mouse/status": "Charging", "power_supply/mouse/capacity": "99",
			"thermal/thermal_zone0/type": "x86_pkg_temp", "thermal/thermal_zone0/temp": "91500",
			"thermal/thermal_zone1/type": "acpitz", "thermal/thermal_zone1/temp": "120000",
		}, Facts{Battery: true, Charge: 57, Heat: 91}},
		"held below full": {map[string]string{
			"power_supply/BAT0/type": "Battery", "power_supply/BAT0/capacity": "80", "power_supply/BAT0/status": "Not charging",
			"hwmon/hwmon3/name": "k10temp", "hwmon/hwmon3/temp1_input": "48000",
		}, Facts{Battery: true, Charger: true, Charge: 80, Heat: 48}},
		"a charger at the USB port": {map[string]string{
			"power_supply/BAT0/type": "Battery", "power_supply/BAT0/capacity": "x", "power_supply/BAT0/status": "Unknown",
			"power_supply/ucsi/type": "USB", "power_supply/ucsi/online": "1",
		}, Facts{Battery: true, Charger: true, Charge: -1}},
	} {
		got := read(files(t, c.files), t.TempDir())
		if got.Free <= 0 {
			t.Errorf("%s: %d bytes free", name, got.Free)
		}
		if got.Free = 0; got != c.want {
			t.Errorf("%s: %+v, not %+v", name, got, c.want)
		}
	}
}

// The helper holds the lock for as long as its input is open, so it lets go also
// when Border-line is killed.
func TestAwake(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "inhibit")
	script := "#!/bin/sh\necho \"$1 $4\" > " + dir + "/said\ncat\necho over >> " + dir + "/said\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	release, err := awake(fake, "a night")
	if err != nil {
		t.Fatal(err)
	}
	said := func() string { b, _ := os.ReadFile(dir + "/said"); return string(b) }
	if said() != "--what=idle:sleep --mode=block\n" {
		t.Error(said())
	}
	release()
	if said() != "--what=idle:sleep --mode=block\nover\n" {
		t.Error(said())
	}
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := awake(fake, "x"); err == nil {
		t.Error("it was refused, and nobody heard")
	}
	if _, err := awake(dir+"/none", "x"); err == nil {
		t.Error("it is not there, and nobody heard")
	}
}
