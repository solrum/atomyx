package device

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dev.atomyx/internal/diag"
)

type fakeBooter struct {
	platform   Platform
	candidates []BootCandidate
	err        error
	booted     []string
	bootErr    error
}

func (f *fakeBooter) Platform() Platform { return f.platform }

func (f *fakeBooter) Candidates(context.Context) ([]BootCandidate, error) {
	return f.candidates, f.err
}

func (f *fakeBooter) Boot(_ context.Context, c BootCandidate, _ time.Duration) (string, error) {
	f.booted = append(f.booted, c.ID)
	return "device-of-" + c.ID, f.bootErr
}

func bootCodeOf(t *testing.T, err error) string {
	t.Helper()
	var coded diag.Coded
	if !errors.As(err, &coded) {
		t.Fatalf("error %v carries no code", err)
	}
	return coded.Code()
}

func TestBootDeviceBootsAStoppedDeviceByName(t *testing.T) {
	ios := &fakeBooter{platform: PlatformIOS, candidates: []BootCandidate{{Platform: PlatformIOS, ID: "UDID-1", Name: "iPhone 16"}}}
	out, err := BootDevice(context.Background(), []Booter{ios}, "iphone 16", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if out.AlreadyBooted || out.DeviceID != "device-of-UDID-1" || len(ios.booted) != 1 {
		t.Fatalf("outcome = %+v, booted = %v", out, ios.booted)
	}
}

func TestBootDeviceReportsARunningDeviceWithoutBooting(t *testing.T) {
	ios := &fakeBooter{platform: PlatformIOS, candidates: []BootCandidate{{Platform: PlatformIOS, ID: "UDID-1", Name: "iPhone 16", DeviceID: "UDID-1", Booted: true}}}
	out, err := BootDevice(context.Background(), []Booter{ios}, "UDID-1", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !out.AlreadyBooted || out.DeviceID != "UDID-1" || len(ios.booted) != 0 {
		t.Fatalf("outcome = %+v, booted = %v", out, ios.booted)
	}
}

func TestBootDeviceUnknownNameIsNotFound(t *testing.T) {
	ios := &fakeBooter{platform: PlatformIOS}
	_, err := BootDevice(context.Background(), []Booter{ios}, "nope", "", 0)
	if got := bootCodeOf(t, err); got != diag.CodeDeviceNotFound {
		t.Fatalf("code = %s", got)
	}
}

func TestBootDeviceBlankRefIsInvalid(t *testing.T) {
	_, err := BootDevice(context.Background(), nil, "  ", "", 0)
	if got := bootCodeOf(t, err); got != diag.CodeInvalidArgument {
		t.Fatalf("code = %s", got)
	}
}

func TestBootDeviceSharedNameAcrossPlatformsIsAmbiguousUntilScoped(t *testing.T) {
	ios := &fakeBooter{platform: PlatformIOS, candidates: []BootCandidate{{Platform: PlatformIOS, ID: "UDID-1", Name: "Pixel"}}}
	android := &fakeBooter{platform: PlatformAndroid, candidates: []BootCandidate{{Platform: PlatformAndroid, ID: "avd-1", Name: "Pixel"}}}
	booters := []Booter{ios, android}
	_, err := BootDevice(context.Background(), booters, "Pixel", "", 0)
	if got := bootCodeOf(t, err); got != diag.CodeInvalidArgument || !strings.Contains(err.Error(), "ios UDID-1") {
		t.Fatalf("err = %v", err)
	}
	if _, err := BootDevice(context.Background(), booters, "Pixel", PlatformAndroid, 0); err != nil {
		t.Fatal(err)
	}
	if len(ios.booted) != 0 || len(android.booted) != 1 {
		t.Fatalf("booted ios %v android %v", ios.booted, android.booted)
	}
}

func TestBootDeviceIDMatchBeatsNameMatch(t *testing.T) {
	ios := &fakeBooter{platform: PlatformIOS, candidates: []BootCandidate{
		{Platform: PlatformIOS, ID: "UDID-1", Name: "iPhone 16"},
		{Platform: PlatformIOS, ID: "UDID-2", Name: "iPhone 16"},
	}}
	if _, err := BootDevice(context.Background(), []Booter{ios}, "UDID-2", "", 0); err != nil {
		t.Fatal(err)
	}
	if len(ios.booted) != 1 || ios.booted[0] != "UDID-2" {
		t.Fatalf("booted = %v", ios.booted)
	}
}

func TestBootDeviceSkipsAPlatformWhoseToolingFailsWhenAnotherMatches(t *testing.T) {
	broken := &fakeBooter{platform: PlatformAndroid, err: errors.New("emulator missing")}
	ios := &fakeBooter{platform: PlatformIOS, candidates: []BootCandidate{{Platform: PlatformIOS, ID: "UDID-1", Name: "iPhone 16"}}}
	if _, err := BootDevice(context.Background(), []Booter{broken, ios}, "iPhone 16", "", 0); err != nil {
		t.Fatal(err)
	}
	_, err := BootDevice(context.Background(), []Booter{broken, ios}, "other", "", 0)
	if err == nil || err.Error() != "emulator missing" {
		t.Fatalf("err = %v", err)
	}
}

func TestBootDeviceBlockedCandidateReturnsItsError(t *testing.T) {
	blocked := errors.New("runtime missing")
	ios := &fakeBooter{platform: PlatformIOS, candidates: []BootCandidate{{Platform: PlatformIOS, ID: "UDID-1", Name: "Old", Blocked: blocked}}}
	_, err := BootDevice(context.Background(), []Booter{ios}, "Old", "", 0)
	if !errors.Is(err, blocked) || len(ios.booted) != 0 {
		t.Fatalf("err = %v, booted = %v", err, ios.booted)
	}
}
