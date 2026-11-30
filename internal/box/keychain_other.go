//go:build !darwin

package box

func keychainLookup(string) (string, error) { return "", ErrKeychainUnsupported }
