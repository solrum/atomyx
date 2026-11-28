package setup

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const projectDir = "/work/platforms/ios-agent"

var pbxprojPath = filepath.Join(projectDir, "AtomyxDriver.xcodeproj", "project.pbxproj")

// pbxproj returns a project file whose host app configurations carry
// hostID and whose test runner configurations carry runnerID, laid out
// the way the generator writes them.
func pbxproj(hostID, runnerID string) string {
	block := func(id, product string) string {
		return "\t\tAAAA /* Debug */ = {\n\t\t\tisa = XCBuildConfiguration;\n\t\t\tbuildSettings = {\n" +
			"\t\t\t\tLD_RUNPATH_SEARCH_PATHS = (\n\t\t\t\t\t\"$(inherited)\",\n\t\t\t\t);\n" +
			"\t\t\t\tPRODUCT_BUNDLE_IDENTIFIER = " + id + ";\n" +
			"\t\t\t\tPRODUCT_NAME = " + product + ";\n" +
			"\t\t\t};\n\t\t\tname = Debug;\n\t\t};\n"
	}
	return "// !$*UTF8*$!\n{\n" + block(hostID, "AtomyxHostApp") + block(runnerID, `"$(TARGET_NAME)"`) + block(hostID, "AtomyxHostApp") + "}\n"
}

// fakeProjectFiles serves file contents by path. A path it does not
// hold is missing, reported the way the operating system reports it.
type fakeProjectFiles struct {
	files map[string]string
	err   error
}

func (f *fakeProjectFiles) ReadProjectFile(path string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	content, ok := f.files[path]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return []byte(content), nil
}

// fakeGenerator records each command and, when it succeeds, writes the
// project the generate target would write for the BUNDLE_ID argument.
type fakeGenerator struct {
	files    *fakeProjectFiles
	output   string
	err      error
	writeID  string
	commands []string
}

func (g *fakeGenerator) RunHostCommand(_ context.Context, name string, args ...string) (string, error) {
	g.commands = append(g.commands, name+" "+strings.Join(args, " "))
	if g.err != nil {
		return g.output, g.err
	}
	id := g.writeID
	for _, arg := range args {
		if value, ok := strings.CutPrefix(arg, "BUNDLE_ID="); ok && id == "" {
			id = value
		}
	}
	if g.files.files == nil {
		g.files.files = map[string]string{}
	}
	g.files.files[pbxprojPath] = pbxproj(id, id)
	return g.output, nil
}

