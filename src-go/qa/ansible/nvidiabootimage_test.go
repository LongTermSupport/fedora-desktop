package ansible

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The next boot's initramfs without nouveau (Plan 00297, L2). The rebuild is its own play so it
// can run where play-nvidia cannot (play-nvidia upgrades every package and installs CUDA), and
// it builds the image outside /boot first, so a /boot too full for a second image is refused by
// the image's real size, with nothing in /boot written.
var (
	hardwarePlays       = filepath.Join("..", "..", "..", "playbooks", "imports", "optional", "hardware-specific")
	nvidiaPlay          = filepath.Join(hardwarePlays, "play-nvidia.yml")
	nvidiaBootImagePlay = filepath.Join(hardwarePlays, "play-nvidia-boot-image.yml")
	nvidiaBootImageFile = filepath.Join("..", "..", "..", "tasks", "nvidia-boot-image.yml")
)

// bootImageTasksRef is how a play names the shared tasks file.
const bootImageTasksRef = "{{ root_dir }}/tasks/nvidia-boot-image.yml"

// runOrderTasks is the tasks that run unasked in a playbook or task file, with their modules and the
// blocks around them, in run order (a block's tasks, then its rescue, then its always).
func runOrderTasks(t *testing.T, path string) []uxTask {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var tasks []uxTask
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		for _, top := range doc.Content {
			tasks = append(tasks, runTasks(top)...)
		}
	}
	return tasks
}

// taskIndex is the index of the first task whose name starts with prefix, failing the test when
// there is none.
func taskIndex(t *testing.T, tasks []uxTask, path, prefix string) int {
	t.Helper()
	for i, task := range tasks {
		if n := mappingValue(task.node, "name"); n != nil && strings.HasPrefix(n.Value, prefix) {
			return i
		}
	}
	t.Fatalf("no task named %q... in %s: the test lost the task it guards", prefix, path)
	return -1
}

// includeIndex is the index of the include_tasks or import_tasks of a task file, or -1.
func includeIndex(tasks []uxTask, ref string) int {
	for i, task := range tasks {
		if (task.module == "include_tasks" || task.module == "import_tasks") && strings.TrimSpace(nodeText(task.moduleValue())) == ref {
			return i
		}
		if args := task.moduleValue(); args != nil && args.Kind == yaml.MappingNode && scalarValue(args, "file") == ref {
			return i
		}
	}
	return -1
}

// argvOf is a command task's argv, or nil.
func argvOf(task uxTask) []string {
	args := task.moduleValue()
	if args == nil || args.Kind != yaml.MappingNode {
		return nil
	}
	argv := mappingValue(args, "argv")
	if argv == nil {
		return nil
	}
	return strings.Split(nodeText(argv), "\n")
}

// writes is whether a task can change the machine: a module that writes, or a command whose
// changed_when is not the constant false.
func writes(task uxTask) bool {
	switch task.module {
	case "copy", "template", "file", "tempfile", "lineinfile", "blockinfile", "get_url", "unarchive":
		return true
	case modCommand, modShell:
		changes, plain := boolOf(mappingValue(task.node, "changed_when"))
		return !plain || changes
	}
	return false
}

// The boot-image play installs and upgrades nothing: no package task, no CUDA, no akmods. It
// finds the next boot's kernel the one way the repository has and runs the shared tasks.
func TestTheBootImagePlayOnlyFindsTheKernelAndRunsTheSharedTasks(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaBootImagePlay)
	for _, task := range tasks {
		if packageModules[task.module] || task.module == "rpm_key" || task.module == "yum_repository" {
			t.Errorf("line %s: a %s task in the boot-image play: it must install and upgrade nothing", task.line(), task.module)
		}
		text := strings.ToLower(scalarText(task.node))
		for _, word := range []string{"cuda", "akmods", "dnf"} {
			if strings.Contains(text, word) {
				t.Errorf("line %s: the boot-image play's task names %q: no CUDA, no akmods, no dnf", task.line(), word)
			}
		}
	}
	kernel := includeIndex(tasks, "{{ root_dir }}/tasks/boot-kernel-version.yml")
	image := includeIndex(tasks, bootImageTasksRef)
	if kernel < 0 || image < 0 || kernel > image {
		t.Fatalf("the play must include tasks/boot-kernel-version.yml, then tasks/nvidia-boot-image.yml (indexes %d, %d)", kernel, image)
	}
}

