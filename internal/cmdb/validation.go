package cmdb

import (
	"fmt"
	"net/netip"
	"strings"
	"unicode/utf8"
)

func normalizeHostname(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "", fmt.Errorf("hostname is required")
	}
	if len(value) > 128 {
		return "", fmt.Errorf("hostname must not exceed 128 characters")
	}
	for _, label := range strings.Split(value, ".") {
		if len(label) == 0 || len(label) > 63 {
			return "", fmt.Errorf("hostname contains an invalid label")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("hostname labels must not start or end with a hyphen")
		}
		for _, char := range label {
			if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
				return "", fmt.Errorf("hostname contains an invalid character")
			}
		}
	}
	return value, nil
}

func normalizeIPAddress(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	address, err := netip.ParseAddr(value)
	if err != nil {
		return "", fmt.Errorf("invalid IP address")
	}
	return address.String(), nil
}

func normalizeEnvironment(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "", fmt.Errorf("environment is required")
	}
	if len(value) > 32 {
		return "", fmt.Errorf("environment must not exceed 32 characters")
	}
	for index, char := range value {
		valid := char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '.' || char == '_' || char == ':' || char == '-'
		if !valid || index == 0 && !(char >= 'a' && char <= 'z' || char >= '0' && char <= '9') {
			return "", fmt.Errorf("environment contains an invalid character")
		}
	}
	return value, nil
}

func normalizeOS(value string) (string, error) {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > 128 {
		return "", fmt.Errorf("os must not exceed 128 characters")
	}
	return value, nil
}

func normalizeHostStatus(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case HostStatusActive, HostStatusRetiring, HostStatusRetired:
		return value, nil
	default:
		return "", fmt.Errorf("invalid host status")
	}
}
