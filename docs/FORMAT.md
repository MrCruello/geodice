# The geodice word format, version 1

This is everything needed to write a compatible program. The format is frozen:
words made today must stay readable. Test vectors are in
[`internal/app/testdata/vectors.json`](../internal/app/testdata/vectors.json).

## 1. From a point to a cell number

Coordinates are WGS84. The Earth is divided into exactly 2^49 cells
(562,949,953,421,312) of about 0.906 m² each.

* `phi` is the geodetic latitude and `beta` the authalic latitude, on which
  equal areas behave as on a sphere:
  `beta = phi + sum(C[k] * sin(2*k*phi))` for k = 1 to 6, in radians, with

  | k | C[k] |
  |---|---|
  | 1 | -0.0022392098386786397982 |
  | 2 | 2.1308606513250222674e-6 |
  | 3 | -2.5592576864191225327e-9 |
  | 4 | 3.370196525542269215e-12 |
  | 5 | -4.6675430156255860259e-15 |
  | 6 | 6.6762882804931336901e-18 |

* There are M = 21,027,122 rings, counted from the south pole:
  `i = floor((beta/pi + 1/2) * M)`, limited to 0 … M-1.
* The number of cells before ring i is `B(i) = round(2^49 * sin²(pi*i / (2*M)))`.
  Compute it with integers or high precision: ordinary 64-bit floating point is
  not accurate enough. For i > M/2, use `B(i) = 2^49 - B(M-i)`.
* Ring i has `n = B(i+1) - B(i)` cells, starting at longitude -180:
  `j = floor((lon + 180) / 360 * n)`. Longitude +180 is the same as -180.
* The cell number is `B(i) + j`. A cell is shown as its centre, at i + 1/2 and
  j + 1/2.

Every ring has about the same height, and its cells are as wide as they are
high, so the precision is the same everywhere. The greatest distance from a point to the
centre of its cell is 0.67 m. Only within a few metres of the poles, where a
ring has just a handful of cells, does it reach 0.82 m.

## 2. From a cell number to a payload

| Kind | Payload |
|---|---|
| Not protected | 2^64 + cell * 2^14 + h |
| Protected | salt * 2^49 + E(cell) |

* `h` is the first 14 bits of SHA-256 over the text `geodice/v1/plain` followed
  by the cell number as 8 bytes, big-endian.
* `salt` is a random 15-bit number.
* `E` is described in section 4.

A payload below 2^64 is therefore protected. Any other payload must have a cell
number below 2^49 and the right `h`, or it is an error.

## 3. From a payload to words

The payload is written as five digits in base 7776, most significant first.
A digit is a position in the
[EFF large wordlist](https://www.eff.org/files/2016/07/18/eff_large_wordlist.txt),
counted from 0 (`abacus`) to 7775 (`zoom`).

The sixth word is the check. 7776 = 32 × 243, so each word index x is a pair:
`x mod 32` in the field GF(2^5) and `x div 32` in the field GF(3^5). Elements
are polynomials whose coefficients are the base-2 or base-3 digits, lowest
first. The fields are defined by

* GF(2^5): x^5 + x^2 + 1
* GF(3^5): x^5 + 2x + 1

In each field, with words numbered 1 to 6 and the element *number* as weight:

    1*w1 + 2*w2 + 3*w3 + 4*w4 + 5*w5 + 6*w6 = 21   in GF(2^5)
                                            = 101  in GF(3^5)

All weights are different and none is zero. In a field that guarantees:

* any single wrong word is detected;
* any swap of two different words is detected;
* one missing word can be recovered from the five others.

Any other mistake passes the check word about once in 7,776 times. If the
result looks like an unprotected code, it must also match the 14 bits of `h`.

When reading words, ignore case and accept any separator. Four words of the list
contain a hyphen: drop-down, felt-tip, t-shirt and yo-yo.

## 4. Password protection

* `T` = the text `geodice/v1/password` followed by the salt as 2 bytes,
  big-endian.
* Key = Argon2id(password in Unicode NFC as UTF-8, salt = first 16 bytes of
  SHA-256(T), 3 passes, 64 MiB, 1 lane, 32 bytes).
* `E` = FF1 (NIST SP 800-38G) with AES-256, radix 2 and tweak T, on the 49 bits
  of the cell number, most significant first.

E turns each cell number into another one, so no password can be recognised as
wrong. See [SECURITY.md](../SECURITY.md) for what this does and does not protect.
