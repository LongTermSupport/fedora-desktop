package nvidiastatus

import "testing"

// E25: the verdict's order, the first that holds.
func TestVerdictOrder(t *testing.T) {
	installed := []pkg{{name: "akmod-nvidia", state: yes}}
	working := outcome{name: "nvidia-smi"}
	broken := outcome{name: "nvidia-smi", code: 9}
	for _, c := range []struct {
		name string
		f    facts
		want verdict
	}{
		{"loaded and working", facts{nvidiaLoaded: true, smiPresent: true, smi: working, pkgs: installed, built: unknown}, complete},
		{"mok before not installed", facts{sb: sbEnabled, mok: mokNotEnrolled, pkgs: []pkg{{name: "akmod-nvidia", state: no}}}, mokRequired},
		{"mok only under secure boot", facts{sb: sbUnknown, mok: mokNotEnrolled, pkgs: installed, built: yes}, rebootRequired},
		{"not installed", facts{pkgs: []pkg{{name: "akmod-nvidia", state: no}}, built: no}, driverMissing},
		{"module not found", facts{pkgs: installed, built: no}, moduleNotFound},
		{"reboot", facts{pkgs: installed, built: yes}, rebootRequired},
		{"modules unread", facts{pkgs: installed, built: yes, modulesErr: errStart}, incomplete},
		{"built unknown", facts{pkgs: installed, built: unknown}, incomplete},
		{"loaded, smi fails", facts{nvidiaLoaded: true, smiPresent: true, smi: broken, pkgs: installed, built: yes}, incomplete},
	} {
		if got := judge(&c.f); got != c.want {
			t.Errorf("%s: verdict %d, want %d", c.name, got, c.want)
		}
	}
}

// E25: a driver whose loaded version is not the installed one is a reboot, after a module not found.
func TestVerdictMismatchOrder(t *testing.T) {
	installed := []pkg{{name: "akmod-nvidia", state: yes, version: "580.95.05"}}
	broken := outcome{name: "nvidia-smi", code: 18, out: mismatchSMI}
	for _, c := range []struct {
		name string
		f    facts
		want verdict
	}{
		{"loaded old, smi says mismatch", facts{nvidiaLoaded: true, smiPresent: true, smi: broken, pkgs: installed, built: yes, builtVersion: "580.95.05", loadedVersion: "575.64.05"}, driverMismatch},
		{"smi alone", facts{nvidiaLoaded: true, smiPresent: true, smi: broken, pkgs: installed, built: unknown}, driverMismatch},
		{"module not found first", facts{nvidiaLoaded: true, smiPresent: true, smi: broken, pkgs: installed, built: no}, moduleNotFound},
		{"same version, smi says mismatch", facts{nvidiaLoaded: true, smiPresent: true, smi: broken, pkgs: installed, built: yes, builtVersion: "580.95.05", loadedVersion: "580.95.05"}, incomplete},
		{"same version, smi fails", facts{nvidiaLoaded: true, smiPresent: true, smi: outcome{name: "nvidia-smi", code: 9}, pkgs: installed, built: yes, builtVersion: "580.95.05", loadedVersion: "580.95.05"}, incomplete},
	} {
		if got := judge(&c.f); got != c.want {
			t.Errorf("%s: verdict %d, want %d", c.name, got, c.want)
		}
	}
}
