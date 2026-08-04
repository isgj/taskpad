package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var environmentName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

func ValidateProfileInput(input ProfileInput) error {
	if err := validateText("name", input.Name, 1, 120); err != nil {
		return err
	}
	return validateText("description", input.Description, 0, 4000)
}

func ValidateTaskInput(input TaskInput) error {
	if err := validateText("name", input.Name, 1, 120); err != nil {
		return err
	}
	if err := validateText("description", input.Description, 0, 4000); err != nil {
		return err
	}
	if err := validateText("command", input.Command, 1, 65536); err != nil {
		return err
	}
	if strings.ContainsRune(input.Command, 0) {
		return &ValidationError{Field: "command", Message: "must not contain NUL bytes"}
	}
	if err := validateText("workingDirectory", input.WorkingDirectory, 0, 4096); err != nil {
		return err
	}
	if strings.ContainsRune(input.WorkingDirectory, 0) {
		return &ValidationError{Field: "workingDirectory", Message: "must not contain NUL bytes"}
	}
	if err := validateTags(input.Tags); err != nil {
		return err
	}
	if input.TimeoutSeconds < 0 || input.TimeoutSeconds > 86400 {
		return &ValidationError{Field: "timeoutSeconds", Message: "must be between 0 and 86400"}
	}
	if len(input.Environment) > 256 {
		return &ValidationError{Field: "environment", Message: "must contain at most 256 variables"}
	}
	for name, value := range input.Environment {
		if !environmentName.MatchString(name) {
			return &ValidationError{Field: "environment", Message: fmt.Sprintf("%q is not a valid variable name", name)}
		}
		if len(value) > 65536 || strings.ContainsRune(value, 0) {
			return &ValidationError{Field: "environment", Message: fmt.Sprintf("value for %q is invalid", name)}
		}
	}
	if err := ValidateTaskParameters(input.Parameters); err != nil {
		return err
	}
	return nil
}

func ValidateTaskParameters(parameters []TaskParameter) error {
	if len(parameters) > 32 {
		return &ValidationError{Field: "parameters", Message: "must contain at most 32 parameters"}
	}
	seen := make(map[string]struct{}, len(parameters))
	for index, parameter := range parameters {
		field := fmt.Sprintf("parameters[%d]", index)
		if !environmentName.MatchString(parameter.Name) {
			return &ValidationError{Field: field + ".name", Message: "must be a valid environment variable name"}
		}
		if _, exists := seen[parameter.Name]; exists {
			return &ValidationError{Field: field + ".name", Message: fmt.Sprintf("%q is defined more than once", parameter.Name)}
		}
		seen[parameter.Name] = struct{}{}
		if err := validateText(field+".description", parameter.Description, 0, 240); err != nil {
			return err
		}
		if !utf8.ValidString(parameter.DefaultValue) || len(parameter.DefaultValue) > 65536 || strings.ContainsRune(parameter.DefaultValue, 0) {
			return &ValidationError{Field: field + ".defaultValue", Message: "must be valid UTF-8, contain no NUL bytes, and be at most 65536 bytes"}
		}
		if parameter.Secret && parameter.DefaultValue != "" {
			return &ValidationError{Field: field + ".defaultValue", Message: "secret parameters cannot have a stored default value"}
		}
	}
	return nil
}

func ResolveTaskParameters(parameters []TaskParameter, provided map[string]string) (map[string]string, error) {
	if len(provided) > len(parameters) {
		return nil, &ValidationError{Field: "parameters", Message: "contains unknown parameters"}
	}
	definitions := make(map[string]TaskParameter, len(parameters))
	for _, parameter := range parameters {
		definitions[parameter.Name] = parameter
	}
	for name, value := range provided {
		if _, exists := definitions[name]; !exists {
			return nil, &ValidationError{Field: "parameters." + name, Message: "is not defined for this task"}
		}
		if !utf8.ValidString(value) || len(value) > 65536 || strings.ContainsRune(value, 0) {
			return nil, &ValidationError{Field: "parameters." + name, Message: "must be valid UTF-8, contain no NUL bytes, and be at most 65536 bytes"}
		}
	}

	resolved := make(map[string]string, len(parameters))
	for _, parameter := range parameters {
		value, supplied := provided[parameter.Name]
		if !supplied {
			value = parameter.DefaultValue
		}
		if parameter.Required && value == "" {
			return nil, &ValidationError{Field: "parameters." + parameter.Name, Message: "is required"}
		}
		resolved[parameter.Name] = value
	}
	return resolved, nil
}

