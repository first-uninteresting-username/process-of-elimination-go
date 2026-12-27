// Command poe helps you choose one item from a list by process of elimination.
package main

import (
	"bufio"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const help = `Interactively choose one item from CSV list.

Usage: poe [FLAG]

Flags:
  -d, --data      Comma separated list of items
  -f, --file      CSV file containing items
  -h, --help      Print help
  -v, --version   Print version
`

var (
	errNoData  = errors.New("no data to work with")
	errNoInput = errors.New("input ended before one item was left")
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run returns the exit code: 0 for success, 1 for failure, 2 for wrong usage.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var data, file string
	var showVersion bool
	flags := flag.NewFlagSet("poe", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&data, "d", "", "")
	flags.StringVar(&data, "data", "", "")
	flags.StringVar(&file, "f", "", "")
	flags.StringVar(&file, "file", "", "")
	flags.BoolVar(&showVersion, "v", false, "")
	flags.BoolVar(&showVersion, "version", false, "")

	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, help)
		return 0
	}
	if err == nil && flags.NArg() > 0 {
		err = fmt.Errorf("unexpected argument %q (quote lists that contain spaces)", flags.Arg(0))
	}
	if err == nil && data != "" && file != "" {
		err = errors.New("use either --data or --file, not both")
	}
	if err != nil {
		fmt.Fprintf(stderr, "%v\n\n%s", err, help)
		return 2
	}
	if showVersion {
		fmt.Fprintf(stdout, "%s (process-of-elimination)\n", version)
		return 0
	}

	choice, err := chooseFrom(data, file, stdin, stderr)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "You chose %s\n", choice)
	return 0
}

func chooseFrom(data, file string, stdin io.Reader, prompts io.Writer) (string, error) {
	if file != "" {
		content, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		data = string(content)
	}
	items, err := parseItems(data)
	if err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", errNoData
	}
	return choose(items, stdin, prompts)
}

// parseItems flattens CSV data into its non-blank fields.
func parseItems(data string) ([]string, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	records, err := readCSV(data, false)
	if errors.Is(err, csv.ErrBareQuote) {
		// A quote inside an unquoted field, as in: 12" pizza
		records, err = readCSV(data, true)
	}
	if err != nil {
		return nil, fmt.Errorf("invalid CSV: %w", err)
	}

	var items []string
	for _, field := range slices.Concat(records...) {
		if item := strings.TrimSpace(field); item != "" {
			items = append(items, item)
		}
	}
	return items, nil
}

func readCSV(data string, lazyQuotes bool) ([][]string, error) {
	reader := csv.NewReader(strings.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	reader.LazyQuotes = lazyQuotes
	return reader.ReadAll()
}

// choose offers the items in random order, again and again, until one is left.
// It reorders and shrinks items.
func choose(items []string, stdin io.Reader, prompts io.Writer) (string, error) {
	answers := bufio.NewReader(stdin)
	for len(items) > 1 {
		// Shuffle is a Fisher-Yates shuffle.
		rand.Shuffle(len(items), func(i, j int) {
			items[i], items[j] = items[j], items[i]
		})
		for i := 0; i < len(items) && len(items) > 1; {
			remove, err := confirm(answers, prompts, items[i])
			if err != nil {
				return "", err
			}
			if remove {
				items = slices.Delete(items, i, i+1)
			} else {
				i++
			}
		}
	}
	return items[0], nil
}

func confirm(answers *bufio.Reader, prompts io.Writer, item string) (bool, error) {
	fmt.Fprintf(prompts, "Delete %s? [y/N] ", item)
	answer, err := answers.ReadString('\n')
	if err != nil {
		fmt.Fprintln(prompts)
		// The last line may lack a newline and still hold an answer.
		if !errors.Is(err, io.EOF) {
			return false, err
		}
		if answer == "" {
			return false, errNoInput
		}
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}