func TestHostAppBundleIDs(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{"host app ids only, listed once", pbxproj("com.example.host", "com.example.runner"), []string{"com.example.host"}},
		{"quoted value", strings.ReplaceAll(pbxproj("com.example.host", "x"), "= com.example.host;", `= "com.example.host";`), []string{"com.example.host"}},
		{"two host app ids", pbxproj("a.one", "x") + pbxproj("b.two", "x"), []string{"a.one", "b.two"}},
		{"no host app target", strings.ReplaceAll(pbxproj("a.one", "x"), "AtomyxHostApp", "Other"), nil},
		{"empty", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HostAppBundleIDs(tc.content); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("HostAppBundleIDs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIOSProjectStepCheck(t *testing.T) {
	withXcodegen := fakeLocator{"xcodegen": "/opt/bin/xcodegen"}
	generated := map[string]string{pbxprojPath: pbxproj(DefaultIOSBundleID, DefaultIOSBundleID)}
	mine := map[string]string{pbxprojPath: pbxproj("com.example.mine", "com.example.mine")}
	cases := []struct {
		name     string
		cfg      IOSProjectConfig
		tools    fakeLocator
		files    *fakeProjectFiles
		status   Status
		contains []string
	}{
		{"generated with the default id", IOSProjectConfig{ProjectDir: projectDir}, fakeLocator{}, &fakeProjectFiles{files: generated}, StatusOK, []string{DefaultIOSBundleID}},
		{"requested id with spaces around it", IOSProjectConfig{ProjectDir: projectDir, BundleID: " " + DefaultIOSBundleID + "\n"}, fakeLocator{}, &fakeProjectFiles{files: generated}, StatusOK, nil},
		{"team is not compared", IOSProjectConfig{ProjectDir: projectDir, DevTeam: "TTTTT11111"}, fakeLocator{}, &fakeProjectFiles{files: generated}, StatusOK, nil},
		{"directory not found", IOSProjectConfig{}, withXcodegen, &fakeProjectFiles{}, StatusManual, []string{"export ATOMYX_IOS_DRIVER_DIR="}},
		{"not generated", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, &fakeProjectFiles{}, StatusManual, []string{"has not been generated", "without --check"}},
		{"not generated and no xcodegen", IOSProjectConfig{ProjectDir: projectDir}, fakeLocator{}, &fakeProjectFiles{}, StatusManual, []string{"xcodegen was not found", "brew install xcodegen"}},
		{"generated for another id", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, withXcodegen, &fakeProjectFiles{files: generated}, StatusManual, []string{"carries the bundle id " + DefaultIOSBundleID, "com.example.mine is requested"}},
		{"another id and no xcodegen", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, fakeLocator{}, &fakeProjectFiles{files: generated}, StatusManual, []string{"brew install xcodegen"}},
		{"read error", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, &fakeProjectFiles{err: errors.New("permission denied")}, StatusFailed, []string{"permission denied", "is readable"}},
		{"requested id matches", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, fakeLocator{}, &fakeProjectFiles{files: mine}, StatusOK, []string{"com.example.mine"}},
		{"blank request counts as none", IOSProjectConfig{ProjectDir: projectDir, BundleID: "  "}, withXcodegen, &fakeProjectFiles{files: mine}, StatusOK, []string{"is kept"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gen := &fakeGenerator{files: tc.files}
			got := NewIOSProjectStep(tc.cfg, tc.tools, tc.files, gen).Check(context.Background())
			assertResult(t, got, tc.status, tc.contains)
			if len(gen.commands) != 0 {
				t.Errorf("check ran %v, want no command", gen.commands)
			}
		})
	}
}

func TestIOSProjectStepFix(t *testing.T) {
	withXcodegen := fakeLocator{"xcodegen": "/opt/bin/xcodegen"}
	cases := []struct {
		name     string
		cfg      IOSProjectConfig
		tools    fakeLocator
		existing string
		gen      fakeGenerator
		status   Status
		command  string
		contains []string
	}{
		{"generates with the default id", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, "", fakeGenerator{}, StatusFixed, "make -C " + projectDir + " generate BUNDLE_ID=" + DefaultIOSBundleID, []string{"generated", DefaultIOSBundleID}},
		{"passes the requested id and team", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine", DevTeam: "TTTTT11111"}, withXcodegen, "", fakeGenerator{}, StatusFixed, "make -C " + projectDir + " generate BUNDLE_ID=com.example.mine DEV_TEAM=TTTTT11111", []string{"com.example.mine"}},
		{"no xcodegen installs nothing", IOSProjectConfig{ProjectDir: projectDir}, fakeLocator{}, "", fakeGenerator{}, StatusManual, "", []string{"brew install xcodegen"}},
		{"directory not found", IOSProjectConfig{}, withXcodegen, "", fakeGenerator{}, StatusManual, "", []string{"ATOMYX_IOS_DRIVER_DIR"}},
		{"generator fails", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, "", fakeGenerator{output: "Generating project\nSpec validation error: bad target\n", err: errors.New("exit status 2")}, StatusFailed, "make -C " + projectDir + " generate BUNDLE_ID=" + DefaultIOSBundleID, []string{"exit status 2", "Spec validation error: bad target"}},
		{"generated project carries another id", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, withXcodegen, "", fakeGenerator{writeID: "com.example.other"}, StatusFailed, "make -C " + projectDir + " generate BUNDLE_ID=com.example.mine", []string{"com.example.other"}},
		{"requested id regenerates a project for another id", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, withXcodegen, DefaultIOSBundleID, fakeGenerator{}, StatusFixed, "make -C " + projectDir + " generate BUNDLE_ID=com.example.mine", []string{"com.example.mine"}},
		{"none requested never overwrites another id", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, "com.example.team", fakeGenerator{}, StatusOK, "", []string{"com.example.team", "is kept", "export ATOMYX_BUNDLE_ID="}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := &fakeProjectFiles{}
			if tc.existing != "" {
				files.files = map[string]string{pbxprojPath: pbxproj(tc.existing, tc.existing)}
			}
			gen := tc.gen
			gen.files = files
			got := NewIOSProjectStep(tc.cfg, tc.tools, files, &gen).Fix(context.Background())
			assertResult(t, got, tc.status, tc.contains)
			if tc.existing != "" && tc.command == "" {
				if kept := HostAppBundleIDs(files.files[pbxprojPath]); !reflect.DeepEqual(kept, []string{tc.existing}) {
					t.Errorf("project bundle ids = %v, want %s kept", kept, tc.existing)
				}
			}
			want := []string(nil)
			if tc.command != "" {
				want = []string{tc.command}
			}
			if !reflect.DeepEqual(gen.commands, want) {
				t.Errorf("commands = %v, want %v", gen.commands, want)
			}
		})
	}
}

// TestIOSProjectStepBundleIDMatrix pins the regeneration rule for every
// kind of project with and without a requested bundle id: with none
// requested, an existing project is never regenerated and only a
// missing one is generated, and no message claims a request.
func TestIOSProjectStepBundleIDMatrix(t *testing.T) {
	const keptRemedy = "To generate it for another bundle id, run export ATOMYX_BUNDLE_ID=<bundle id>, then run atomyx setup again."
	projects := map[string]string{
		"one id":     pbxproj("com.example.team", "com.example.team"),
		"several":    pbxproj("a.debug", "x") + pbxproj("b.release", "x"),
		"unreadable": "{}",
	}
	cases := []struct {
		project   string
		requested string
		status    Status
		message   string
		remedy    string
		generates string
	}{
		{"one id", "", StatusOK, "the iOS driver project carries the bundle id com.example.team, and no bundle id is requested, so it is kept", keptRemedy, ""},
		{"several", "", StatusOK, "the iOS driver project carries the bundle ids a.debug, b.release, and no bundle id is requested, so it is kept", keptRemedy, ""},
		{"unreadable", "", StatusOK, "the iOS driver project carries no host app bundle id that could be read, and no bundle id is requested, so it is kept", keptRemedy, ""},
		{"missing", "", StatusManual, "the iOS driver project has not been generated in " + projectDir, "", DefaultIOSBundleID},
		{"one id", "com.example.team", StatusOK, "the iOS driver project is generated for the bundle id com.example.team", "", ""},
		{"one id", "com.example.mine", StatusManual, "the iOS driver project carries the bundle id com.example.team, and com.example.mine is requested", "", "com.example.mine"},
		{"several", "a.debug", StatusManual, "the iOS driver project carries the bundle ids a.debug, b.release, and a.debug is requested", "", "a.debug"},
		{"unreadable", "com.example.mine", StatusManual, "the iOS driver project carries no host app bundle id that could be read, and com.example.mine is requested", "", "com.example.mine"},
		{"missing", "com.example.mine", StatusManual, "the iOS driver project has not been generated in " + projectDir, "", "com.example.mine"},
	}
	withXcodegen := fakeLocator{"xcodegen": "/opt/bin/xcodegen"}
	for _, tc := range cases {
		t.Run(tc.project+" requested "+tc.requested, func(t *testing.T) {
			newFiles := func() *fakeProjectFiles {
				files := &fakeProjectFiles{files: map[string]string{}}
				if content, ok := projects[tc.project]; ok {
					files.files[pbxprojPath] = content
				}
				return files
			}
			cfg := IOSProjectConfig{ProjectDir: projectDir, BundleID: tc.requested}

			files := newFiles()
			check := NewIOSProjectStep(cfg, withXcodegen, files, &fakeGenerator{files: files}).Check(context.Background())
			if check.Status != tc.status || check.Message != tc.message {
				t.Errorf("check = %s %q, want %s %q", check.Status, check.Message, tc.status, tc.message)
			}
			if tc.remedy != "" && check.Remedy != tc.remedy {
				t.Errorf("check remedy = %q, want %q", check.Remedy, tc.remedy)
			}
			if tc.requested == "" && strings.Contains(check.Message+check.Remedy, " is requested") && !strings.Contains(check.Message, "no bundle id is requested") {
				t.Errorf("check %+v claims a requested bundle id although none was requested", check)
			}

			files = newFiles()
			before := files.files[pbxprojPath]
			gen := &fakeGenerator{files: files}
			fix := NewIOSProjectStep(cfg, withXcodegen, files, gen).Fix(context.Background())
			if tc.generates == "" {
				if len(gen.commands) != 0 || files.files[pbxprojPath] != before {
					t.Errorf("fix ran %v and changed the project, want it kept", gen.commands)
				}
				if fix.Status != StatusOK {
					t.Errorf("fix status = %s, want ok: %+v", fix.Status, fix)
				}
				return
			}
			want := []string{"make -C " + projectDir + " generate BUNDLE_ID=" + tc.generates}
			if !reflect.DeepEqual(gen.commands, want) || fix.Status != StatusFixed {
				t.Errorf("fix = %+v with commands %v, want fixed with %v", fix, gen.commands, want)
			}
		})
	}
}

func TestIOSProjectStepFixWithoutRequestDoesNotRegenerateAnUnreadableFile(t *testing.T) {
	files := &fakeProjectFiles{err: errors.New("permission denied")}
	gen := &fakeGenerator{files: files}
	got := NewIOSProjectStep(IOSProjectConfig{ProjectDir: projectDir}, fakeLocator{"xcodegen": "/x"}, files, gen).Fix(context.Background())
	assertResult(t, got, StatusFailed, []string{"could not read the iOS driver project", "permission denied"})
	if len(gen.commands) != 0 {
		t.Errorf("fix ran %v, want no command", gen.commands)
	}
}

func TestIOSProjectStepFixThatCannotReadBackFails(t *testing.T) {
	files := &fakeProjectFiles{err: errors.New("permission denied")}
	gen := &fakeGenerator{files: files}
	got := NewIOSProjectStep(IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, fakeLocator{"xcodegen": "/x"}, files, gen).Fix(context.Background())
	assertResult(t, got, StatusFailed, []string{"could not read it back", "permission denied"})
}

func assertResult(t *testing.T, got Result, status Status, contains []string) {
	t.Helper()
	if got.Status != status {
		t.Fatalf("status = %s, want %s: %+v", got.Status, status, got)
	}
	text := got.Message + " " + got.Remedy
	for _, want := range contains {
		if !strings.Contains(text, want) {
			t.Errorf("result %+v does not contain %q", got, want)
		}
	}
	if status != StatusOK && status != StatusFixed && got.Remedy == "" {
		t.Error("a result that is not satisfied needs a remedy")
	}
}

func TestIOSProjectStepPrebuiltRunnerNeedsNoProject(t *testing.T) {
	generator := &fakeGenerator{files: &fakeProjectFiles{}}
	step := NewIOSProjectStep(IOSProjectConfig{Prebuilt: true}, fakeLocator{}, generator.files, generator)

	for name, result := range map[string]Result{"check": step.Check(context.Background()), "fix": step.Fix(context.Background())} {
		if result.Status != StatusOK {
			t.Errorf("%s: status = %v, want OK", name, result.Status)
		}
	}
	if len(generator.commands) != 0 {
		t.Errorf("the prebuilt runner generated a project: %v", generator.commands)
	}
}
