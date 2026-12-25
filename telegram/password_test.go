package telegram

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"github.com/IMXD20/gaespagram/mtproto"
	"golang.org/x/crypto/pbkdf2"
	"math/big"
	"testing"

	"github.com/IMXD20/gaespagram/schema"
)

const testPrimeHex = "c71caeb9c6b1c9048e6c522f70f13f73980d40238e3e21c14934d037563d930f48198a0aa7c14058229493d22530f4dbfa336f6e0ac925139543aed44cce7c3720fd51f69458705ac68cd4fe6b6b13abdc9746512969328454f18faf8c595f642477fe96bb2a941d5bcd1d4ac8cc49880708fa9b378e3c4f3a9060bee67cf9a4a4a695811051907e162753b56b0f6b410dba74d8a84b2a14b3144e0ef1284754fd17ed950d5965b4b9dd46582db1178d169c6bc465b0d6ff9ca3928fef5b9ae4e418fc15e83ebea0f87fa9ff5eed70050ded2849f47bf959d956850ce929851f0d8115f635b105ee2e4e15d04b2454bf6f4fadf034b10403119cd8e3b92fcc5b"
const testServerBHex = "666ca87a45291837f018a65a746c180fce08ae834ade0c3ce2c46974edc06d2bf607962b4938f1044fda72e4778c8dcc4dc98d0a55635acb31969616881fa00046fd4f9a8d3b622208e7d836b50a2b67739774bdfeea6e2016f31d1c6412ea056aea6f5e01401f4f95a8f8ab38223bc8f414053a6af14eed118c5a697fc2738d723bfbbf175606fb9d259b219162d28d5c3a00850d5c1370a1c5e4db86d0e948840bed878143ac0f855ba4a579e87cccf94eb7f0bd00bca19a53c33e214b5592106808c5db5c83beca388e35490c7fa3137a0e1411287009ab1a723b897995edcbaa67fbe05bd3930dd806dad5aed5e777a4c84e58c61196f35df79d5df58fe7"

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	v, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func TestPasswordProofVector(t *testing.T) {
	p := mustHex(t, testPrimeHex)
	B := mustHex(t, testServerBHex)
	expectedA := mustHex(t, "0ede213a1f6b36b3f6d8f304a940d8ca8a9a66aee68f94d34220ba440e0c9292dbbbdd194046919cc7151c32b5d06d08426a71de4c1a3a97d75bdfe9a41ccd3da0d6f76e7e6a51642aa78ccf478b6fbc395e8a546682df3e6ed61d71070d12b6d90199a57459e9d3ff77cd9d734dababb6e5c7c13ec9b3973638e470d9446d52064bc7b230fac3ef48380a81c863f125e517317f4473b26bad0462d78ce086743abef4d4aa112f666fb7419719775ee4e1da386e70060cde04d33b283e644489522b3021e857075a5202377e5805000547d2ff27eb2244dfa995fe794a6f89941eeae119a781402035ab263ae109019d89a1775f5d29f29146b000a2ac8ed300")
	expectedM := mustHex(t, "9614c27318bbe6a09ec0b77da03913718496f0600875d1a977b4920a52470903")
	var algo schema.TPasswordKdfAlgo = &schema.CPasswordKdfAlgoSHA256SHA256PBKDF2HMACSHA512iter100000SHA256ModPow{Salt1: []byte("first salt"), Salt2: []byte("second salt"), G: 3, P: p}
	id := int64(7)
	params := &schema.CAccountPassword{CurrentAlgo: &algo, SrpB: &B, SrpId: &id}
	proof, err := passwordProof(params, "test password", bytes.NewReader(bytes.Repeat([]byte{66}, 256)))
	if err != nil {
		t.Fatal(err)
	}
	if proof.SrpId != id || !bytes.Equal(proof.A, expectedA) || !bytes.Equal(proof.M1, expectedM) {
		t.Fatalf("proof mismatch: A=%x M1=%x", proof.A, proof.M1)
	}
	bad := []byte{0}
	params.SrpB = &bad
	if _, err = passwordProof(params, "test password", bytes.NewReader(bytes.Repeat([]byte{66}, 256))); err == nil {
		t.Fatal("accepted invalid server value")
	}
}

func TestTwoStepLoginAgainstVerifier(t *testing.T) {
	prime := mustHex(t, testPrimeHex)
	B := mustHex(t, testServerBHex)
	salt1, salt2 := []byte("first salt"), []byte("second salt")
	id := int64(77)
	var algo schema.TPasswordKdfAlgo = &schema.CPasswordKdfAlgoSHA256SHA256PBKDF2HMACSHA512iter100000SHA256ModPow{Salt1: salt1, Salt2: salt2, G: 3, P: prime}
	params := &schema.CAccountPassword{CurrentAlgo: &algo, SrpB: &B, SrpId: &id}
	p := new(big.Int).SetBytes(prime)
	g := big.NewInt(3)
	gBytes := g.FillBytes(make([]byte, 256))
	h1 := salted([]byte("test password"), salt1)
	h2 := salted(h1[:], salt2)
	derived := pbkdf2.Key(h2[:], salt1, 100000, 64, sha512.New)
	xh := salted(derived, salt2)
	verifier := new(big.Int).Exp(g, new(big.Int).SetBytes(xh[:]), p)
	serverSecret := new(big.Int).SetBytes(bytes.Repeat([]byte{35}, 256))
	var attempts int
	f := newFake(2, false)
	f.invoke = func(r schema.Request) (any, error) {
		switch v := r.(type) {
		case *schema.FAccountGetPassword:
			return params, nil
		case *schema.FAuthCheckPassword:
			attempts++
			if attempts == 1 {
				return nil, &schema.RPCError{Code: 400, Message: "SRP_ID_INVALID"}
			}
			proof, ok := v.Password.(*schema.CInputCheckPasswordSRP)
			if !ok || proof.SrpId != id {
				return nil, errors.New("wrong proof type")
			}
			uh := digest(proof.A, B)
			u := new(big.Int).SetBytes(uh[:])
			A := new(big.Int).SetBytes(proof.A)
			base := new(big.Int).Exp(verifier, u, p)
			base.Mul(base, A)
			base.Mod(base, p)
			shared := new(big.Int).Exp(base, serverSecret, p).FillBytes(make([]byte, 256))
			key := digest(shared)
			ph, gh := digest(prime), digest(gBytes)
			for i := range ph {
				ph[i] ^= gh[i]
			}
			s1, s2 := digest(salt1), digest(salt2)
			expected := digest(ph[:], s1[:], s2[:], proof.A, B, key[:])
			if !bytes.Equal(expected[:], proof.M1) {
				return nil, &schema.RPCError{Code: 400, Message: "PASSWORD_HASH_INVALID"}
			}
			return &schema.CAuthAuthorization{}, nil
		}
		return nil, errors.New("unexpected request")
	}
	c := fakeOpen(t, 2, func(context.Context, mtproto.Options) (connection, error) { return f, nil })
	if _, err := c.CheckPasswordContext(context.Background(), "test password"); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || !c.Authorized() {
		t.Fatalf("attempts=%d authorized=%v", attempts, c.Authorized())
	}
}
