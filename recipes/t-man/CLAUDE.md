# `t-man` recipe

Builds and installs the `t-man` CLI from this repo. The source is the repo
root (see the root `CLAUDE.md`).

This recipe is consumed remotely. A machine's ralph config declares a
`[[recipe_sources]]` stanza that points at this repo with the source name
`t-man`, and ralph merges the recipe with the identity `t-man/t-man`:

```toml
[[recipe_sources]]
name = "t-man"
url = "https://github.com/mad01/t-man.git"
ref = "main"
update = true
```

The package `working_dir` names the source cache
(`~/.config/ralph/sources/t-man`), not a dev checkout. The source name must
stay `t-man`, because that path is built from it.

## What this recipe does

- `wave = 0`: builds `~/code/bin/t-man`.
- Package only: no service block and no `t-man add` hook. t-man is the tool
  other recipes register their services with; it is not a service itself.
  Services that are already registered keep running across a binary rebuild.

## What depends on it

Service recipes in other sources carry `depends_on = ["packages.t_man"]`, so
their registration hooks run after this package builds. A machine that loads
those recipes must load this source too, or ralph validation fails and names
the missing item.

The item key `packages.t_man` is the same one t-man had in earlier homes.
Item keys are global in ralph, so only one source may define it: when a
machine moves to this source, the old recipe goes away in the same
`ralph up`. Ralph state then carries across with no uninstall and reinstall.
