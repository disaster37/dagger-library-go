# dagger-library-go
Collection library to use dagger.io with golang

## Checks

Modules expose Dagger checks for validation:

- `golang`: `check-build`, `check-lint`, `check-test`, `check-vulncheck`
- `helm`: `check-lint`

Run `dagger check -l` to list them and `dagger check` to execute them from a module
directory. Each check defaults to the current directory as its source. See the module
READMEs for details.
