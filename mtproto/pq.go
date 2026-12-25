package mtproto

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math/bits"
)

// factorPQ solves Telegram's small proof-of-work composite during key setup.
// It uses the standard Pollard rho iteration and bounds work and input size.
func factorPQ(ctx context.Context, pq []byte) (uint64, uint64, error) {
	if len(pq) == 0 || len(pq) > 8 {
		return 0, 0, errors.New("mtproto: invalid pq")
	}
	var padded [8]byte
	copy(padded[8-len(pq):], pq)
	n := binary.BigEndian.Uint64(padded[:])
	if n < 4 || n > 1<<63-1 {
		return 0, 0, errors.New("mtproto: invalid pq")
	}
	if n%2 == 0 {
		return 0, 0, errors.New("mtproto: invalid pq")
	}
	for attempt := 0; attempt < 32; attempt++ {
		var seed [16]byte
		if _, err := rand.Read(seed[:]); err != nil {
			return 0, 0, err
		}
		x := binary.LittleEndian.Uint64(seed[:8])%(n-2) + 2
		y := x
		c := binary.LittleEndian.Uint64(seed[8:])%(n-1) + 1
		for i := 0; i < 1_000_000; i++ {
			if i%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return 0, 0, err
				}
			}
			x = (mulMod(x, x, n) + c) % n
			y = (mulMod(y, y, n) + c) % n
			y = (mulMod(y, y, n) + c) % n
			var delta uint64
			if x > y {
				delta = x - y
			} else {
				delta = y - x
			}
			d := gcd(delta, n)
			if d == 1 {
				continue
			}
			if d == n {
				break
			}
			p, q := d, n/d
			if p > q {
				p, q = q, p
			}
			return p, q, nil
		}
	}
	return 0, 0, errors.New("mtproto: pq factorization failed")
}
func mulMod(a, b, n uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	_, r := bits.Div64(hi, lo, n)
	return r
}
func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
