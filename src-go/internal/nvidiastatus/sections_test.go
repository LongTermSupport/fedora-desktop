package nvidiastatus

import (
	"io/fs"
	"slices"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// E14-E22: a tool whose PATH lookup failed for a reason other than "not found" is said so,
// never reported as not installed.
func TestToolThatCannotBeLookedForIsNotAbsent(t *testing.T) {
	denied := &fs.PathError{Op: "stat", Path: "/opt/bin/tool", Err: fs.ErrPermission}
	for _, tc := range []struct{ prog, line string }{
		{"nvidia-smi", "  ❌ nvidia-smi: Could not look for it (stat /opt/bin/tool: permission denied)\n"},
		{"glxinfo", "  ⚠  glxinfo: Could not look for it (stat /opt/bin/tool: permission denied)\n"},
		{"vulkaninfo", "  ⚠  vulkaninfo: Could not look for it (stat /opt/bin/tool: permission denied)\n"},
		{"vainfo", "  ⚠  vainfo: Could not look for it (stat /opt/bin/tool: permission denied)\n"},
	} {
		w := healthy()
		w.lookErr = map[string]error{tc.prog: denied}
		_, out := w.report(t)
		wantLines(t, out, tc.line)
		wantNot(t, out, "Command not found", "Not available", "Not installed (Vulkan")
	}
}

// E8: a key file that could not be looked at is said so, never read as "key file not found".
func TestKeyFileThatCannotBeLookedAtIsNotAbsent(t *testing.T) {
	w := healthy()
	w.keyErr = &fs.PathError{Op: "stat", Path: akmodsKey, Err: syscall.ELOOP}
	_, out := w.report(t)
	wantLines(t, out,
		"  ⚠  akmods MOK Key: Could not look at the key file ("+syscall.ELOOP.Error()+")\n",
		"  ℹ  This is NOT the same as 'key file not found' — the file was not looked at\n",
	)
	wantNot(t, out, "Not found and no MOK keys enrolled", "Successfully enrolled", "Run play-nvidia.yml")
	for _, call := range w.fake.Calls() {
		if slices.Contains(call.Args, "--test-key") {
			t.Fatalf("the key was tested though its file could not be looked at: %v", call)
		}
	}
}

// E7, B7: Secure Boot disabled and unknown, never one read as the other.
func TestSecureBootStates(t *testing.T) {
	w := healthy()
	w.sb = said("SecureBoot disabled\n")
	w.keyFile = false
	code, out := w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out,
		"  ⚠  Secure Boot: Disabled\n",
		"  ℹ  akmods MOK Key: Not needed (Secure Boot disabled)\n",
		"NVIDIA drivers are working (Secure Boot disabled).",
	)
	wantNot(t, out, "Secure Boot signature", "Loaded and signed")

	w = healthy()
	w.sb = reply{err: "EFI variables are not supported on this system\n", code: 1}
	w.keyFile = false
	code, out = w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out,
		"  ⚠  Secure Boot: Could not determine (mokutil exit 1)\n",
		"  ℹ  Output: EFI variables are not supported on this system\n",
		"  ℹ  This is NOT the same as 'disabled' — the state is unknown\n",
		"  ⚠  akmods MOK Key: Cannot say — Secure Boot state is unknown\n",
		"NVIDIA drivers are working (Secure Boot state unknown).",
	)
	wantNot(t, out, "Secure Boot disabled")

	w = healthy()
	w.sb = reply{fail: errStart}
	_, out = w.report(t)
	wantLines(t, out, "Could not determine (mokutil did not run: "+errStart.Error()+")", "Output: (none)")
}

// E7, E8: what a mokutil that was stopped had printed settles neither state.
func TestStoppedMokutilSettlesNothing(t *testing.T) {
	for _, words := range [][2]string{
		{"SecureBoot enabled\n", akmodsKey + " is already enrolled\n"},
		{"SecureBoot disabled\n", akmodsKey + " is not enrolled\n"},
	} {
		f := facts{keyFile: true}
		f.secureBoot(func(c execx.Cmd) outcome {
			o := outcome{name: c.Name, out: words[0], problem: "mokutil killed by SIGKILL"}
			if c.Args[0] == "--test-key" {
				o.out = words[1]
			}
			return o
		})
		if f.sb != sbUnknown || f.mok != mokUncertain {
			t.Errorf("after %q: secure boot %v, key %v; want both unknown", words, f.sb, f.mok)
		}
	}
}

