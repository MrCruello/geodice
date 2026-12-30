package crypt

import (
	"crypto/aes"
	"encoding/hex"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

const digits = "0123456789abcdefghijklmnopqrstuvwxyz"

// Sample vectors published by NIST for SP 800-38G FF1.
func TestFF1NISTVectors(t *testing.T) {
	k128 := "2B7E151628AED2A6ABF7158809CF4F3C"
	k192 := k128 + "EF4359D8D580AA4F"
	k256 := k192 + "7F036D6F04FC6A94"
	tw10, tw11 := "39383736353433323130", "3737373770717273373737"
	for _, c := range []struct {
		key, tweak string
		radix      uint32
		pt, ct     string
	}{
		{k128, "", 10, "0123456789", "2433477484"},
		{k128, tw10, 10, "0123456789", "6124200773"},
		{k128, tw11, 36, "0123456789abcdefghi", "a9tv40mll9kdu509eum"},
		{k192, "", 10, "0123456789", "2830668132"},
		{k192, tw10, 10, "0123456789", "2496655549"},
		{k192, tw11, 36, "0123456789abcdefghi", "xbj3kv35jrawxv32ysr"},
		{k256, "", 10, "0123456789", "6657667009"},
		{k256, tw10, 10, "0123456789", "1001623463"},
		{k256, tw11, 36, "0123456789abcdefghi", "xs8a0azh2avyalyzuwd"},
	} {
		key, _ := hex.DecodeString(c.key)
		tweak, _ := hex.DecodeString(c.tweak)
		block, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		run := func(s string, dec bool) string {
			x := make([]uint32, len(s))
			for i := range s {
				x[i] = uint32(strings.IndexByte(digits, s[i]))
			}
			var b strings.Builder
			for _, d := range ff1(block, c.radix, tweak, x, dec) {
				b.WriteByte(digits[d])
			}
			return b.String()
		}
		if got := run(c.pt, false); got != c.ct {
			t.Errorf("encrypt: got %s, want %s", got, c.ct)
		}
		if got := run(c.ct, true); got != c.pt {
			t.Errorf("decrypt: got %s, want %s", got, c.pt)
		}
	}
}

// Vector from the test suite of the reference implementation (t=2, 64 MiB, p=1).
func TestArgon2idReference(t *testing.T) {
	got := hex.EncodeToString(argon2.IDKey([]byte("password"), []byte("somesalt"), 2, 64*1024, 1, 32))
	if got != "09316115d5cf24ed5a15a31a3ba326e5cf32edc24702987c02b6566f61913cf7" {
		t.Errorf("got %s", got)
	}
}

func TestRoundTripAndWrongPassword(t *testing.T) {
	const cell = 123456789012345
	e, err := Encrypt(cell, "caf\u00e9", 77)
	if err != nil || e == cell {
		t.Fatal(e, err)
	}
	// Same password in decomposed Unicode form.
	if d, _ := Decrypt(e, "cafe\u0301", 77); d != cell {
		t.Errorf("got %d", d)
	}
	seen := map[uint64]bool{cell: true}
	for _, p := range []string{"cafe", "Café", "café ", "x"} {
		d, err := Decrypt(e, p, 77)
		if err != nil || seen[d] || d>>bits != 0 {
			t.Errorf("password %q: %d %v", p, d, err)
		}
		seen[d] = true
	}
	if o, _ := Encrypt(cell, "caf\u00e9", 78); o == e {
		t.Error("the salt has no effect")
	}
	if _, err := Encrypt(cell, "", 0); err != ErrEmptyPassword {
		t.Error("empty password accepted")
	}
}

// Decryptions under wrong passwords must be spread evenly, or decoys would be
// recognisable. The derived keys are random, so plain AES keys stand in.
func TestDecoysAreUniform(t *testing.T) {
	const n = 16000
	var buckets [16]int
	x := make([]uint32, bits)
	for i := range n {
		key := make([]byte, 32)
		key[0], key[1] = byte(i), byte(i>>8)
		block, _ := aes.NewCipher(key)
		o := ff1(block, 2, []byte("t"), x, true)
		buckets[o[0]<<3|o[1]<<2|o[2]<<1|o[3]]++
	}
	chi := 0.0
	for _, b := range buckets {
		d := float64(b - n/16)
		chi += d * d / (n / 16)
	}
	if chi > 45 { // p < 0.0001 for 15 degrees of freedom
		t.Errorf("chi-square %.1f: %v", chi, buckets)
	}
}
