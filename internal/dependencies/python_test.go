package dependencies

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestDirectOfPythonAndPHP(t *testing.T) {
	file := func(content string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(content)} }

	found, problems, err := Direct(fstest.MapFS{
		"pip/requirements.txt":  file("# all\n-r other.txt\nFlask_SQLAlchemy[async]==3.0.0 # pinned\nrequests>=2\n"),
		"own/requirements.txt":  file("--extra-index-url https://git.home/pypi\nsecret==1.0\n"),
		"poetry/pyproject.toml": file("[tool.poetry.dependencies]\npython = \"^3.12\"\ndjango = \"^5\"\nlib = \"^1\"\n"),
		"poetry/poetry.lock": file("[[package]]\nname = \"Django\"\nversion = \"5.0.1\"\n\n[[package]]\nname = \"asgiref\"\nversion = \"3.0.0\"\n\n" +
			"[[package]]\nname = \"lib\"\nversion = \"1.0.0\"\n[package.source]\ntype = \"legacy\"\nurl = \"https://git.home/pypi\"\n"),
		"uv/pyproject.toml":   file("[project]\ndependencies = [\"httpx>=0.20\"]\n[dependency-groups]\ndev = [\"pytest\"]\n"),
		"uv/uv.lock":          file("[[package]]\nname = \"httpx\"\nversion = \"0.27.0\"\nsource = { registry = \"https://pypi.org/simple\" }\n\n[[package]]\nname = \"pytest\"\nversion = \"8.0.0\"\nsource = { registry = \"https://pypi.org/simple\" }\n"),
		"pipenv/Pipfile":      file("[packages]\ncelery = \"*\"\n"),
		"pipenv/Pipfile.lock": file(`{"default": {"celery": {"version": "==5.3.0"}}}`),
		"php/composer.json":   file(`{"require": {"php": "^8", "monolog/monolog": "^3", "own/lib": "^1"}, "require-dev": {"phpunit/phpunit": "^11"}}`),
		"php/composer.lock": file(`{"packages": [
			{"name": "monolog/monolog", "version": "3.5.0", "notification-url": "https://packagist.org/downloads/"},
			{"name": "psr/log", "version": "3.0.0", "notification-url": "https://packagist.org/downloads/"},
			{"name": "own/lib", "version": "1.0.0"}],
			"packages-dev": [{"name": "phpunit/phpunit", "version": "11.0.0", "notification-url": "https://packagist.org/downloads/"}]}`),
		"bare/composer.json": file(`{"require": {"monolog/monolog": "^3"}}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []Dependency{
		{Composer, "monolog/monolog", "3.5.0"},
		{Composer, "phpunit/phpunit", "11.0.0"},
		{Pypi, "celery", "5.3.0"},
		{Pypi, "django", "5.0.1"},
		{Pypi, "flask-sqlalchemy", "3.0.0"},
		{Pypi, "httpx", "0.27.0"},
		{Pypi, "pytest", "8.0.0"},
	}
	if !slices.Equal(found, want) {
		t.Errorf("found = %v, want %v", found, want)
	}
	wantProblems := []string{"own/requirements.txt uses a private index", "own/lib comes from a private registry", "lib comes from a private index"}
	slices.Sort(problems)
	slices.Sort(wantProblems)
	if !slices.Equal(problems, wantProblems) {
		t.Errorf("problems = %q", problems)
	}
}
