package scanner

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func TestReadProject(t *testing.T) {
	file := func(content string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(content)} }

	found, err := readProject(fstest.MapFS{
		"go.mod":                    file("module a\n\ngo 1.22.0\n\ntoolchain go1.22.1\n"),
		"tool/go.mod":               file("module b\n\ngo 1.21\n"),
		"testdata/go.mod":           file("go 1.0\n"),
		"package.json":              file(`{"dependencies": {"lodash": "^4"}}`),
		"package-lock.json":         file(`{"packages": {"workspace": {}}}`),
		"tools/package.json":        file(`{"dependencies": {"lodash": "^3"}}`),
		"php/composer.lock.old":     file(""),
		"composer.lock":             file("{}"),
		"app/composer.lock":         file(`{"packages-dev": [{"name": "phpunit/phpunit", "version": "4.8.27"}]}`),
		"api/requirements/base.txt": file("jinja2==2.10\nflask\n"),
		"workspace/package.json":    file(`{"dependencies": {"lodash": "^4"}}`),
		"node_modules/package.json": file("broken"),
		"php/composer.json":         file(`{"require": {"guzzlehttp/guzzle": "^7"}}`),
		"bare/composer.json":        file(`{"require": {"php": "^8", "ext-json": "*"}}`),
		"odd/requirements.txt":      file("-r pins.txt\n-e git+https://example.com/x\n-e .\ndjango==4.*\nflask>=2; python_version == \"3.12\"\nsix==1.0 ; os_name == \"nt\"\n"),
		"py/requirements.txt":       file("# all\n-r base.txt\nflask\nrequests>=2\njinja2==2.10 # pinned\n"),
		"lib/pyproject.toml":        file("[project]\ndependencies = [\n    \"flask\",\n]\n"),
		"empty/pyproject.toml":      file("[project]\ndependencies = []\n"),
		"extra/pyproject.toml":      file("[project.optional-dependencies]\ndev = [\"pytest\"]\n"),
		"group/pyproject.toml":      file("[tool.poetry.group.dev.dependencies]\npytest = \"*\"\n"),
		"locked/pyproject.toml":     file("[tool.poetry.dependencies]\n"),
		"locked/poetry.lock":        file(""),
	})
	if err != nil {
		t.Fatal(err)
	}

	unseen := []string{"pkg:composer/phpunit/phpunit@4.8.27", "pkg:golang/stdlib@1.21.0", "pkg:golang/stdlib@1.22.1", "pkg:pypi/jinja2@2.10"}
	if !slices.Equal(found.unseen, unseen) {
		t.Errorf("unseen = %q, want %q", found.unseen, unseen)
	}
	want := []string{
		"api/requirements/base.txt: 1 without an exact version",
		"extra/pyproject.toml: no lockfile",
		"group/pyproject.toml: no lockfile",
		"lib/pyproject.toml: no lockfile",
		"odd/requirements.txt: 3 without an exact version",
		"odd/requirements.txt: includes odd/pins.txt, which is not read",
		"php/composer.json: no lockfile",
		"py/requirements.txt: 2 without an exact version",
		"py/requirements.txt: includes py/base.txt, which is not read",
		"tools/package.json: no lockfile",
	}
	if !slices.Equal(found.unchecked, want) {
		t.Errorf("unchecked = %q, want %q", found.unchecked, want)
	}
}

func TestStandardLibraryIsMatchedToo(t *testing.T) {
	scanners(t, writesSBOM, `case "$1" in
purl:*) grep -q pkg:golang/stdlib@1.22.1 "${1#purl:}" && echo '{"matches": [{"vulnerability": {"id": "CVE-2", "severity": "High"}, "artifact": {"name": "stdlib", "version": "1.22.1"}}]}' ;;
*) echo '{"matches": []}' ;;
esac`)
	dir := t.TempDir()
	write(t, dir, "go.mod", "module a\n\ngo 1.22.1\n")

	report, err := New("").ScanRepository(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if report.Packages != 3 || len(report.Findings) != 1 || report.Findings[0].Package != "stdlib" {
		t.Errorf("report = %+v", report)
	}
}

func TestBrokenLockfileFailsTheScan(t *testing.T) {
	_, err := readProject(fstest.MapFS{"web/package-lock.json": &fstest.MapFile{Data: []byte(`{"packages": {`)}})
	if err == nil || !strings.HasPrefix(err.Error(), "web/package-lock.json cannot be read") {
		t.Errorf("error = %v", err)
	}
}

func TestBrokenGoModFailsTheScan(t *testing.T) {
	_, err := readProject(fstest.MapFS{"go.mod": &fstest.MapFile{Data: []byte("module a\n\nrequire (\n<<<<<<< HEAD\n)\n")}})
	if err == nil {
		t.Error("a broken go.mod was taken")
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