// play-nvidia runs the same tasks file (DRY): its own copy of the block is gone.
func TestPlayNvidiaIncludesTheSharedBootImageTasks(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaPlay)
	if includeIndex(tasks, bootImageTasksRef) < 0 {
		t.Fatalf("%s does not include %s", nvidiaPlay, bootImageTasksRef)
	}
	for _, task := range tasks {
		if slices.Contains(argvOf(task), "lsinitrd") || mappingValue(task.moduleValue(), "dest") != nil &&
			strings.Contains(scalarValue(task.moduleValue(), "dest"), "omit-nouveau") {
			t.Errorf("line %s: play-nvidia still carries its own copy of the boot-image tasks", task.line())
		}
	}
}

// The shared tasks file reads, builds and moves; it installs nothing and runs no akmods.
func TestTheBootImageTasksInstallNothing(t *testing.T) {
	for _, task := range runOrderTasks(t, nvidiaBootImageFile) {
		if packageModules[task.module] {
			t.Errorf("line %s: a %s task in the boot-image tasks", task.line(), task.module)
		}
		if strings.Contains(scalarText(task.node), "akmods") {
			t.Errorf("line %s: the boot-image tasks run akmods", task.line())
		}
	}
}

// The next boot's kernel is the newest installed set (update-only --newest-kernel, the floor's
// own rule), and it must be the one grubby boots by default: a pinned older default needs a
// person, so the tasks refuse before anything is written.
func TestTheBootImageTasksAssertTheNewestKernelIsTheDefaultBeforeAnyWrite(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaBootImageFile)
	probe := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Read the newest installed kernel")]
	if argv := argvOf(probe); len(argv) != 2 || argv[0] != "/usr/local/bin/update-only" || argv[1] != "--newest-kernel" {
		t.Errorf("the newest-kernel read runs %q, want [/usr/local/bin/update-only --newest-kernel]", argv)
	}
	assertReadOnlyProbe(t, probe, "the newest-kernel read")
	installed := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Assert update-only is installed")]
	if !strings.Contains(scalarText(installed.node), "play-basic-configs.yml") {
		t.Error("a missing update-only must fail naming play-basic-configs.yml, which installs it")
	}
	agree := taskIndex(t, tasks, nvidiaBootImageFile, "Assert the newest installed kernel is the one the next boot runs")
	text := tasks[agree].checkText()
	if !strings.Contains(text, "boot_kernel_version") || !strings.Contains(text, "nvidia_newest_kernel.stdout") {
		t.Errorf("the agreement assert must compare update-only's answer with boot_kernel_version, got %q", text)
	}
	for i, task := range tasks[:agree] {
		if writes(task) {
			t.Errorf("task %d (line %s) can write before the kernels are compared", i, task.line())
		}
	}
	record := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Record the kernel whose initramfs is judged")]
	if !strings.Contains(scalarText(record.node), "nvidia_newest_kernel.stdout") {
		t.Error("nvidia_kver must be the version update-only named")
	}
}

// The module probe names the kernel it checked, so a probe of another kernel cannot pass for it.
func TestTheModuleProbeNamesTheKernelItChecked(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaBootImageFile)
	probe := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Read the proprietary NVIDIA module built for that kernel")]
	script := scalarText(probe.node)
	for _, want := range []string{"/lib/modules/$KVER/extra/nvidia/nvidia.ko", "modinfo", "NONE", "$KVER"} {
		if !strings.Contains(script, want) {
			t.Errorf("the module probe has no %q", want)
		}
	}
	assertReadOnlyProbe(t, probe, "the module probe")
	blacklist := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Assert neither nouveau nor nova_core can drive the display")]
	if !strings.Contains(blacklist.checkText(), "nvidia_kver") {
		t.Errorf("the blacklist assert must check the module probe named nvidia_kver: %q", blacklist.checkText())
	}
}

