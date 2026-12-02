package domain

import (
	"crypto/rand"
	"math/big"
)

// EAN13CheckDigit returns the check digit for the first 12 digits of an EAN-13.
func EAN13CheckDigit(first12 string) byte {
	sum := 0
	for i := 0; i < 12; i++ {
		d := int(first12[i] - '0')
		if i%2 == 1 {
			d *= 3
		}
		sum += d
	}
	return byte('0' + (10-sum%10)%10)
}

// ValidEAN13 reports whether s is 13 digits with a correct check digit.
func ValidEAN13(s string) bool {
	if len(s) != 13 {
		return false
	}
	for i := 0; i < 13; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return EAN13CheckDigit(s[:12]) == s[12]
}

// IsAllDigits reports whether s is non-empty and only digits.
func IsAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// NewInStoreEAN13 generates a random EAN-13 in the 200–299 "restricted
// circulation" range that GS1 reserves for in-store use, so it can never
// clash with a manufacturer's barcode.
func NewInStoreEAN13() (string, error) {
	// "200" + 9 random digits + check digit.
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
	if err != nil {
		return "", err
	}
	body := "200" + leftPad(n.String(), 9)
	return body + string(EAN13CheckDigit(body)), nil
}

func leftPad(s string, width int) string {
	for len(s) < width {
		s = "0" + s
	}
	return s
}
