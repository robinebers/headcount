package main

import (
	"flag"
	"strings"
	"testing"
)

func TestPushToken(t *testing.T) {
	const token = "test-env-secret"
	t.Setenv("HEADCOUNT_PUSH_TOKEN", token)
	t.Setenv("HEADCOUNT_PUSH_URL", "")
	for _, arg := range []string{"--help", "--unknown"} {
		t.Run(arg, func(t *testing.T) {
			fs := flag.NewFlagSet("headcountd", flag.ContinueOnError)
			var output strings.Builder
			fs.SetOutput(&output)
			_, err := parseFlags(fs, []string{arg})
			if err == nil || (arg == "--help") != (err == flag.ErrHelp) {
				t.Fatalf("unexpected parse result: %v", err)
			}
			if !strings.Contains(output.String(), "HEADCOUNT_PUSH_TOKEN") || strings.Contains(output.String(), token) {
				t.Fatal("usage must mention the token variable without revealing its value")
			}
		})
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"omitted", nil, token},
		{"empty", []string{"--push-token="}, token},
		{"override", []string{"--push-token", "cli-token"}, "cli-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseFlags(flag.NewFlagSet("headcountd", flag.ContinueOnError), tc.args)
			if err != nil {
				t.Fatal(err)
			}
			if opts.pushToken != tc.want {
				t.Fatal("wrong push token selected")
			}
		})
	}
}
