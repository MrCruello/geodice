// Package codec converts cell numbers to six words and back, and checks words
// for errors.
package codec

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math/bits"

	"github.com/MrCruello/geodice/internal/crypt"
	"github.com/MrCruello/geodice/internal/grid"
	"github.com/MrCruello/geodice/internal/wordlist"
)

// Payload is the content of a valid code.
type Payload struct {
	Protected bool
	Salt      uint16 // only if Protected
	Cell      uint64 // encrypted if Protected
}

const hashBits = 14

func plainHash(cell uint64) uint64 {
	h := sha256.Sum256(binary.BigEndian.AppendUint64([]byte("geodice/v1/plain"), cell))
	return uint64(binary.BigEndian.Uint16(h[:])) >> (16 - hashBits)
}

// Encode returns the word indexes of a payload.
func Encode(p Payload) ([6]int, error) {
	var hi, lo uint64
	if p.Cell >= grid.Cells || p.Salt>>crypt.SaltBits != 0 {
		return [6]int{}, errors.New("codec: value out of range")
	}
	if p.Protected {
		lo = uint64(p.Salt)<<grid.Bits | p.Cell
	} else {
		hi, lo = 1, p.Cell<<hashBits|plainHash(p.Cell)
	}
	var w [6]int
	for i := 4; i >= 0; i-- {
		var r uint64
		hi, r = hi/wordlist.Size, hi%wordlist.Size
		lo, r = bits.Div64(r, lo, wordlist.Size)
		w[i] = int(r)
	}
	w[5] = missing(w, 5)
	return w, nil
}

// Decode checks the words and returns their payload. It reports false if
// there is an error in the words.
func Decode(w [6]int) (Payload, bool) {
	for _, x := range w {
		if x < 0 || x >= wordlist.Size {
			return Payload{}, false
		}
	}
	if !checkOK(w) {
		return Payload{}, false
	}
	var hi, lo uint64
	for _, x := range w[:5] {
		h, l := bits.Mul64(lo, wordlist.Size)
		var c uint64
		lo, c = bits.Add64(l, uint64(x), 0)
		hi = hi*wordlist.Size + h + c
	}
	if hi == 0 {
		return Payload{Protected: true, Salt: uint16(lo >> grid.Bits), Cell: lo & (grid.Cells - 1)}, true
	}
	cell := lo >> hashBits
	if hi != 1 || cell >= grid.Cells || lo&(1<<hashBits-1) != plainHash(cell) {
		return Payload{}, false
	}
	return Payload{Cell: cell}, true
}