func ValidateProfile(profile Profile) error {
	if err := ValidateUUID(profile.ID); err != nil {
		return &ValidationError{Field: "id", Message: err.Error()}
	}
	if err := ValidateProfileInput(ProfileInput{Name: profile.Name, Description: profile.Description}); err != nil {
		return err
	}
	if profile.CreatedAt.IsZero() || profile.UpdatedAt.IsZero() {
		return errors.New("profile timestamps must be set")
	}
	if profile.Tasks == nil {
		return &ValidationError{Field: "tasks", Message: "must be an array"}
	}
	seen := make(map[string]struct{}, len(profile.Tasks))
	for index, task := range profile.Tasks {
		if err := ValidateUUID(task.ID); err != nil {
			return &ValidationError{Field: fmt.Sprintf("tasks[%d].id", index), Message: err.Error()}
		}
		if _, ok := seen[task.ID]; ok {
			return &ValidationError{Field: fmt.Sprintf("tasks[%d].id", index), Message: "must be unique"}
		}
		seen[task.ID] = struct{}{}
		if task.Environment == nil {
			return &ValidationError{Field: fmt.Sprintf("tasks[%d].environment", index), Message: "must be an object"}
		}
		if task.Parameters == nil {
			return &ValidationError{Field: fmt.Sprintf("tasks[%d].parameters", index), Message: "must be an array"}
		}
		if err := ValidateTaskInput(TaskInput{
			Name:               task.Name,
			Description:        task.Description,
			Tags:               task.Tags,
			Command:            task.Command,
			WorkingDirectory:   task.WorkingDirectory,
			Environment:        task.Environment,
			Parameters:         task.Parameters,
			TimeoutSeconds:     task.TimeoutSeconds,
			AskForConfirmation: task.AskForConfirmation,
			RequiresSudo:       task.RequiresSudo,
			Enabled:            task.Enabled,
		}); err != nil {
			return fmt.Errorf("tasks[%d]: %w", index, err)
		}
		if task.CreatedAt.IsZero() || task.UpdatedAt.IsZero() {
			return fmt.Errorf("tasks[%d]: timestamps must be set", index)
		}
	}
	return nil
}

func validateTags(tags []string) error {
	if len(tags) > 12 {
		return &ValidationError{Field: "tags", Message: "must contain at most 12 tags"}
	}
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		trimmed := strings.TrimSpace(tag)
		switch {
		case trimmed == "":
			return &ValidationError{Field: "tags", Message: "must not contain empty tags"}
		case utf8.RuneCountInString(trimmed) > 32:
			return &ValidationError{Field: "tags", Message: "each tag must be at most 32 characters"}
		case strings.ContainsAny(trimmed, ",\r\n") || strings.ContainsRune(trimmed, 0):
			return &ValidationError{Field: "tags", Message: "must not contain commas, line breaks, or NUL bytes"}
		}
		normalized := strings.ToLower(trimmed)
		if _, exists := seen[normalized]; exists {
			return &ValidationError{Field: "tags", Message: fmt.Sprintf("%q is defined more than once", trimmed)}
		}
		seen[normalized] = struct{}{}
	}
	return nil
}

func validateText(field, value string, minimum, maximum int) error {
	if !utf8.ValidString(value) {
		return &ValidationError{Field: field, Message: "must be valid UTF-8"}
	}
	length := utf8.RuneCountInString(strings.TrimSpace(value))
	if length < minimum {
		return &ValidationError{Field: field, Message: "is required"}
	}
	if length > maximum {
		return &ValidationError{Field: field, Message: fmt.Sprintf("must be at most %d characters", maximum)}
	}
	return nil
}