// E14, E16, E20: what a command that failed had printed is no fact about the GPU.
func TestFailedProbeLeavesNoFact(t *testing.T) {
	printed := map[string]string{
		"nvidia-smi": "NVIDIA GeForce RTX 3050 Laptop GPU, 580.95.05, 4094 MiB\n",
		"glxinfo":    hybridGLX,
		"vulkaninfo": hybridVulkan,
	}
	for _, failed := range []outcome{{problem: "killed by SIGKILL"}, {code: 1}} {
		f := facts{pkgs: []pkg{{name: "libva-nvidia-driver", state: no}}}
		f.gpu(func(c execx.Cmd) outcome {
			o := failed
			o.name, o.out = c.Name, printed[c.Name]
			return o
		}, func(name string) bool { return printed[name] != "" })
		if len(f.gpus) != 0 || len(f.devices) != 0 || f.vendor+f.renderer+f.glVersion != "" {
			t.Errorf("after %+v: GPUs %q, Vulkan devices %v, OpenGL %q %q %q; want none",
				failed, f.gpus, f.devices, f.vendor, f.renderer, f.glVersion)
		}
	}
}

// E23, E24: the lines a stopped journalctl gave are shown, and never as the whole journal.
func TestStoppedJournalIsNotTheWhole(t *testing.T) {
	for line, shown := range map[string]int{"kernel: NVRM: Xid 79\n": 1, "": 0} {
		var f facts
		f.kernelJournal(func(c execx.Cmd) outcome {
			return outcome{name: c.Name, out: line, problem: "journalctl killed by SIGKILL"}
		})
		if len(f.journalLines) != shown || f.journalWhole {
			t.Errorf("after %q: lines %q, whole %v; want %d lines and not whole", line, f.journalLines, f.journalWhole, shown)
		}
	}
}

// E8, E9, E13, B6: the MOK key's states, and the verdicts each leads to.
func TestMokKey(t *testing.T) {
	notLoaded := func(w *world) *world { w.modules = ""; return w }

	w := notLoaded(healthy())
	w.testKey = said("/etc/pki/akmods/certs/public_key.der is not enrolled\n")
	code, out := w.report(t)
	wantCode(t, code, term.ExitFailure)
	wantLines(t, out, "  ❌ akmods MOK Key: Not enrolled (requires reboot and enrollment)\n",
		"⚠  ACTION REQUIRED: MOK ENROLLMENT", "mok_password")

	// B14: a key that is not enrolled matters only under Secure Boot.
	w = healthy()
	w.sb = said("SecureBoot disabled\n")
	w.testKey = said("/etc/pki/akmods/certs/public_key.der is not enrolled\n")
	_, out = w.report(t)
	wantLines(t, out, "  ℹ  akmods MOK Key: Not needed (Secure Boot disabled)\n")
	wantNot(t, out, "Not enrolled (requires reboot and enrollment)")

	w = healthy()
	w.sb = reply{code: 1, err: "EFI variables are not supported on this system\n"}
	w.testKey = said("/etc/pki/akmods/certs/public_key.der is not enrolled\n")
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  akmods MOK Key: Not enrolled, which matters only if Secure Boot is on\n")
	wantNot(t, out, "Not enrolled (requires reboot and enrollment)")

	w = notLoaded(healthy())
	w.testKey = said("something new\n")
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  akmods MOK Key: Unknown status (something new)\n", "⚠  REBOOT REQUIRED")
	wantNot(t, out, "MOK ENROLLMENT")

	w = healthy()
	w.keyFile = false
	w.listEnrolled = said("[key 1]\nSHA1 Fingerprint: aa\n[key 2]\nSHA1 Fingerprint: bb\n")
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  akmods key file not found, but 2 MOK key(s) enrolled\n",
		"  ℹ  MOK verification: Enrollment confirmed by loaded signed modules\n")

	w = notLoaded(healthy())
	w.keyFile = false
	w.listEnrolled = reply{code: 1, err: "boom\n"}
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  akmods MOK Key: Could not check — mokutil failed (mokutil exited 1: boom)\n",
		"This is NOT the same as 'no keys enrolled'", "⚠  REBOOT REQUIRED")

	w = notLoaded(healthy())
	w.keyFile = false
	w.listEnrolled = said("")
	_, out = w.report(t)
	wantLines(t, out, "  ❌ akmods MOK Key: Not found and no MOK keys enrolled\n", "MOK ENROLLMENT")
}

