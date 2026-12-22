package main

import "testing"

func TestReadAddressesRejectsWildcard(t *testing.T) {
	for value, valid := range map[string]bool{"": true, "192.168.1.10": true, "0.0.0.0": false, "127.0.0.1": false, "wifi": false} {
		_, err := readAddresses(func(string) string { return value })
		if (err == nil) != valid {
			t.Errorf("ARVID_LAN_ADDRESS %q gave error %v, expected valid=%v", value, err, valid)
		}
	}
}

func TestRunCommandRejectsUnknownCommand(t *testing.T) {
	for _, arguments := range [][]string{nil, {"unknown"}, {"forward", "invalid"}} {
		if err := runCommand(t.Context(), arguments); err == nil {
			t.Errorf("arguments %q passed, expected an error", arguments)
		}
	}
}
