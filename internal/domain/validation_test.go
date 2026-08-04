package domain

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestValidateTaskInputTags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tags []string
	}{
		{name: "duplicate", tags: []string{"Kubernetes", "kubernetes"}},
		{name: "comma", tags: []string{"cli,tools"}},
		{name: "too long", tags: []string{strings.Repeat("a", 33)}},
		{name: "too many", tags: slices.Repeat([]string{"tag"}, 13)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateTaskInput(TaskInput{Name: "Task", Command: "true", Tags: test.tags})
			var validationError *ValidationError
			if !errors.As(err, &validationError) || validationError.Field != "tags" {
				t.Fatalf("ValidateTaskInput() error = %v, want tags validation error", err)
			}
		})
	}
}

func TestValidateTaskInputAcceptsTags(t *testing.T) {
	t.Parallel()

	err := ValidateTaskInput(TaskInput{
		Name:    "Task",
		Command: "true",
		Tags:    []string{"CLI", "Kubernetes tools"},
	})
	if err != nil {
		t.Fatalf("ValidateTaskInput() error = %v", err)
	}
}

func TestValidateTaskParameters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		parameters []TaskParameter
		wantField  string
	}{
		{
			name:       "invalid name",
			parameters: []TaskParameter{{Name: "release-channel"}},
			wantField:  "parameters[0].name",
		},
		{
			name:       "duplicate name",
			parameters: []TaskParameter{{Name: "CHANNEL"}, {Name: "CHANNEL"}},
			wantField:  "parameters[1].name",
		},
		{
			name:       "secret default",
			parameters: []TaskParameter{{Name: "TOKEN", Secret: true, DefaultValue: "stored-secret"}},
			wantField:  "parameters[0].defaultValue",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateTaskInput(TaskInput{Name: "Task", Command: "true", Parameters: test.parameters})
			var validationError *ValidationError
			if !errors.As(err, &validationError) || validationError.Field != test.wantField {
				t.Fatalf("ValidateTaskInput() error = %v, want %s validation error", err, test.wantField)
			}
		})
	}
}

func TestResolveTaskParameters(t *testing.T) {
	t.Parallel()

	parameters := []TaskParameter{
		{Name: "CHANNEL", Required: true},
		{Name: "REGION", DefaultValue: "eu-west"},
		{Name: "TOKEN", Required: true, Secret: true},
	}
	resolved, err := ResolveTaskParameters(parameters, map[string]string{
		"CHANNEL": "stable",
		"TOKEN":   "ephemeral",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resolved["CHANNEL"] != "stable" || resolved["REGION"] != "eu-west" || resolved["TOKEN"] != "ephemeral" {
		t.Fatalf("resolved parameters = %#v", resolved)
	}

	for _, values := range []map[string]string{
		{"TOKEN": "ephemeral"},
		{"CHANNEL": "stable", "TOKEN": "ephemeral", "UNKNOWN": "value"},
	} {
		if _, err := ResolveTaskParameters(parameters, values); err == nil {
			t.Fatalf("ResolveTaskParameters(%v) succeeded, want validation error", values)
		}
	}
}