// E10, B1: the packages, the VA-API one under its current name.
func TestPackages(t *testing.T) {
	w := healthy()
	delete(w.rpm, "libva-nvidia-driver")
	delete(w.rpm, "vulkan-tools")
	w.rpm["xorg-x11-drv-nvidia-cuda"] = said("580.95.05\n575.64.05\n")
	code, out := w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out,
		"  ❌ VA-API video acceleration: Not installed\n",
		"  ⚠  Vulkan tools: Not installed\n",
		"  ✅ CUDA/NVENC/NVDEC support: 580.95.05, 575.64.05\n",
		"  ❌ libva-nvidia-driver: Not installed\n",
		"Run: ansible-playbook playbooks/imports/optional/hardware-specific/play-nvidia.yml",
		"⚠  Missing optional package: libva-nvidia-driver",
	)

	w = healthy()
	w.rpm["akmod-nvidia"] = reply{code: 2, err: "error: rpmdb open failed\n"}
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  NVIDIA driver (akmod): could not query rpm (rpm exited 2: error: rpmdb open failed)\n")
}

// E11, E12, B5, B8: the module built and loaded, by exact name.
func TestModules(t *testing.T) {
	w := healthy()
	w.modules = "nvidia_drm 139264 3 - Live 0x0\nnvidiafb 1 0 - Live 0x0\n"
	code, out := w.report(t)
	wantCode(t, code, term.ExitFailure)
	wantLines(t, out, "  ❌ Loaded modules: nvidia_drm (nvidia not loaded; requires reboot)\n", "⚠  REBOOT REQUIRED")
	wantNot(t, out, "Secure Boot signature")

	w = healthy()
	w.modules = "i915 1 0 - Live 0x0\n"
	_, out = w.report(t)
	wantLines(t, out, "  ❌ Loaded modules: None loaded (requires reboot)\n")

	w = healthy()
	w.noModules = true
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  Loaded modules: could not read /proc/modules", "❌ INSTALLATION INCOMPLETE")

	w = healthy()
	w.modules = ""
	w.modinfo = reply{code: 1, err: "modinfo: ERROR: Module nvidia not found.\n"}
	_, out = w.report(t)
	// Issue #711: modinfo searched the running kernel's module tree only, so "not built" is not known.
	// The verdict says what modinfo saw; a build in progress is one cause it cannot tell apart
	// from a failed build or a module outside that tree, so no wait and no reboot is promised.
	wantLines(t, out, "  ❌ nvidia module: not found by modinfo for the running kernel\n",
		"⚠  NO NVIDIA MODULE FOUND FOR THE RUNNING KERNEL",
		"modinfo finds no nvidia module in the running kernel's module tree.",
		"akmods still compiling it is one cause; a failed build looks the same to modinfo.")
	wantNot(t, out, "not built yet")
	wantNot(t, out, "STILL BUILDING")
	wantNot(t, out, "5-10 minutes")
	wantNot(t, out, "When complete, reboot")

	w = healthy()
	w.modules = ""
	w.modinfo = reply{fail: errStart}
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  nvidia module: could not check (modinfo did not run: "+errStart.Error()+")\n",
		"❌ INSTALLATION INCOMPLETE")

	w = healthy()
	w.modules = ""
	delete(w.rpm, "akmod-nvidia")
	w.modinfo = reply{code: 1, err: "modinfo: ERROR: Module nvidia not found.\n"}
	_, out = w.report(t)
	// Issue #711: only the akmod-nvidia package was asked about, not every route a driver comes by.
	wantLines(t, out, "⚠  AKMOD-NVIDIA NOT INSTALLED", "play-nvidia.yml")
	wantNot(t, out, "NVIDIA DRIVER NOT INSTALLED")
	wantNot(t, out, "STILL BUILDING")

	w = healthy()
	w.modinfo = said("\n")
	_, out = w.report(t)
	wantLines(t, out, "  ✅ nvidia module built: Version unknown\n")
}

// E14: nvidia-smi missing or failing.
func TestDriverFunctionality(t *testing.T) {
	w := healthy()
	w.missing["nvidia-smi"] = true
	code, out := w.report(t)
	wantCode(t, code, term.ExitFailure)
	wantLines(t, out, "  ❌ nvidia-smi: Command not found\n", "❌ INSTALLATION INCOMPLETE")

	w = healthy()
	w.smi = reply{code: 9, out: "NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.\n"}
	_, out = w.report(t)
	wantLines(t, out, "  ❌ nvidia-smi: Failed to communicate with GPU\n",
		"      nvidia-smi exited 9: NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.\n")
	wantNot(t, out, "Hybrid graphics detected")
}

