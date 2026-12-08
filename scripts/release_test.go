package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const changelogHeader = "# Changelog\n\n## [Unreleased]\n"

func releaseScript(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	script, err := filepath.Abs("release.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return string(out), err
}

func releaseRepo(t *testing.T, changelog string, tags ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("release script uses Bash")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(changelog), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range append([][]string{
		{"init", "-q"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "--allow-empty", "-qm", "initial"},
	}, func() [][]string {
		var out [][]string
		for _, tag := range tags {
			out = append(out, []string{"tag", tag})
		}
		return out
	}()...) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

func TestReleaseNextVersion(t *testing.T) {
	for _, tc := range []struct {
		name, unreleased, want string
		tags                   []string
	}{
		{"nothing to release", "", "", []string{"v1.2.3"}},
		{"first release", "\n### Fixed\n\n- x\n", "v0.1.0", nil},
		{"fix is patch", "\n### Fixed\n\n- x\n", "v1.2.4", []string{"v1.2.3"}},
		{"security is patch", "\n### Security\n\n- x\n", "v1.2.4", []string{"v1.2.3"}},
		{"feature is minor", "\n### Added\n\n- x\n\n### Fixed\n\n- y\n", "v1.3.0", []string{"v1.2.3"}},
		{"changed is minor", "\n### Changed\n\n- x\n", "v1.3.0", []string{"v1.2.3"}},
		{"deprecated is minor", "\n### Deprecated\n\n- x\n", "v1.3.0", []string{"v1.2.3"}},
		{"removed is minor", "\n### Removed\n\n- x\n", "v1.3.0", []string{"v1.2.3"}},
		{"heading without entries", "\n### Fixed\n\n", "", []string{"v1.2.3"}},
		{"crlf line endings", "\r\n### Fixed\r\n\r\n- x\r\n", "v1.2.4", []string{"v1.2.3"}},
		{"breaking is major", "\n### Breaking\n\n- x\n", "v2.0.0", []string{"v1.2.3"}},
		{"breaking is minor before 1.0", "\n### Breaking\n\n- x\n", "v0.2.0", []string{"v0.1.0"}},
		{"ignores prerelease tags", "\n### Fixed\n\n- x\n", "v1.2.4", []string{"v1.2.3", "v2.0.0-rc.1"}},
		{"ignores released sections", "\n## [1.2.3] - 2026-01-01\n\n### Breaking\n\n- old\n", "", []string{"v1.2.3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := releaseRepo(t, changelogHeader+tc.unreleased, tc.tags...)
			got, err := releaseScript(t, dir, "next-version")
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(got) != tc.want {
				t.Fatalf("next-version = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReleaseCutAndNotes(t *testing.T) {
	changelog := changelogHeader + "\n### Added\n\n- new thing\n\n## [0.1.0] - 2026-01-01\n\n### Added\n\n- first\n"
	dir := releaseRepo(t, changelog, "v0.1.0")

	if _, err := releaseScript(t, dir, "notes", "v0.2.0"); err == nil {
		t.Fatal("notes must fail for a version without a section")
	}
	if _, err := releaseScript(t, dir, "cut", "v0.2.0", "2026-12-08"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "# Changelog\n\n## [Unreleased]\n\n## [0.2.0] - 2026-12-08\n\n### Added\n\n- new thing\n\n## [0.1.0] - 2026-01-01\n\n### Added\n\n- first\n"
	if string(got) != want {
		t.Fatalf("CHANGELOG.md after cut:\n%s\nwant:\n%s", got, want)
	}

	notes, err := releaseScript(t, dir, "notes", "v0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if notes != "### Added\n\n- new thing\n" {
		t.Fatalf("notes = %q", notes)
	}
	if next, _ := releaseScript(t, dir, "next-version"); next != "" {
		t.Fatalf("nothing is left to release after cut, got %q", next)
	}
	similar := strings.Replace(changelog, "## [0.1.0]", "## [0.2.0-rc.1] - 2026-02-01\n\n- rc\n\n## [0.2.10] - 2026-03-01\n\n- later\n\n## [0.1.0]", 1)
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(similar), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := releaseScript(t, dir, "notes", "v0.2.0"); err == nil {
		t.Fatal("notes must not match 0.2.0-rc.1 or 0.2.10 for 0.2.0")
	}
	if _, err := releaseScript(t, dir, "cut", "v0.2.0"); err == nil {
		t.Fatal("cut without a date must fail with usage")
	}
	if _, err := releaseScript(t, dir, "cut", "v0.2.0", "2026-12-09"); err != nil {
		t.Fatal(err)
	}
	if _, err := releaseScript(t, dir, "cut", "v0.2.0", "2026-12-09"); err == nil {
		t.Fatal("cutting an existing version must fail")
	}
}
