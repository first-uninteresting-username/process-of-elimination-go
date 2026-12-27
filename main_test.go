package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func poe(stdin string, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

var prompt = regexp.MustCompile(`Delete (.*?)\? \[y/N\] `)

func asked(stderr string) []string {
	var items []string
	for _, match := range prompt.FindAllStringSubmatch(stderr, -1) {
		items = append(items, match[1])
	}
	return items
}

func TestParseItems(t *testing.T) {
	tests := map[string]struct {
		data string
		want []string
	}{
		"commas and lines":   {"a,b\nc", []string{"a", "b", "c"}},
		"uneven rows":        {"a\nb,c,d\ne,f", []string{"a", "b", "c", "d", "e", "f"}},
		"CRLF":               {"a\r\nb\r\n\r\n", []string{"a", "b"}},
		"spaces":             {" a , b c ,\t", []string{"a", "b c"}},
		"blank fields":       {",,a,,\n , \n\n", []string{"a"}},
		"quoted comma":       {`"fish, chips", "say ""hi"""`, []string{"fish, chips", `say "hi"`}},
		"quote in the field": {`12" pizza,ramen`, []string{`12" pizza`, "ramen"}},
		"byte order mark":    {"\ufeff\"a,b\",c", []string{"a,b", "c"}},
		"duplicates":         {"a,a", []string{"a", "a"}},
		"empty":              {"", nil},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := parseItems(test.data)
			if err != nil || !slices.Equal(got, test.want) {
				t.Errorf("got %q, %v; want %q", got, err, test.want)
			}
		})
	}
	if got, err := parseItems("\"a,b\nc"); err == nil {
		t.Errorf("unclosed quote: got %q, want an error", got)
	}
}

func TestAnswers(t *testing.T) {
	for answer, removes := range map[string]bool{
		"y\n": true, "Y\n": true, "yes\n": true, " YES \r\n": true, "y": true,
		"\n": false, "n\n": false, "no\n": false, "yy\n": false,
	} {
		code, stdout, stderr := poe(answer, "-d", "a,b")
		items := asked(stderr)
		if !removes {
			if code != 1 || len(items) != 2 || stdout != "" {
				t.Errorf("%q: got %d, %q, %q", answer, code, stdout, stderr)
			}
			continue
		}
		left := map[string]string{"a": "b", "b": "a"}[items[0]]
		if code != 0 || len(items) != 1 || stdout != "You chose "+left+"\n" {
			t.Errorf("%q: got %d, %q, %q", answer, code, stdout, stderr)
		}
	}
}

func TestEveryRoundOffersEachRemainingItemOnce(t *testing.T) {
	// Keep all three, remove the first of round two, keep two, remove one.
	code, stdout, stderr := poe("n\nn\nn\ny\nn\nn\ny\n", "-d", "a,b,c")
	items := asked(stderr)
	if code != 0 || len(items) != 7 {
		t.Fatalf("got %d, %q", code, stderr)
	}
	for _, round := range [][]string{items[:3], items[3:6]} {
		if !slices.Equal(slices.Sorted(slices.Values(round)), []string{"a", "b", "c"}) {
			t.Errorf("round offered %q", round)
		}
	}
	if items[6] == items[3] || stdout == "You chose "+items[3]+"\n" {
		t.Errorf("removed item %q came back: %q, %q", items[3], items, stdout)
	}
}

func TestShuffleReachesEveryOrder(t *testing.T) {
	orders := map[string]int{}
	for range 6000 {
		_, _, stderr := poe("n\nn\nn\n", "-d", "a,b,c")
		orders[strings.Join(asked(stderr)[:3], "")]++
	}
	// 1000 expected for each; 800 is more than six standard deviations away.
	for order, count := range orders {
		if count < 800 || count > 1200 {
			t.Errorf("order %s came up %d times", order, count)
		}
	}
	if len(orders) != 6 {
		t.Errorf("got %d orders, want 6", len(orders))
	}
}

func TestEndOfInput(t *testing.T) {
	code, stdout, stderr := poe("", "-d", "a,b")
	if code != 1 || stdout != "" || !strings.HasSuffix(stderr, "\n"+errNoInput.Error()+"\n") {
		t.Errorf("got %d, %q, %q", code, stdout, stderr)
	}
}

func TestCommandLine(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, "one.csv")
	if err := os.WriteFile(one, []byte("\nonly\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		args           []string
		code           int
		stdout, stderr string // stderr is a substring
	}{
		{[]string{"-h"}, 0, help, ""},
		{[]string{"--help"}, 0, help, ""},
		{[]string{"-v"}, 0, "dev (process-of-elimination)\n", ""},
		{[]string{"--data=a"}, 0, "You chose a\n", ""},
		{[]string{"--file", one}, 0, "You chose only\n", ""},
		{nil, 1, "", "no data"},
		{[]string{"-d", " , "}, 1, "", "no data"},
		{[]string{"-f", filepath.Join(dir, "missing")}, 1, "", "missing"},
		{[]string{"-f", dir}, 1, "", "directory"},
		{[]string{"-d", "a", "-f", one}, 2, "", "not both"},
		{[]string{"-d", "a,", "b"}, 2, "", "unexpected argument"},
		{[]string{"-d"}, 2, "", "needs an argument"},
		{[]string{"--nope"}, 2, "", "not defined"},
	}
	for _, test := range tests {
		code, stdout, stderr := poe("", test.args...)
		if code != test.code || stdout != test.stdout || !strings.Contains(stderr, test.stderr) {
			t.Errorf("%q: got %d, %q, %q", test.args, code, stdout, stderr)
		}
	}
}

func TestReadError(t *testing.T) {
	reader, writer := io.Pipe()
	writer.CloseWithError(os.ErrPermission)
	if code := run([]string{"-d", "a,b"}, reader, io.Discard, io.Discard); code != 1 {
		t.Errorf("got %d, want 1", code)
	}
}
