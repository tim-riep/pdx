package main

import (
	"os"
	"testing"
)

// Every message has a code, every code one text, and docs/messages.md
// matches the source code.
func TestMessages(t *testing.T) {
	msgs, problems, err := Collect("../../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
	known := map[string]bool{}
	for _, m := range msgs {
		known[m.Code] = true
	}
	help := Help()
	for code := range help {
		if !known[code] {
			t.Errorf("help.txt explains %s, which does not exist", code)
		}
	}
	for _, m := range msgs {
		if len(m.Texts) == 0 && help[m.Code] == "" {
			t.Errorf("%s has neither text nor explanation", m.Code)
		}
	}
	doc, err := os.ReadFile("../../../docs/messages.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(doc) != string(Markdown(msgs, help)) {
		t.Error("docs/messages.md is out of date, run make messages")
	}
}