// E15-E18: OpenGL.
func TestOpenGL(t *testing.T) {
	w := healthy()
	w.missing["glxinfo"] = true
	_, out := w.report(t)
	wantLines(t, out, "  ⚠  glxinfo: Not available (mesa-demos, installed by play-nvidia.yml)\n")

	w = healthy()
	w.glx = reply{code: 1, err: "Error: unable to open display\n"}
	code, out := w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out, "  ⚠  OpenGL: Could not query — glxinfo failed (glxinfo exited 1: Error: unable to open display)\n",
		"Usually no display/GL context (headless or SSH session), not a driver fault")
	wantNot(t, out, "expected: NVIDIA Corporation", "OpenGL: Using")

	w = healthy()
	w.glx = said("OpenGL vendor string: NVIDIA Corporation\nOpenGL renderer string: NVIDIA GeForce RTX 3050 Laptop GPU/PCIe/SSE2\n" +
		"OpenGL version string: 4.6.0 NVIDIA 580.95.05\n")
	_, out = w.report(t)
	wantLines(t, out, "  ✅ OpenGL vendor: NVIDIA Corporation\n", "      Renderer: NVIDIA GeForce RTX 3050 Laptop GPU/PCIe/SSE2\n",
		"      Version: 4.6.0 NVIDIA 580.95.05\n", "OpenGL: Using NVIDIA renderer")
	wantNot(t, out, "Hybrid Graphics System Detected")

	w = healthy()
	w.glx = said("OpenGL vendor string: Mesa\nOpenGL renderer string: llvmpipe (LLVM 19.1.7, 256 bits): x\n")
	_, out = w.report(t)
	wantLines(t, out, "  ❌ OpenGL vendor: Mesa (expected: NVIDIA Corporation)\n",
		"  ℹ  Using: llvmpipe (LLVM 19.1.7, 256 bits): x\n")
}

// E19, E20: Vulkan.
func TestVulkan(t *testing.T) {
	w := healthy()
	w.missing["vulkaninfo"] = true
	_, out := w.report(t)
	wantLines(t, out, "  ❌ vulkaninfo: Not available (install vulkan-tools, by play-nvidia.yml)\n")

	w = healthy()
	w.missing["vulkaninfo"] = true
	delete(w.rpm, "vulkan-loader")
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  vulkaninfo: Not installed (Vulkan support not configured)\n")

	w = healthy()
	w.vk = reply{code: 1, err: "ERROR: [Loader Message] Code 0 : no ICD\nmore\n"}
	_, out = w.report(t)
	wantLines(t, out, "  ❌ Vulkan runtime: Failed to initialize (ERROR: [Loader Message] Code 0 : no ICD)\n")

	w = healthy()
	w.vk = said("Devices:\n========\nGPU0:\n\tapiVersion = 1.3.0\n\tdeviceName = llvmpipe (LLVM 19.1.7, 256 bits)\n")
	code, out := w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out, "  ❌ Vulkan GPU: llvmpipe (LLVM 19.1.7, 256 bits) (expected: NVIDIA device)\n")
	wantNot(t, out, "Vulkan: Working")

	w = healthy()
	w.vk = said("Devices:\n========\n")
	_, out = w.report(t)
	wantLines(t, out, "  ❌ Vulkan GPU: none (expected: NVIDIA device)\n")
}

// E21, E22, B9: VA-API.
func TestVAAPI(t *testing.T) {
	w := healthy()
	w.missing["vainfo"] = true
	_, out := w.report(t)
	wantLines(t, out, "  ⚠  vainfo: Not available (libva-utils, installed by play-nvidia.yml)\n")

	w = healthy()
	w.va = reply{code: 255, out: "libva info: VA-API version 1.22.0\nvaInitialize failed with error code -1 (unknown libva error),exit\n"}
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  VA-API (default driver): Could not initialise (vaInitialize failed with error code -1 (unknown libva error),exit)\n")
	wantNot(t, out, "no profiles")

	w = healthy()
	w.va = said("vainfo: Driver version: X\nvainfo: Supported profile and entrypoints\n")
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  VA-API (default driver): Driver loaded but no profiles\n")
}

