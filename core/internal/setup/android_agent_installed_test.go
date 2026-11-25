package setup

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dev.atomyx/internal/diag"
)

type fakeInstaller struct {
	installed  bool
	checkErr   error
	installErr error
	installs   int
}

func (f *fakeInstaller) AgentInstalled(context.Context, string) (bool, error) {
	return f.installed, f.checkErr
}

func (f *fakeInstaller) InstallAgent(context.Context, string) error {
	f.installs++
	return f.installErr
}

type fakeDigests struct {
	local, installed       string
	localErr, installedErr error
	reads                  int
}

func (f *fakeDigests) LocalAgentDigest(string) (string, error) {
	f.reads++
	return f.local, f.localErr
}

func (f *fakeDigests) InstalledAgentDigest(context.Context, string) (string, error) {
	f.reads++
	return f.installed, f.installedErr
}

const localAPK = "/build/app-debug.apk"

// installedFixture holds one fake per port so a case can both script
// the step and inspect what it did.
type installedFixture struct {
	installer   *fakeInstaller
	reinstaller *fakeReinstaller
	apk         fakeAPK
	digests     *fakeDigests
	services    *fakeAccessibility
}

func newInstalledFixture() installedFixture {
	return installedFixture{
		installer:   &fakeInstaller{installed: true},
		reinstaller: &fakeReinstaller{},
		apk:         fakeAPK{path: localAPK, found: true},
		digests:     &fakeDigests{local: "aa", installed: "aa"},
		services:    &fakeAccessibility{},
	}
}

func (f installedFixture) step() Fixer {
	return NewAndroidAgentInstalledStep("s1", AndroidAgentInstalledDeps{
		Installer: f.installer, Reinstaller: f.reinstaller, APK: f.apk, Digests: f.digests, Services: f.services,
	})
}

func TestAndroidAgentInstalledCheck(t *testing.T) {
	cases := []struct {
		name    string
		arrange func(*installedFixture)
		status  Status
		message string
		remedy  string
	}{
		{"not installed", func(f *installedFixture) { f.installer.installed = false },
			StatusManual, "the agent is not installed on s1", "Run atomyx setup without --check to install it."},
		{"installed state unreadable", func(f *installedFixture) { f.installer.checkErr = errors.New("adb died") },
			StatusFailed, "could not tell whether the agent is installed: adb died", "Check that the device is connected"},
		{"no local APK accepts the installed agent", func(f *installedFixture) { f.apk.found = false },
			StatusOK, "the agent is installed on s1", ""},
		{"matches the local build", func(*installedFixture) {},
			StatusOK, "the agent installed on s1 matches the local build", ""},
		{"differs from the local build", func(f *installedFixture) { f.digests.installed = "bb" },
			StatusManual, "the agent installed on s1 differs from the local build at " + localAPK, "Run atomyx setup without --check to reinstall it."},
		{"device digest unavailable", func(f *installedFixture) { f.digests.installedErr = errors.New("pull refused") },
			StatusOK, "the agent is installed on s1, but whether it matches the local build could not be checked",
			"If you rebuilt the agent, install it with adb -s s1 install -r " + localAPK + ", then run atomyx setup again."},
		{"local digest unavailable", func(f *installedFixture) { f.digests.localErr = errors.New("unreadable") },
			StatusOK, "could not be checked", "install -r " + localAPK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newInstalledFixture()
			tc.arrange(&f)
			got := f.step().Check(context.Background())
			if got.Status != tc.status || !strings.Contains(got.Message, tc.message) || !strings.Contains(got.Remedy, tc.remedy) {
				t.Errorf("Check = %+v, want %s, %q, %q", got, tc.status, tc.message, tc.remedy)
			}
			if tc.remedy == "" && got.Remedy != "" {
				t.Errorf("unexpected remedy %q", got.Remedy)
			}
			if f.installer.installs != 0 || f.reinstaller.calls != 0 {
				t.Error("Check must never install")
			}
			if !f.apk.found && f.digests.reads != 0 {
				t.Errorf("digest reads = %d, want none without a local APK", f.digests.reads)
			}
		})
	}
}

func TestAndroidAgentInstalledFix(t *testing.T) {
	coded := diag.New("INSTALL", "install refused", "Free some space.", nil)
	cases := []struct {
		name                 string
		arrange              func(*installedFixture)
		status               Status
		message, remedy      string
		installs, reinstalls int
	}{
		{"missing agent is installed", func(f *installedFixture) { f.installer.installed = false },
			StatusFixed, "installed the agent on s1", "", 1, 0},
		{"differing agent is reinstalled", func(f *installedFixture) { f.digests.installed = "bb" },
			StatusFixed, "reinstalled the agent on s1 from the local build", "", 0, 1},
		{"install error keeps its own remedy", func(f *installedFixture) { f.installer.installed, f.installer.installErr = false, coded },
			StatusFailed, "could not install the agent: install refused", "Free some space.", 1, 0},
		{"plain install error gets the fallback remedy", func(f *installedFixture) { f.installer.installed, f.installer.installErr = false, errors.New("boom") },
			StatusFailed, "could not install the agent", "allows installs over USB", 1, 0},
		{"reinstall error", func(f *installedFixture) { f.reinstaller.err = errors.New("boom") },
			StatusFailed, "could not reinstall the agent", "allows installs over USB", 0, 1},
		{"no local APK points at the APK step", func(f *installedFixture) { f.installer.installed, f.apk.found = false, false },
			StatusManual, "the agent APK was not found", AndroidAPKStepID, 0, 0},
		{"unreadable services stop before the install", func(f *installedFixture) {
			f.installer.installed, f.services.readErr = false, errors.New("no shell")
		}, StatusFailed, "could not read the enabled accessibility services", "", 0, 0},
		{"unreadable installed state stops before the install", func(f *installedFixture) { f.installer.checkErr = errors.New("adb died") },
			StatusFailed, "could not tell whether the agent is installed", "", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newInstalledFixture()
			tc.arrange(&f)
			got := f.step().Fix(context.Background())
			if got.Status != tc.status || !strings.Contains(got.Message, tc.message) || !strings.Contains(got.Remedy, tc.remedy) {
				t.Errorf("Fix = %+v, want %s, %q, %q", got, tc.status, tc.message, tc.remedy)
			}
			if f.installer.installs != tc.installs || f.reinstaller.calls != tc.reinstalls {
				t.Errorf("installs = %d, reinstalls = %d, want %d and %d", f.installer.installs, f.reinstaller.calls, tc.installs, tc.reinstalls)
			}
		})
	}
}

func TestAndroidAgentInstalledFixStatesTheServicesTheInstallDisabled(t *testing.T) {
	for name, arrange := range map[string]func(*installedFixture){
		"install":   func(f *installedFixture) { f.installer.installed = false },
		"reinstall": func(f *installedFixture) { f.digests.installed = "bb" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newInstalledFixture()
			arrange(&f)
			f.services.others = []string{"com.a/.One", "com.b/.Two"}
			if got := f.step().Fix(context.Background()); !strings.Contains(got.Message, "now disabled: com.a/.One, com.b/.Two") {
				t.Errorf("fix must name the disabled services: %+v", got)
			}
			quiet := newInstalledFixture()
			arrange(&quiet)
			if got := quiet.step().Fix(context.Background()); strings.Contains(got.Message, "disabled") {
				t.Errorf("no previous services means no note: %+v", got)
			}
		})
	}
}