// dracut writes the new image to a temporary file outside /boot, never into /boot.
func TestDracutBuildsTheImageOutsideBoot(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaBootImageFile)
	tmp := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Make a temporary file for the new image outside /boot")]
	if tmp.module != "tempfile" || argText(tmp, "path") != "/var/tmp" {
		t.Errorf("the temporary file must be an ansible.builtin.tempfile on /var/tmp, got %s path %q", tmp.module, argText(tmp, "path"))
	}
	build := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Build the next boot kernel's initramfs")]
	argv := argvOf(build)
	if len(argv) != 5 || argv[0] != "dracut" || argv[1] != "-f" || argv[2] != "--kver" {
		t.Fatalf("the build runs %q, want [dracut -f --kver <kver> <temporary file>]", argv)
	}
	if out := argv[4]; strings.HasPrefix(out, "/boot") || !strings.Contains(out, argRegister(tmp)+".path") {
		t.Errorf("dracut's output %q must be the temporary file's path, outside /boot", out)
	}
	if value, plain := boolOf(mappingValue(build.node, keyCheckMode)); plain && !value {
		t.Error("the dracut build has check_mode: false: a dry run builds nothing")
	}
}

// The room in /boot is judged by the size of the image just built, which sits beside the old
// one until the rename, plus a margin; the old test (the largest current image) refused a
// laptop whose new image would have fitted.
func TestTheBootRoomAssertUsesTheBuiltImagesSize(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaBootImageFile)
	built := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Read the built image")]
	room := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Assert /boot has room for the new image")]
	text := room.checkText()
	if !strings.Contains(text, argRegister(built)+".stat.size") || !strings.Contains(text, "8388608") {
		t.Errorf("the /boot room assert must compare the free space with the built image's size plus 8 MiB, got %q", text)
	}
	if strings.Contains(text, "nvidia_initramfs_images") {
		t.Errorf("the /boot room assert still sizes by the current images: %q", text)
	}
	free := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Read the free space in /boot")]
	assertReadOnlyProbe(t, free, "the /boot free-space read")
	tmpRoom := taskIndex(t, tasks, nvidiaBootImageFile, "Assert there is room to build the image outside /boot")
	build := taskIndex(t, tasks, nvidiaBootImageFile, "Build the next boot kernel's initramfs")
	if tmpRoom > build {
		t.Error("the room where the image is built must be asserted before dracut runs")
	}
	tmpFree := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Read the free space where the image is built")]
	assertReadOnlyProbe(t, tmpFree, "the build directory's free-space read")
}

// A failed dracut reaches its fail message before anything in /boot is written: the room
// check, the copy and the rename all come after the assert on dracut's exit status.
func TestNothingInBootIsWrittenBeforeDracutsStatusIsChecked(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaBootImageFile)
	rcAssert := taskIndex(t, tasks, nvidiaBootImageFile, "Assert dracut built the image")
	if text := tasks[rcAssert].checkText(); !strings.Contains(text, "nvidia_dracut.rc == 0") {
		t.Errorf("the dracut assert must test nvidia_dracut.rc == 0, got %q", text)
	}
	if msg := scalarText(tasks[rcAssert].node); !strings.Contains(msg, "/boot was not touched") {
		t.Error("the dracut failure message must say /boot was not touched")
	}
	for i, task := range tasks[:rcAssert] {
		if writes(task) && strings.Contains(scalarText(task.moduleValue()), "/boot") {
			t.Errorf("task %d (line %s) writes into /boot before dracut's status is checked", i, task.line())
		}
	}
	for _, name := range []string{"Assert /boot has room for the new image", "Copy the new image into /boot", "Move the new image over"} {
		if taskIndex(t, tasks, nvidiaBootImageFile, name) < rcAssert {
			t.Errorf("%q comes before the dracut assert", name)
		}
	}
}

// The copy lands in /boot under a temporary name, is checked whole, and only then is renamed
// within /boot over the image (a rename cannot cross filesystems); mode 0600 root:root.
func TestTheNewImageIsCheckedInBootThenRenamedWithinBoot(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaBootImageFile)
	cp := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Copy the new image into /boot")]
	staged := argText(cp, "dest")
	if cp.module != "copy" || !strings.HasPrefix(staged, "/boot/") || staged == "/boot/initramfs-{{ nvidia_kver }}.img" {
		t.Fatalf("the copy must go to a temporary name inside /boot, got %s dest %q", cp.module, staged)
	}
	if argText(cp, "mode") != "0600" || argText(cp, "owner") != "root" || argText(cp, "group") != "root" {
		t.Error("the copy must be mode 0600 root:root, as Fedora's images are")
	}
	check := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Assert the copy in /boot is whole")].checkText()
	for _, want := range []string{"stat.size ==", "rc == 0", "nouveau.ko", "nova_core.ko"} {
		if !strings.Contains(check, want) {
			t.Errorf("the copy check has no %q: %q", want, check)
		}
	}
	mv := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Move the new image over")]
	argv := argvOf(mv)
	if len(argv) < 3 || argv[0] != "mv" || argv[len(argv)-2] != staged || argv[len(argv)-1] != "/boot/initramfs-{{ nvidia_kver }}.img" {
		t.Errorf("the final move must be mv <temporary name in /boot> /boot/initramfs-<kver>.img, got %q", argv)
	}
	for _, task := range []uxTask{cp, mv} {
		if value, plain := boolOf(mappingValue(task.node, keyCheckMode)); plain && !value {
			t.Errorf("line %s has check_mode: false: a dry run writes nothing", task.line())
		}
	}
	if !strings.Contains(whenText(mappingValue(cp.enclosing[len(cp.enclosing)-1], "when")), "not ansible_check_mode") {
		t.Error("the build, copy and move must be in a block skipped under --check")
	}
}

