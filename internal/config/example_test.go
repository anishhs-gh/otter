package config

import "testing"

// The shipped otter.toml.example documents every option with its default
// value; this keeps it from drifting out of sync with the code.
func TestExampleFileMatchesDefaults(t *testing.T) {
	cfg, err := Load("../../otter.toml.example")
	if err != nil {
		t.Fatalf("example config failed to parse: %v", err)
	}
	if cfg != Default() {
		t.Fatalf("example values should equal defaults, got %+v", cfg)
	}
}
