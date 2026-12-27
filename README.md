# process-of-elimination, in Go

A CLI tool that helps you choose one item from a long list.
[process-of-elimination](https://github.com/first-uninteresting-username/process-of-elimination)
rebuilt in Go, using only the standard library.

```console
$ poe -d 'pizza,ramen,tacos'
Delete tacos? [y/N] y
Delete pizza? [y/N] n
Delete ramen? [y/N] y
You chose pizza
```

The list is shuffled and you are offered each item. After the last one, the process repeats
with the items you kept, until only one is left.

## Usage

Download the binary for your system from releases, or run
`go install github.com/first-uninteresting-username/process-of-elimination-go@latest`,
which names the command `process-of-elimination-go`.

```text
Usage: poe [FLAG]

Flags:
  -d, --data      Comma separated list of items
  -f, --file      CSV file containing items
  -h, --help      Print help
  -v, --version   Print version
```

## Differences from the original

Fixed:

- When input ends early (Ctrl-D, closed pipe), it exits with code 1 instead of asking forever.
- Quoted CSV fields work: `"fish, chips"` is one item.
- Windows line endings and spaces around items are not part of the items.
- `yes` counts as yes, not only `y`.
- Unreadable files give a one-line error instead of a stack trace.
- `--data` together with `--file` is an error. The original ignored the file.

Changed:

- Prompts go to stderr, so `choice=$(poe -f list.csv)` captures only the result.
- Short flags can't be joined: write `-d x`, not `-dx`.

## Development

Run `go test ./...` and `go build -o poe .`. Pushing a `v*` tag publishes a release.

## AI usage

All of it is AI written.

## License

[GNU GPL v3.0](LICENSE), like the original.