// Both temporary files are removed on every path, a half-written copy in /boot included.
func TestBothTemporaryImagesAreRemovedOnEveryPath(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaBootImageFile)
	cp := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Copy the new image into /boot")]
	block := cp.enclosing[len(cp.enclosing)-1]
	always := mappingValue(block, keyAlways)
	if always == nil {
		t.Fatal("the block that writes into /boot has no always: a failed copy would leave its half in /boot")
	}
	text := scalarText(always)
	tmp := tasks[taskIndex(t, tasks, nvidiaBootImageFile, "Make a temporary file for the new image outside /boot")]
	for _, want := range []string{argText(cp, "dest"), argRegister(tmp) + ".path", "absent"} {
		if !strings.Contains(text, want) {
			t.Errorf("the always section does not remove %q:\n%s", want, text)
		}
	}
}

// play-nvidia's system upgrade holds the kernel back while /boot is under its floor, by
// update-only's own check; a missing update-only (any other exit) stops the play.
func TestPlayNvidiaHoldsTheKernelBackBelowTheBootFloor(t *testing.T) {
	tasks := runOrderTasks(t, nvidiaPlay)
	probeAt := taskIndex(t, tasks, nvidiaPlay, "Ask whether /boot is under its floor")
	probe := tasks[probeAt]
	if argv := argvOf(probe); len(argv) != 2 || argv[0] != "/usr/local/bin/update-only" || argv[1] != "--boot-floor" {
		t.Errorf("the floor probe runs %q, want [/usr/local/bin/update-only --boot-floor]", argv)
	}
	assertReadOnlyProbe(t, probe, "the floor probe")
	if fw, plain := boolOf(mappingValue(probe.node, "failed_when")); !plain || fw {
		t.Error("the floor probe reads its own exit status: failed_when: false, with the assert after it")
	}
	contract := tasks[taskIndex(t, tasks, nvidiaPlay, "Assert the /boot floor was read")]
	if text := contract.checkText(); !strings.Contains(text, argRegister(probe)+".rc in [0, 1]") {
		t.Errorf("the floor assert must reject every exit but 0 and 1 (2 is a missing or broken update-only): %q", text)
	}
	if !strings.Contains(scalarText(contract.node), "play-basic-configs.yml") {
		t.Error("the floor assert must name play-basic-configs.yml, which installs update-only")
	}
	upgradeAt := taskIndex(t, tasks, nvidiaPlay, "Update system packages")
	if upgradeAt < probeAt {
		t.Fatal("the floor is read after the upgrade it decides")
	}
	exclude := scalarText(mappingValue(tasks[upgradeAt].moduleValue(), "exclude"))
	if !strings.Contains(exclude, "kernel*") || !strings.Contains(exclude, argRegister(probe)+".rc") {
		t.Errorf("the upgrade's exclude must hold kernel* back by the floor probe's exit status, got %q", exclude)
	}
}

// assertReadOnlyProbe holds a probe whose result later tasks read to check_mode: false and
// changed_when: false, so --check runs it and reports no change.
func assertReadOnlyProbe(t *testing.T, task uxTask, what string) {
	t.Helper()
	if value, plain := boolOf(mappingValue(task.node, keyCheckMode)); !plain || value {
		t.Errorf("%s needs check_mode: false: --check reads the machine too", what)
	}
	if value, plain := boolOf(mappingValue(task.node, "changed_when")); !plain || value {
		t.Errorf("%s needs changed_when: false: it only reads", what)
	}
}
