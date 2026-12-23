# 0006: Keep provider schemas in the user's cache directory

Date: 2026-12-23. Status: accepted.

## Context

Each command asked Terraform for the schema again. With `hashicorp/aws` 6.75.0, a `search` took 5.9 seconds, of which
Terraform took 5.2. Keeping the schema means creating a file that nobody asked for, and replacing it, which the rule for
files did not allow.

## Decision

- Keep the output of Terraform, compressed, under `terraplus/schemas` in the cache directory of the user: `~/.cache` or
  `$XDG_CACHE_HOME` on Linux, `~/Library/Caches` on macOS. It is on by default; `TERRAPLUS_NO_CACHE` turns it off.
- The file name is a hash of the lock file, the installed plugins of the locked providers and the Terraform executable
  (path, size and time of change). If one is missing, the cache is not used.
- The rule for files stays for everything else: only the cache is written without `--write` or a confirmation, and it is
  never inside a module.
- The files are readable only by the user, and replaced by rename.
- A cache that cannot be read or written never fails a command.
- The guided `new` does not use it: its temporary module is new each time.

## Consequences

- After the first command, the same `search` takes 0.8 seconds. The AWS schema uses 0.9 MB.
- Old files stay until the user removes them. It is always safe to remove the directory.
- A provider replaced without any change to its installed files, as with development overrides of an installed provider,
  keeps the old schema. Turn the cache off while developing a provider.
