package crypt

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"math/big"
)

// ff1 is the FF1 format-preserving mode of NIST SP 800-38G. Numerals are
// most-significant first and each must be below radix.
func ff1(block cipher.Block, radix uint32, tweak []byte, x []uint32, decrypt bool) []uint32 {
	n := len(x)
	u := n / 2
	v := n - u
	r := new(big.Int).SetUint64(uint64(radix))
	num := func(d []uint32) *big.Int {
		z := new(big.Int)
		for _, c := range d {
			z.Mul(z, r).Add(z, big.NewInt(int64(c)))
		}
		return z
	}
	modU := new(big.Int).Exp(r, big.NewInt(int64(u)), nil)
	modV := new(big.Int).Exp(r, big.NewInt(int64(v)), nil)
	b := (new(big.Int).Sub(modV, big.NewInt(1)).BitLen() + 7) / 8
	d := 4*((b+3)/4) + 4

	p := []byte{1, 2, 1, byte(radix >> 16), byte(radix >> 8), byte(radix), 10, byte(u)}
	p = binary.BigEndian.AppendUint32(p, uint32(n))
	p = binary.BigEndian.AppendUint32(p, uint32(len(tweak)))

	round := func(i int, half *big.Int) *big.Int {
		msg := append(append([]byte{}, p...), tweak...)
		for (len(msg)+1+b)%aes.BlockSize != 0 {
			msg = append(msg, 0)
		}
		msg = append(msg, byte(i))
		msg = append(msg, half.FillBytes(make([]byte, b))...)
		mac := make([]byte, aes.BlockSize)
		for ; len(msg) > 0; msg = msg[aes.BlockSize:] {
			for k := range mac {
				mac[k] ^= msg[k]
			}
			block.Encrypt(mac, mac)
		}
		s := append([]byte{}, mac...)
		for j := uint64(1); len(s) < d; j++ {
			t := append([]byte{}, mac...)
			binary.BigEndian.PutUint64(t[8:], binary.BigEndian.Uint64(t[8:])^j)
			block.Encrypt(t, t)
			s = append(s, t...)
		}
		return new(big.Int).SetBytes(s[:d])
	}

	left, right := num(x[:u]), num(x[u:])
	for k := range 10 {
		i := k
		if decrypt {
			i = 9 - k
		}
		mod := modU
		if i%2 == 1 {
			mod = modV
		}
		if decrypt {
			c := new(big.Int).Sub(right, round(i, left))
			left, right = c.Mod(c, mod), left
		} else {
			c := new(big.Int).Add(left, round(i, right))
			left, right = right, c.Mod(c, mod)
		}
	}
	out := make([]uint32, n)
	fill := func(z *big.Int, d []uint32) {
		m := new(big.Int)
		for i := len(d) - 1; i >= 0; i-- {
			z.QuoRem(z, r, m)
			d[i] = uint32(m.Uint64())
		}
	}
	fill(left, out[:u])
	fill(right, out[u:])
	return out
}
