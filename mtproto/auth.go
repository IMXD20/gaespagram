package mtproto

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"time"

	"github.com/IMXD20/gaespagram/schema"
	"github.com/IMXD20/gaespagram/tl"

	"github.com/cronokirby/saferith"
)

const knownDHPrime = "C71CAEB9C6B1C9048E6C522F70F13F73980D40238E3E21C14934D037563D930F" +
	"48198A0AA7C14058229493D22530F4DBFA336F6E0AC925139543AED44CCE7C37" +
	"20FD51F69458705AC68CD4FE6B6B13ABDC9746512969328454F18FAF8C595F64" +
	"2477FE96BB2A941D5BCD1D4AC8CC49880708FA9B378E3C4F3A9060BEE67CF9A4" +
	"A4A695811051907E162753B56B0F6B410DBA74D8A84B2A14B3144E0EF1284754" +
	"FD17ED950D5965B4B9DD46582DB1178D169C6BC465B0D6FF9CA3928FEF5B9AE4" +
	"E418FC15E83EBEA0F87FA9FF5EED70050DED2849F47BF959D956850CE929851F" +
	"0D8115F635B105EE2E4E15D04B2454BF6F4FADF034B10403119CD8E3B92FCC5B"

// AuthState is the reusable authorization key and its latest server salt.
// Treat Key as a secret. Store it securely and associate it with its DC.
type AuthState struct {
	DC         int
	Test       bool
	Key        [256]byte
	Salt       int64
	TimeOffset time.Duration
}

type messageClock struct {
	last   int64
	offset time.Duration
}

func (c *messageClock) next() int64 {
	t := time.Now().Add(c.offset)
	id := (t.Unix() << 32) | int64((uint64(t.Nanosecond())<<32)/1_000_000_000)
	id &^= 3
	if c.last != 0 && uint64(id) <= uint64(c.last) {
		id = c.last + 4
	}
	c.last = id
	return id
}
func plainInvoke(c *abridgedConn, clock *messageClock, request tl.Object) (tl.Object, error) {
	body, err := tl.Marshal(nil, request)
	if err != nil {
		return nil, err
	}
	packet := make([]byte, 20, len(body)+20)
	binary.LittleEndian.PutUint64(packet[8:], uint64(clock.next()))
	binary.LittleEndian.PutUint32(packet[16:], uint32(len(body)))
	packet = append(packet, body...)
	if err = c.WritePacket(packet); err != nil {
		return nil, err
	}
	response, err := c.ReadPacket()
	if err != nil {
		return nil, err
	}
	if len(response) < 20 || binary.LittleEndian.Uint64(response[:8]) != 0 || binary.LittleEndian.Uint64(response[8:16])&1 != 1 {
		return nil, errors.New("mtproto: invalid plain response")
	}
	n := int(binary.LittleEndian.Uint32(response[16:20]))
	if n != len(response)-20 || n%4 != 0 {
		return nil, errors.New("mtproto: invalid plain response length")
	}
	return schema.Unmarshal(response[20:])
}
func rsaPad(data []byte, modulus *big.Int) ([]byte, error) {
	if len(data) > 144 {
		return nil, errors.New("mtproto: RSA inner data too long")
	}
	padded := make([]byte, 192)
	copy(padded, data)
	if _, err := io.ReadFull(rand.Reader, padded[len(data):]); err != nil {
		return nil, err
	}
	for {
		var key [32]byte
		if _, err := io.ReadFull(rand.Reader, key[:]); err != nil {
			return nil, err
		}
		var inner [224]byte
		for i := range padded {
			inner[i] = padded[len(padded)-1-i]
		}
		hash := sha256.New()
		hash.Write(key[:])
		hash.Write(padded)
		copy(inner[192:], hash.Sum(nil))
		encrypted, err := ige(inner[:], key[:], make([]byte, 32), true)
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256(encrypted)
		var block [256]byte
		for i := range key {
			block[i] = key[i] ^ digest[i]
		}
		copy(block[32:], encrypted)
		value := new(big.Int).SetBytes(block[:])
		if value.Cmp(modulus) >= 0 {
			continue
		}
		value.Exp(value, big.NewInt(65537), modulus)
		return value.FillBytes(make([]byte, 256)), nil
	}
}
func tempAES(newNonce [32]byte, serverNonce [16]byte) ([32]byte, [32]byte) {
	a := sha1.Sum(append(append([]byte{}, newNonce[:]...), serverNonce[:]...))
	b := sha1.Sum(append(append([]byte{}, serverNonce[:]...), newNonce[:]...))
	c := sha1.Sum(append(append([]byte{}, newNonce[:]...), newNonce[:]...))
	var key, iv [32]byte
	copy(key[:20], a[:])
	copy(key[20:], b[:12])
	copy(iv[:8], b[12:])
	copy(iv[8:28], c[:])
	copy(iv[28:], newNonce[:4])
	return key, iv
}
func validDHGroup(g int32, prime *big.Int) bool {
	expected, _ := new(big.Int).SetString(knownDHPrime, 16)
	if prime.Cmp(expected) != 0 {
		return false
	}
	mod := func(n int64) int64 { return new(big.Int).Mod(prime, big.NewInt(n)).Int64() }
	switch g {
	case 2:
		if mod(8) != 7 {
			return false
		}
	case 3:
		if mod(3) != 2 {
			return false
		}
	case 4:
	case 5:
		r := mod(5)
		if r != 1 && r != 4 {
			return false
		}
	case 6:
		r := mod(24)
		if r != 19 && r != 23 {
			return false
		}
	case 7:
		r := mod(7)
		if r != 3 && r != 5 && r != 6 {
			return false
		}
	default:
		return false
	}
	return true
}
func validDH(g int32, prime, public *big.Int) bool {
	if !validDHGroup(g, prime) {
		return false
	}
	lower := new(big.Int).Lsh(big.NewInt(1), 1984)
	upper := new(big.Int).Sub(prime, lower)
	return public.Cmp(lower) > 0 && public.Cmp(upper) < 0
}

