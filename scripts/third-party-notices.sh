#!/usr/bin/env bash
# Licenses of what is built into the image, printed to stdout.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

printf 'Syft and Grype by Anchore, Apache License 2.0\n'
printf 'https://github.com/anchore/syft https://github.com/anchore/grype\n\n'
printf 'Go standard library\n\n'
cat "$(go env GOROOT)/LICENSE"

go list -mod=readonly -deps \
    -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/dredge | sort -u |
    while IFS='|' read -r module version directory; do
        [ -n "$module" ] || continue
        printf '\n\n===== %s %s =====\n' "$module" "$version"
        find "$directory" -maxdepth 1 -type f \
            \( -iname 'LICENSE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) \
            -exec sh -c 'for file do printf "\n--- %s ---\n" "${file##*/}"; cat "$file"; done' sh {} +
    done
