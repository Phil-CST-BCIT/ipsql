package repl

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
)

type fakeHandler struct {
	calls []string
	err   error
}

func (h *fakeHandler) Run(_ context.Context, input string) error {
	h.calls = append(h.calls, "meta:"+input)
	return h.err
}

func (h *fakeHandler) Query(_ context.Context, sql string) error {
	h.calls = append(h.calls, "sql:"+sql)
	return h.err
}

func TestInputComplete(t *testing.T) {
	tests := []struct {
		line string
		want bool
	}{
		{"", true},
		{"   \n", true},
		{"exit", true},
		{" exit ", true},
		{`\dt`, true},
		{`  \d users`, true},
		{"SELECT 1;", true},
		{"SELECT 1;  \n", true},
		{"SELECT 1", false},
		{"SELECT 1\nFROM t", false},
		{"exit now", false},
		{"SELECT ';' AS x", false},
	}
	for _, test := range tests {
		if got := inputComplete(test.line); got != test.want {
			t.Errorf("inputComplete(%q) = %t; want %t", test.line, got, test.want)
		}
	}
}

func TestExecute(t *testing.T) {
	tests := []struct {
		name, line string
		wantQuit   bool
		wantCalls  []string
		wantOut    string
	}{
		{"blank line", "  \n", false, nil, ""},
		{"backslash quit", ` \q `, true, nil, "Bye bye\n"},
		{"exit", "exit", true, nil, "Bye bye\n"},
		{"meta-command is trimmed", "  \\dt  \n", false, []string{`meta:\dt`}, ""},
		{"SQL keeps the original line", " SELECT 1;\n", false, []string{"sql: SELECT 1;\n"}, ""},
		{"quit is not a prefix match", `\quit`, false, []string{`meta:\quit`}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			handler := &fakeHandler{}
			quit := execute(context.Background(), Options{Handler: handler, Out: &out, Err: &errOut}, test.line)
			if quit != test.wantQuit || !slices.Equal(handler.calls, test.wantCalls) || out.String() != test.wantOut {
				t.Fatalf("execute(%q) quit=%t calls=%v out=%q; want quit=%t calls=%v out=%q",
					test.line, quit, handler.calls, out.String(), test.wantQuit, test.wantCalls, test.wantOut)
			}
			if errOut.Len() != 0 {
				t.Fatalf("unexpected error output %q", errOut.String())
			}
		})
	}
}

func TestExecuteReportsErrorsAndContinues(t *testing.T) {
	tests := []struct {
		line, wantErr string
	}{
		{`\x`, "boom\n"},
		{"SELECT nope;", "query failed: SELECT nope;\nerror: boom\n"},
	}
	for _, test := range tests {
		var out, errOut bytes.Buffer
		handler := &fakeHandler{err: errors.New("boom")}
		if quit := execute(context.Background(), Options{Handler: handler, Out: &out, Err: &errOut}, test.line); quit {
			t.Fatalf("execute(%q) quit after an error", test.line)
		}
		if errOut.String() != test.wantErr || out.Len() != 0 {
			t.Fatalf("execute(%q) err=%q out=%q; want err=%q", test.line, errOut.String(), out.String(), test.wantErr)
		}
	}
}
