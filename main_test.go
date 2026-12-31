package main

import (
	"strings"
	"testing"
)

func TestIncident(t *testing.T) {
	for _, input := range []string{"rollback\n", "no\n", "", "rollback", "rollback now\n"} {
		var out strings.Builder
		if err := run(strings.NewReader(input), &out); err != nil {
			t.Fatal(err)
		}
		log := out.String()
		approved := input == "rollback\n"
		if !strings.Contains(log, "6/10 HTTP 503  |  4/4") || strings.Contains(log, "Recovery verified.") != approved || strings.Count(log, "v1  |  0/10") != 1+boolInt(approved) {
			t.Fatal(log)
		}
	}
}
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
