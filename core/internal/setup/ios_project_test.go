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
	twoIDs := map[string]string{pbxprojPath: pbxproj("a.one", "x") + pbxproj("b.two", "x")}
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
		{"generated for another id", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, withXcodegen, &fakeProjectFiles{files: generated}, StatusManual, []string{"generated for the bundle id " + DefaultIOSBundleID, "com.example.mine is requested"}},
		{"another id and no xcodegen", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, fakeLocator{}, &fakeProjectFiles{files: generated}, StatusManual, []string{"brew install xcodegen"}},
		{"bundle id unreadable", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, &fakeProjectFiles{files: map[string]string{pbxprojPath: "{}"}}, StatusManual, []string{"could not be read"}},
		{"read error", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, &fakeProjectFiles{err: errors.New("permission denied")}, StatusFailed, []string{"permission denied", "is readable"}},
		{"requested id matches", IOSProjectConfig{ProjectDir: projectDir, BundleID: "com.example.mine"}, fakeLocator{}, &fakeProjectFiles{files: mine}, StatusOK, []string{"com.example.mine"}},
		{"none requested keeps another id", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, &fakeProjectFiles{files: mine}, StatusOK, []string{"generated for the bundle id com.example.mine", "is kept", "export ATOMYX_BUNDLE_ID="}},
		{"blank request counts as none", IOSProjectConfig{ProjectDir: projectDir, BundleID: "  "}, withXcodegen, &fakeProjectFiles{files: mine}, StatusOK, []string{"is kept"}},
		{"none requested and two ids", IOSProjectConfig{ProjectDir: projectDir}, withXcodegen, &fakeProjectFiles{files: twoIDs}, StatusManual, []string{"a.one, b.two", DefaultIOSBundleID + " is requested"}},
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

func TestIOSProjectStepFixThatCannotReadBackFails(t *testing.T) {
	files := &fakeProjectFiles{err: errors.New("permission denied")}
	gen := &fakeGenerator{files: files}
	got := NewIOSProjectStep(IOSProjectConfig{ProjectDir: projectDir}, fakeLocator{"xcodegen": "/x"}, files, gen).Fix(context.Background())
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
