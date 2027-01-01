# Repositories

dredge checks the dependencies listed in your git repositories, so you know when a project needs new versions and a release. It only reads them and changes nothing.

## Add a repository

On the settings page add its HTTPS address, for example `https://github.com/owner/project`. Any git server over HTTPS works, SSH does not. The name comes from the end of the address, or type your own.

A private repository needs a token with read access only: on GitHub a fine-grained one with **Contents: Read-only**, on Gitea one with **read:repository**. Add it under **Git tokens** with the address it is for, such as `github.com/owner` or `git.example`. It is used for every address that starts like it, the longest match wins, also for public repositories. The database keeps tokens unencrypted, so protect the data volume.

## What is checked

dredge keeps a copy of the default branch in `repositories`, next to the database. Submodules are left out. The copy of a removed repository is deleted at the next scan.

A new repository waits for the next daily run, or for the buttons on its page.

| Language | Read from |
|---|---|
| Go | `go.mod`, with the standard library of its `toolchain` or `go` line |
| Node | `package-lock.json`, `pnpm-lock.yaml` or `yarn.lock` |
| Python | `poetry.lock`, `uv.lock`, `pdm.lock`, `Pipfile.lock`, or `==` in `requirements.txt` or `requirements/*.txt` |
| PHP | `composer.lock` |
| CI | actions of the workflows in `.github/workflows` |

Dependencies for development count too, and `testdata` directories are skipped. A lockfile that cannot be read fails the scan.

For these four languages, what cannot be checked is shown as **Not checked**: a project without a lockfile, or a requirement without an exact version.

Syft may find packages of other languages too, but dredge does not tell what it missed in them.

A `go` line is the oldest Go that the project accepts. In a library it is often old, and then the findings of the standard library ask to raise it.

## Newer versions

Only what a project asks for itself is looked up, not what comes with it:

| What | Asked |
|---|---|
| Go modules, Node, Python and PHP packages | proxy.golang.org, npm, PyPI, Packagist |
| Go | go.dev |
| `FROM` in a Dockerfile | the registry of the image, see [tags](configuration.md#newer-versions) |
| Actions in `.github`, `.gitea` and `.forgejo` workflows | the git tags of their repositories |

Images of Compose files and other CI systems are not read.

Private names stay private:

- A Go module under the address of a token is asked only from its own git server. A token for all of `github.com` therefore sends every GitHub module that way.
- npm packages of another registry (named in `.npmrc` or the lockfile), PHP packages not from Packagist and Python packages of a private index are not looked up, and are listed as not checked.

## Logs

A repository that cannot be downloaded or scanned keeps its findings and logs the error `repository not scanned`. Newer versions log `newer dependency versions`, and what could not be looked up `dependency versions not checked`, both at the level `info`.
