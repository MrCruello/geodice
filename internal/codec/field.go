package codec

// 7776 = 32 * 243, so a word index is a pair of elements of the finite fields
// GF(2^5) and GF(3^5). In a field every non-zero weight can be divided by,
// which is what lets one check word catch every single-word error. Plain
// arithmetic modulo 7776 could not guarantee that.

type field struct {
	size     int
	add, mul [][]int
	neg, inv []int
}

// newField builds GF(p^5) from the monic polynomial x^5 + sum poly[i] x^i.
// Elements are numbered by their base-p digits.
func newField(p int, poly [5]int) *field {
	size := p * p * p * p * p
	split := func(v int) (d [5]int) {
		for i := range d {
			d[i] = v % p
			v /= p
		}
		return
	}
	join := func(d []int) (v int) {
		for i := 4; i >= 0; i-- {
			v = v*p + d[i]
		}
		return
	}
	f := &field{size: size, neg: make([]int, size), inv: make([]int, size)}
	for a := range size {
		da := split(a)
		add, mul := make([]int, size), make([]int, size)
		for b := range size {
			db := split(b)
			var s [5]int
			var m [9]int
			for i := range 5 {
				s[i] = (da[i] + db[i]) % p
				for j := range 5 {
					m[i+j] += da[i] * db[j]
				}
			}
			for k := 8; k >= 5; k-- {
				c := m[k] % p
				for i := range 5 {
					m[k-5+i] += c * (p - poly[i])
				}
			}
			for i := range 5 {
				m[i] %= p
			}
			add[b], mul[b] = join(s[:]), join(m[:5])
			if add[b] == 0 {
				f.neg[a] = b
			}
			if mul[b] == 1 {
				f.inv[a] = b
			}
		}
		f.add, f.mul = append(f.add, add), append(f.mul, mul)
	}
	return f
}

var (
	gf32  = newField(2, [5]int{1, 0, 1, 0, 0}) // x^5 + x^2 + 1
	gf243 = newField(3, [5]int{1, 2, 0, 0, 0}) // x^5 + 2x + 1
)

// The weighted sum of the six words must equal these constants. Word i
// (from 0) has weight i+1 in both fields. The constants are not zero so that
// six times the first word is not a valid code.
const target32, target243 = 21, 101

// missing returns the only word index that makes the check pass at position
// pos, given the other five words.
func missing(w [6]int, pos int) int {
	solve := func(f *field, target int, part func(int) int) int {
		sum := 0
		for i, x := range w {
			if i != pos {
				sum = f.add[sum][f.mul[i+1][part(x)]]
			}
		}
		return f.mul[f.inv[pos+1]][f.add[target][f.neg[sum]]]
	}
	lo := solve(gf32, target32, func(x int) int { return x % 32 })
	hi := solve(gf243, target243, func(x int) int { return x / 32 })
	return hi*32 + lo
}

func checkOK(w [6]int) bool { return missing(w, 5) == w[5] }
