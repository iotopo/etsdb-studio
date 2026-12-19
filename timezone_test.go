package main

import "testing"

func TestValidateTimezone(t *testing.T) {
	for _, name := range []string{"UTC", "Local", "Asia/Shanghai", "America/New_York", "Pacific/Auckland"} {
		if err := (Service{}).ValidateTimezone(name); err != nil {
			t.Errorf("valid timezone %q rejected: %v", name, err)
		}
	}
	for _, name := range []string{"", "invalid/zone", "UTC+8", "../Asia/Shanghai", " Asia/Shanghai "} {
		if err := (Service{}).ValidateTimezone(name); err == nil {
			t.Errorf("invalid timezone %q accepted", name)
		}
	}
}
