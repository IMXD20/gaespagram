package telegram

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"io"
	"math/big"

	"github.com/IMXD20/gaespagram/mtproto"
	"github.com/IMXD20/gaespagram/schema"

	"github.com/cronokirby/saferith"
	"golang.org/x/crypto/pbkdf2"
)

func digest(parts ...[]byte) [32]byte {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	var result [32]byte
	copy(result[:], h.Sum(nil))
	return result
}
func salted(data, salt []byte) [32]byte { return digest(salt, data, salt) }

// passwordProof implements the KDF and SRP client proof specified by Telegram.
func passwordProof(params *schema.CAccountPassword, password string, random io.Reader) (*schema.CInputCheckPasswordSRP, error) {
	if params == nil || params.CurrentAlgo == nil || params.SrpB == nil || params.SrpId == nil {
		return nil, errors.New("telegram: missing SRP parameters")
	}
	algo, ok := (*params.CurrentAlgo).(*schema.CPasswordKdfAlgoSHA256SHA256PBKDF2HMACSHA512iter100000SHA256ModPow)
	if !ok || algo == nil {
		return nil, errors.New("telegram: unsupported password algorithm")
	}
	if len(algo.P) != 256 || len(algo.Salt1) > 1024 || len(algo.Salt2) > 1024 || len(*params.SrpB) == 0 || len(*params.SrpB) > 256 {
		return nil, errors.New("telegram: invalid SRP parameters")
	}
	if err := mtproto.ValidateDHGroup(algo.G, algo.P); err != nil {
		return nil, err
	}
	prime := new(big.Int).SetBytes(algo.P)
	bInt := new(big.Int).SetBytes(*params.SrpB)
	if bInt.Sign() <= 0 || bInt.Cmp(prime) >= 0 {
		return nil, errors.New("telegram: invalid SRP server value")
	}
	B := bInt.FillBytes(make([]byte, 256))
	gBytes := make([]byte, 256)
	gBytes[255] = byte(algo.G)
	first := salted([]byte(password), algo.Salt1)
	second := salted(first[:], algo.Salt2)
	stretched := pbkdf2.Key(second[:], algo.Salt1, 100000, 64, sha512.New)
	xHash := salted(stretched, algo.Salt2)
	x := new(saferith.Nat).SetBytes(xHash[:])
	modulus := saferith.ModulusFromBytes(algo.P)
	g := new(saferith.Nat).SetBytes(gBytes)
	v := new(saferith.Nat).Exp(g, x, modulus)
	kHash := digest(algo.P, gBytes)
	k := new(saferith.Nat).SetBytes(kHash[:])
	kv := new(saferith.Nat).ModMul(k, v, modulus)
	t := new(saferith.Nat).ModSub(new(saferith.Nat).SetBytes(B), kv, modulus)
	// t depends on the password. Compare fixed-size values in constant time.
	lowerInt := new(big.Int).Lsh(big.NewInt(1), 1984)
	upperInt := new(big.Int).Sub(prime, lowerInt)
	lower := new(saferith.Nat).SetBytes(lowerInt.FillBytes(make([]byte, 256)))
	upper := new(saferith.Nat).SetBytes(upperInt.FillBytes(make([]byte, 256)))
	greater, _, _ := t.Cmp(lower)
	_, _, less := t.Cmp(upper)
	if greater != 1 || less != 1 {
		return nil, errors.New("telegram: invalid SRP exchange value")
	}
	if random == nil {
		random = rand.Reader
	}
	for attempt := 0; attempt < 8; attempt++ {
		var aBytes [256]byte
		if _, err := io.ReadFull(random, aBytes[:]); err != nil {
			return nil, err
		}
		a := new(saferith.Nat).SetBytes(aBytes[:])
		A := new(saferith.Nat).Exp(g, a, modulus).FillBytes(make([]byte, 256))
		if err := mtproto.ValidateDHPublicValue(algo.G, algo.P, A); err != nil {
			continue
		}
		uHash := digest(A, B)
		u := new(saferith.Nat).SetBytes(uHash[:])
		if u.EqZero() == 1 {
			continue
		}
		ux := new(saferith.Nat).Mul(u, x, 512)
		exponent := new(saferith.Nat).Add(a, ux, 2049)
		shared := new(saferith.Nat).Exp(t, exponent, modulus).FillBytes(make([]byte, 256))
		key := digest(shared)
		ph, gh := digest(algo.P), digest(gBytes)
		for i := range ph {
			ph[i] ^= gh[i]
		}
		salt1, salt2 := digest(algo.Salt1), digest(algo.Salt2)
		m1 := digest(ph[:], salt1[:], salt2[:], A, B, key[:])
		return &schema.CInputCheckPasswordSRP{SrpId: *params.SrpId, A: A, M1: m1[:]}, nil
	}
	return nil, errors.New("telegram: could not generate SRP public value")
}