// E23, E24, B2: the kernel journal, filtered here, never an unread one called clean.
func TestKernelJournal(t *testing.T) {
	w := healthy()
	w.journal = said("-- Boot 1a2b --\n" +
		"Oct 28 09:00:01 host kernel: usb 3-1: device descriptor read/64, error -71\n" +
		"Oct 28 09:00:02 host kernel: NVRM: GPU 0000:01:00.0: RmInitAdapter failed!\n" +
		"Oct 28 09:00:03 host kernel: nvidia 0000:01:00.0: one\n" +
		"Oct 28 09:00:04 host kernel: nvidia-modeset: two\n" +
		"Oct 28 09:00:05 host kernel: NVIDIA three\n" +
		"Oct 28 09:00:06 host kernel: nvidia four\n" +
		"Oct 28 09:00:07 host kernel: nvidia five\n")
	code, out := w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out, "  ⚠  Recent kernel errors found:\n",
		"      Oct 28 09:00:03 host kernel: nvidia 0000:01:00.0: one\n",
		"      Oct 28 09:00:07 host kernel: nvidia five\n")
	wantNot(t, out, "RmInitAdapter", "usb 3-1", "-- Boot", "None found")

	w = healthy()
	w.journal = said("-- No entries --\n")
	_, out = w.report(t)
	wantLines(t, out, "  ✅ Recent errors: None found\n")

	w = healthy()
	w.journal = reply{out: "-- No entries --\n", err: "Hint: You are currently not seeing messages from other users and the system.\n"}
	_, out = w.report(t)
	wantLines(t, out,
		"  ⚠  Recent errors: Could not read the kernel journal in full (Hint: You are currently not seeing messages from other users and the system.)\n",
		"  ℹ  Not the same as 'no errors' — try: sudo journalctl -k -b -p err --no-pager\n")
	wantNot(t, out, "None found")

	w = healthy()
	w.journal = reply{code: 1, err: "No journal files were found.\n"}
	_, out = w.report(t)
	wantLines(t, out, "Could not read the kernel journal in full (journalctl exited 1: No journal files were found.)")
}

// mismatchSMI is what nvidia-smi says when the loaded kernel driver is not the libraries' version.
const mismatchSMI = "Failed to initialize NVML: Driver/library version mismatch\nNVML library version: 580.95\n"

// E26, B15: after an akmod upgrade the running kernel keeps the old driver: reboot, with both versions.
func TestDriverVersionMismatch(t *testing.T) {
	upgraded := func() *world {
		w := healthy()
		w.nvrm = "NVRM version: NVIDIA UNIX Open Kernel Module for x86_64  575.64.05  Release Build  (builder)\n"
		return w
	}

	w := upgraded()
	w.smi = reply{code: 18, out: mismatchSMI}
	code, out := w.report(t)
	wantCode(t, code, term.ExitFailure)
	wantLines(t, out,
		"  ⚠  nvidia driver loaded: Version 575.64.05, but 580.95.05 is installed (reboot to load it)\n",
		"  ❌ nvidia-smi: Failed to communicate with GPU\n",
		"  ℹ  Driver/library version mismatch: the running kernel has the old driver; reboot\n",
		"⚠  REBOOT REQUIRED: NEW DRIVER INSTALLED",
		"Loaded in the running kernel: 575.64.05",
		"Installed: 580.95.05",
		"Reboot to load the new driver.",
	)
	wantNot(t, out, "INSTALLATION INCOMPLETE")

	// nvidia-smi's words alone, the loaded version unreadable.
	w = healthy()
	w.nvrm = ""
	w.smi = reply{code: 18, out: mismatchSMI}
	_, out = w.report(t)
	wantLines(t, out,
		"  ⚠  nvidia driver loaded: could not read /proc/driver/nvidia/version",
		"⚠  REBOOT REQUIRED: NEW DRIVER INSTALLED",
		"Loaded in the running kernel: unknown",
		"Installed: 580.95.05",
	)

	// The versions alone: nvidia-smi broken some other way.
	w = upgraded()
	w.smi = reply{code: 9, out: "NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.\n"}
	_, out = w.report(t)
	wantLines(t, out, "⚠  REBOOT REQUIRED: NEW DRIVER INSTALLED")

	// Built unknown: the package's version is the installed one.
	w = upgraded()
	w.smi = reply{code: 18, out: mismatchSMI}
	w.modinfo = reply{fail: errStart}
	_, out = w.report(t)
	wantLines(t, out, "Installed: 580.95.05")

	// Still working on the old driver: complete, with the reboot named.
	w = upgraded()
	code, out = w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out, "✅ INSTALLATION COMPLETE AND FUNCTIONAL",
		"Driver 580.95.05 is installed but 575.64.05 is running: reboot to load it.")
}

