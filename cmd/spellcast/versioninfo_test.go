package main

import (
	"encoding/json"
	"os"
	"testing"
)

// Windows shows FileDescription as the app name, for example in the startup
// apps. release-please updates the four version fields (extra-files in
// release-please-config.json); a missing entry there leaves one behind.
func TestVersionInfo(t *testing.T) {
	data, err := os.ReadFile("../../build/windows/info.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Fixed map[string]string            `json:"fixed"`
		Info  map[string]map[string]string `json:"info"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	info := v.Info["0409"]
	for _, key := range []string{"FileDescription", "ProductName"} {
		if info[key] != appName {
			t.Errorf("%s = %q, want %q", key, info[key], appName)
		}
	}
	want := v.Fixed["file_version"]
	if want == "" {
		t.Error("fixed.file_version is empty")
	}
	for name, got := range map[string]string{
		"fixed.product_version": v.Fixed["product_version"],
		"FileVersion":           info["FileVersion"],
		"ProductVersion":        info["ProductVersion"],
	} {
		if got != want {
			t.Errorf("%s = %q, want %q like fixed.file_version", name, got, want)
		}
	}
}
