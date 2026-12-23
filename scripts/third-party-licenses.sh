#!/usr/bin/env bash
# Prints the license of every module compiled into the binary, on any released platform.
set -euo pipefail

for os in linux darwin; do
	GOOS=$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/terraplus
done | sort -u | while read -r path version dir; do
	files=$(find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) | sort)
	if [ -z "$files" ]; then
		echo "no license file in $path $version" >&2
		exit 1
	fi
	printf '=== %s %s\nSource: https://pkg.go.dev/%s@%s\n\n' "$path" "$version" "$path" "$version"
	while read -r f; do cat "$f"; echo; done <<<"$files"
done

printf '=== Go standard library and runtime\nSource: https://go.dev\n\n'
root=$(go env GOROOT)
cat "$root/LICENSE" 2>/dev/null || cat /usr/share/licenses/go/LICENSE