// The verdict when no akmods key exists at all names the play, not an enrolment already queued.
func TestMokRequiredWithoutAKeyNamesThePlay(t *testing.T) {
	w := healthy()
	w.modules = ""
	w.keyFile = false
	w.listEnrolled = said("")
	_, out := w.report(t)
	wantLines(t, out, "⚠  ACTION REQUIRED: MOK ENROLLMENT",
		"1. Run play-nvidia.yml: it creates the akmods key and queues it for enrollment",
		"2. Reboot your system")
	wantNot(t, out, "1. Reboot your system")
}

// E22a, B16: NVIDIA's own VA-API driver, asked by name.
func TestNvidiaVAAPI(t *testing.T) {
	w := healthy()
	w.vaNvidia = reply{code: 1, out: "libva info: Trying to open /usr/lib64/dri/nvidia_drv_video.so\n" +
		"libva error: /usr/lib64/dri/nvidia_drv_video.so init failed\nvaInitialize failed with error code 1 (operation failed),exit\n"}
	code, out := w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out,
		"  ✅ VA-API (default driver): Driver loaded\n",
		"  ⚠  VA-API (NVIDIA driver): Could not initialise (vaInitialize failed with error code 1 (operation failed),exit)\n",
		"  ℹ  Try: LIBVA_DRIVER_NAME=nvidia vainfo\n",
	)

	w = healthy()
	w.vaNvidia = said("vainfo: Driver version: VA-API NVDEC driver [direct backend]\n")
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  VA-API (NVIDIA driver): Driver loaded but no profiles\n")

	// Not asked when its package is not installed.
	w = healthy()
	delete(w.rpm, "libva-nvidia-driver")
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  VA-API (NVIDIA driver): not asked (libva-nvidia-driver not installed)\n")
	for _, c := range w.fake.Calls() {
		if len(c.Env) > 0 {
			t.Errorf("asked %v %s", c.Env, c.Line())
		}
	}
}

// E19, B17: rpm failing is not "not installed".
func TestVulkanWhenRpmFails(t *testing.T) {
	w := healthy()
	w.missing["vulkaninfo"] = true
	w.rpm["vulkan-loader"] = reply{code: 2, err: "error: rpmdb open failed\n"}
	_, out := w.report(t)
	wantLines(t, out, "  ⚠  vulkaninfo: Not available; could not tell whether Vulkan is installed (rpm failed, section 2)\n")
	wantNot(t, out, "Vulkan support not configured")
}

// E23a, B18: the nvidia-gpu i2c timeouts (the card's USB-C controller) are named, not errors.
func TestJournalI2CNoise(t *testing.T) {
	w := healthy()
	w.journal = said("Oct 28 09:00:01 host kernel: nvidia-gpu 0000:01:00.3: i2c timeout error e0000000\n" +
		"Oct 28 09:00:02 host kernel: nvidia-gpu 0000:01:00.3: i2c timeout error e0000000\n")
	code, out := w.report(t)
	wantCode(t, code, term.ExitOK)
	wantLines(t, out,
		"  ✅ Recent errors: None found\n",
		"  ℹ  2 nvidia-gpu i2c timeout line(s) left out: the card's USB-C controller, not the driver\n",
	)
	wantNot(t, out, "Recent kernel errors found")

	w = healthy()
	w.journal = said("Oct 28 09:00:01 host kernel: nvidia-gpu 0000:01:00.3: i2c timeout error e0000000\n" +
		"Oct 28 09:00:02 host kernel: NVRM: Xid (PCI:0000:01:00): 79, GPU has fallen off the bus.\n")
	_, out = w.report(t)
	wantLines(t, out, "  ⚠  Recent kernel errors found:\n",
		"      Oct 28 09:00:02 host kernel: NVRM: Xid (PCI:0000:01:00): 79, GPU has fallen off the bus.\n",
		"  ℹ  1 nvidia-gpu i2c timeout line(s) left out")
	wantNot(t, out, "      Oct 28 09:00:01")
}
