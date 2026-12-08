# Oracles that cannot live where they belong

An oracle belongs beside the code it owns. These cannot, because the code they
own is a template: it only exists once a project has been generated, and a
generated project is not this repository.

They are kept here as text, not as Go, so `go build ./...` and `go test ./...`
ignore them. To use one: generate a project, copy the file into the package it
names with a `.go` extension, add `pgregory.net/rapid` to that project's
`go.mod`, and run it.

| File | Owns | Found |
|---|---|---|
| `paginate_invariants_oracle_test.go.txt` | `apiPaginateGo`'s `List`, its page and page-size normalisation, and the `Meta` it returns | The faults fixed in v3.601.0: the clamp lived in `Bind` while `List` documented it, so a hand-written caller got none |

Each one carries its own laws, authority, limits and calibration in its
package comment. Read that before changing anything it checks.

Whether an oracle like this should instead ship inside every scaffolded
project is undecided: it means `pgregory.net/rapid` in every generated
`go.mod`, which is a dependency decision. Until that is decided, the guards
that ship are plain table tests and these stay here.