// ValidateDHGroup accepts Telegram's documented safe group and generator.
func ValidateDHGroup(g int32, prime []byte) error {
	if !validDHGroup(g, new(big.Int).SetBytes(prime)) {
		return errors.New("mtproto: invalid DH group")
	}
	return nil
}

// ValidateDHPublicValue checks Telegram's recommended DH public-value range.
func ValidateDHPublicValue(g int32, prime, public []byte) error {
	if !validDH(g, new(big.Int).SetBytes(prime), new(big.Int).SetBytes(public)) {
		return errors.New("mtproto: invalid DH public value")
	}
	return nil
}
func nonceEqual(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }
func createAuth(ctx context.Context, c *abridgedConn, dc int32, test bool, clock *messageClock) (AuthState, error) {
	state := AuthState{DC: int(dc), Test: test}
	var nonce [16]byte
	var newNonce [32]byte
	if _, err := io.ReadFull(rand.Reader, nonce[:]); err != nil {
		return state, err
	}
	if _, err := io.ReadFull(rand.Reader, newNonce[:]); err != nil {
		return state, err
	}
	response, err := plainInvoke(c, clock, &schema.FReqPqMulti{Nonce: nonce})
	if err != nil {
		return state, fmt.Errorf("req_pq: %w", err)
	}
	pq, ok := response.(*schema.CResPQ)
	if !ok || !nonceEqual(pq.Nonce[:], nonce[:]) {
		return state, errors.New("mtproto: invalid resPQ")
	}
	var fingerprint int64
	var modulus *big.Int
	expectedKey := uint64(0xd09d1d85de64fd85)
	if test {
		expectedKey = 0xb25898df208d2603
	}
	for _, fp := range pq.ServerPublicKeyFingerprints {
		if hex, found := serverKeys[uint64(fp)]; found && uint64(fp) == expectedKey {
			fingerprint = fp
			modulus, _ = new(big.Int).SetString(hex, 16)
			break
		}
	}
	if modulus == nil {
		return state, errors.New("mtproto: unrecognized server key")
	}
	p, q, err := factorPQ(ctx, pq.Pq)
	if err != nil {
		return state, err
	}
	if p == q || !new(big.Int).SetUint64(p).ProbablyPrime(20) || !new(big.Int).SetUint64(q).ProbablyPrime(20) {
		return state, errors.New("mtproto: invalid pq factors")
	}
	pb, qb := new(big.Int).SetUint64(p).Bytes(), new(big.Int).SetUint64(q).Bytes()
	dcField := dc
	if test {
		dcField += 10000
	}
	inner, err := tl.Marshal(nil, &schema.CPQInnerDataDc{Pq: pq.Pq, P: pb, Q: qb, Nonce: nonce, ServerNonce: pq.ServerNonce, NewNonce: newNonce, Dc: dcField})
	if err != nil {
		return state, err
	}
	encrypted, err := rsaPad(inner, modulus)
	if err != nil {
		return state, err
	}
	response, err = plainInvoke(c, clock, &schema.FReqDHParams{Nonce: nonce, ServerNonce: pq.ServerNonce, P: pb, Q: qb, PublicKeyFingerprint: fingerprint, EncryptedData: encrypted})
	if err != nil {
		return state, fmt.Errorf("req_DH_params: %w", err)
	}
	dh, ok := response.(*schema.CServerDHParamsOk)
	if !ok || !nonceEqual(dh.Nonce[:], nonce[:]) || !nonceEqual(dh.ServerNonce[:], pq.ServerNonce[:]) {
		return state, errors.New("mtproto: invalid DH parameters response")
	}
	key, iv := tempAES(newNonce, pq.ServerNonce)
	answer, err := ige(dh.EncryptedAnswer, key[:], iv[:], false)
	if err != nil || len(answer) < 20 {
		return state, errors.New("mtproto: invalid encrypted DH answer")
	}
	decoder := &tl.Decoder{Data: answer[20:]}
	v := schema.DecodeObject(decoder)
	server, ok := v.(*schema.CServerDHInnerData)
	if decoder.Err != nil || !ok || len(answer)-20-decoder.Offset > 15 {
		return state, errors.New("mtproto: invalid DH answer")
	}
	hash := sha1.Sum(answer[20 : 20+decoder.Offset])
	if !nonceEqual(answer[:20], hash[:]) || !nonceEqual(server.Nonce[:], nonce[:]) || !nonceEqual(server.ServerNonce[:], pq.ServerNonce[:]) {
		return state, errors.New("mtproto: DH answer verification failed")
	}
	prime, ga := new(big.Int).SetBytes(server.DhPrime), new(big.Int).SetBytes(server.GA)
	if !validDH(server.G, prime, ga) {
		return state, errors.New("mtproto: invalid DH parameters")
	}
	state.TimeOffset = time.Duration(int64(server.ServerTime)-time.Now().Unix()) * time.Second
	clock.offset = state.TimeOffset
	var retryID int64
	for attempt := 0; attempt < 5; attempt++ {
		var secret [256]byte
		if _, err := io.ReadFull(rand.Reader, secret[:]); err != nil {
			return state, err
		}
		// The exponent is secret, so use fixed-capacity constant-time arithmetic.
		exponent := new(saferith.Nat).SetBytes(secret[:])
		modulus := saferith.ModulusFromBytes(server.DhPrime)
		generator := new(saferith.Nat).SetUint64(uint64(server.G))
		gbBytes := new(saferith.Nat).Exp(generator, exponent, modulus).FillBytes(make([]byte, 256))
		gb := new(big.Int).SetBytes(gbBytes)
		if !validDH(server.G, prime, gb) {
			continue
		}
		peer := new(saferith.Nat).SetBytes(ga.FillBytes(make([]byte, 256)))
		new(saferith.Nat).Exp(peer, exponent, modulus).FillBytes(state.Key[:])
		body, err := tl.Marshal(nil, &schema.CClientDHInnerData{Nonce: nonce, ServerNonce: pq.ServerNonce, RetryId: retryID, GB: gbBytes})
		if err != nil {
			return AuthState{}, err
		}
		digest := sha1.Sum(body)
		plain := append(append([]byte{}, digest[:]...), body...)
		padding := (16 - len(plain)%16) % 16
		pad := make([]byte, padding)
		if _, err = io.ReadFull(rand.Reader, pad); err != nil {
			return AuthState{}, err
		}
		plain = append(plain, pad...)
		payload, err := ige(plain, key[:], iv[:], true)
		if err != nil {
			return AuthState{}, err
		}
		result, err := plainInvoke(c, clock, &schema.FSetClientDHParams{Nonce: nonce, ServerNonce: pq.ServerNonce, EncryptedData: payload})
		if err != nil {
			return AuthState{}, fmt.Errorf("set_client_DH_params: %w", err)
		}
		authHash := sha1.Sum(state.Key[:])
		var kind byte
		var received [16]byte
		var rn, rs [16]byte
		switch r := result.(type) {
		case *schema.CDhGenOk:
			kind = 1
			received = r.NewNonceHash1
			rn = r.Nonce
			rs = r.ServerNonce
		case *schema.CDhGenRetry:
			kind = 2
			received = r.NewNonceHash2
			rn = r.Nonce
			rs = r.ServerNonce
		case *schema.CDhGenFail:
			kind = 3
			received = r.NewNonceHash3
			rn = r.Nonce
			rs = r.ServerNonce
		default:
			return AuthState{}, errors.New("mtproto: unexpected DH result")
		}
		verify := append(append(append([]byte{}, newNonce[:]...), kind), authHash[:8]...)
		digest = sha1.Sum(verify)
		if !nonceEqual(rn[:], nonce[:]) || !nonceEqual(rs[:], pq.ServerNonce[:]) || !nonceEqual(received[:], digest[4:]) {
			return AuthState{}, errors.New("mtproto: DH result verification failed")
		}
		if kind == 3 {
			return AuthState{}, errors.New("mtproto: DH key generation failed")
		}
		if kind == 2 {
			retryID = int64(binary.LittleEndian.Uint64(authHash[:8]))
			continue
		}
		for i := 0; i < 8; i++ {
			state.Salt |= int64(uint64(newNonce[i]^pq.ServerNonce[i]) << (8 * i))
		}
		return state, nil
	}
	return AuthState{}, errors.New("mtproto: DH key generation retry limit exceeded")
}
