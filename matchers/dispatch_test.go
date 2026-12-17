package matchers

import (
	"reflect"
	"regexp"
	"testing"
	"time"
)

// Registry changes while a callback is running must affect the next Run, not
// the remainder of the current dispatch. Channels make the overlap deterministic.
func TestRunRegistrySnapshot(t *testing.T) {
	resetMatchers()
	t.Cleanup(resetMatchers)

	entered := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan []string, 1)
	var calls []string
	Add(
		Matcher{ID: "first", Regex: regexp.MustCompile(`x`), F: func(string) {
			calls = append(calls, "first")
			close(entered)
			<-release
		}},
		Matcher{ID: "second", Regex: regexp.MustCompile(`x`), F: func(string) {
			calls = append(calls, "second")
		}},
	)
	go func() {
		Run("x")
		finished <- calls
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first callback did not start")
	}

	Remove("first")
	Remove("second")
	Add(Matcher{ID: "replacement", Regex: regexp.MustCompile(`x`), F: func(string) {
		calls = append(calls, "replacement")
	}})
	close(release)
	select {
	case got := <-finished:
		if want := []string{"first", "second"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("in-flight dispatch = %v, want %v", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("dispatch did not finish after registry changes")
	}

	calls = nil
	Run("x")
	if want := []string{"replacement"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("next dispatch = %v, want %v", calls, want)
	}
}

func TestRunMatchContents(t *testing.T) {
	for _, test := range []struct {
		name     string
		pattern  string
		input    string
		fullText bool
		want     []string
	}{
		{"unanchored full match", `\d+`, "123", true, []string{"123"}},
		{"reject prefix", `\d+`, "123 tail", true, nil},
		{"reject suffix", `\d+`, "head 123", true, nil},
		{"reject surrounding text", `\d+`, "a123b", true, nil},
		{"empty full match", `a*`, "", true, []string{""}},
		{"empty match is not full input", `a*`, "b", true, nil},
		{"capture groups return whole matches", `(\p{L}+)-(\d+)`, "猫-12 then café-34", false, []string{"猫-12", "café-34"}},
		{"multiline full match", `(?s).+`, "first\nsecond", true, []string{"first\nsecond"}},
		{"nonoverlapping repeated matches", `aba`, "ababa aba", false, []string{"aba", "aba"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			resetMatchers()
			t.Cleanup(resetMatchers)
			var got []string
			Add(Matcher{Regex: regexp.MustCompile(test.pattern), FullText: test.fullText, F: func(value string) {
				got = append(got, value)
			}})
			Run(test.input)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("Run(%q) callbacks = %#v, want %#v", test.input, got, test.want)
			}
		})
	}
}
