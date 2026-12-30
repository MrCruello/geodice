// Package crypt encrypts 49-bit cell numbers with a password. The result is
// again a 49-bit number, so every password decrypts to some valid cell: a
// wrong password cannot be recognised as wrong.
package crypt

import (
	"crypto/aes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

const (
	// SaltBits is the size of the random salt stored in the words.
	SaltBits = 15
	bits     = 49

	// These values are part of the word format and must never change.
	argonTime   = 3
	argonMemory = 64 * 1024 // KiB
	argonLanes  = 1
	domain      = "geodice/v1/password"
)

// ErrEmptyPassword is returned when no password was given.
var ErrEmptyPassword = errors.New("the password is empty")

// NewSalt returns a random salt.
func NewSalt() (uint16, error) {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(b[:]) & (1<<SaltBits - 1), nil
}

// Encrypt encrypts a cell number.
func Encrypt(cell uint64, password string, salt uint16) (uint64, error) {
	return apply(cell, password, salt, false)
}

// Decrypt reverses Encrypt. A wrong password gives a different, valid cell.
func Decrypt(cell uint64, password string, salt uint16) (uint64, error) {
	return apply(cell, password, salt, true)
}

func apply(cell uint64, password string, salt uint16, decrypt bool) (uint64, error) {
	if password == "" {
		return 0, ErrEmptyPassword
	}
	if cell>>bits != 0 || salt>>SaltBits != 0 {
		return 0, errors.New("crypt: value out of range")
	}
	tweak := binary.BigEndian.AppendUint16([]byte(domain), salt)
	h := sha256.Sum256(tweak)
	// The same password typed on different systems may use different Unicode
	// forms; NFC makes them equal.
	key := argon2.IDKey(norm.NFC.Bytes([]byte(password)), h[:16], argonTime, argonMemory, argonLanes, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return 0, err
	}
	x := make([]uint32, bits)
	for i := range x {
		x[i] = uint32(cell>>(bits-1-i)) & 1
	}
	var out uint64
	for _, d := range ff1(block, 2, tweak, x, decrypt) {
		out = out<<1 | uint64(d)
	}
	return out, nil
}
