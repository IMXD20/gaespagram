package mtproto

import (
	"crypto/aes"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
)

var errInvalidMessage = errors.New("mtproto: invalid encrypted message")

// ige implements the AES-256 IGE mode required by MTProto.
func ige(data, key, iv []byte, encrypt bool) ([]byte, error) {
	out := make([]byte, len(data))
	if err := igeInto(out, data, key, iv, encrypt); err != nil {
		return nil, err
	}
	return out, nil
}

// igeInto permits exact in-place operation as well as distinct buffers.
func igeInto(out, data, key, iv []byte, encrypt bool) error {
	if len(key) != 32 || len(iv) != 32 || len(data)%16 != 0 {
		return errInvalidMessage
	}
	if len(out) != len(data) {
		return errInvalidMessage
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	var first, second, tmp, original [16]byte
	copy(first[:], iv[:16])
	copy(second[:], iv[16:])
	for offset := 0; offset < len(data); offset += 16 {
		input := data[offset : offset+16]
		output := out[offset : offset+16]
		copy(original[:], input)
		if encrypt {
			for i := 0; i < 16; i++ {
				tmp[i] = input[i] ^ first[i]
			}
			block.Encrypt(tmp[:], tmp[:])
			for i := 0; i < 16; i++ {
				output[i] = tmp[i] ^ second[i]
			}
			copy(first[:], output)
			copy(second[:], original[:])
		} else {
			for i := 0; i < 16; i++ {
				tmp[i] = input[i] ^ second[i]
			}
			block.Decrypt(tmp[:], tmp[:])
			for i := 0; i < 16; i++ {
				output[i] = tmp[i] ^ first[i]
			}
			copy(first[:], original[:])
			copy(second[:], output)
		}
	}
	return nil
}
func authKeyID(key [256]byte) [8]byte {
	h := sha1.Sum(key[:])
	var id [8]byte
	copy(id[:], h[12:])
	return id
}
func deriveAES(key [256]byte, msgKey []byte, x int) ([32]byte, [32]byte) {
	var aInput [52]byte
	copy(aInput[:16], msgKey)
	copy(aInput[16:], key[x:x+36])
	a := sha256.Sum256(aInput[:])
	var bInput [52]byte
	copy(bInput[:36], key[x+40:x+76])
	copy(bInput[36:], msgKey)
	b := sha256.Sum256(bInput[:])
	var aesKey, iv [32]byte
	copy(aesKey[:8], a[:8])
	copy(aesKey[8:24], b[8:24])
	copy(aesKey[24:], a[24:])
	copy(iv[:8], b[:8])
	copy(iv[8:24], a[8:24])
	copy(iv[24:], b[24:])
	return aesKey, iv
}
func seal(key [256]byte, salt, sessionID, msgID int64, seq int32, body []byte) ([]byte, error) {
	return sealInto(nil, key, salt, sessionID, msgID, seq, body)
}

func sealInto(dst []byte, key [256]byte, salt, sessionID, msgID int64, seq int32, body []byte) ([]byte, error) {
	if len(body) == 0 || len(body)%4 != 0 || len(body) > maxPacketSize-128 {
		return nil, errInvalidMessage
	}
	padding := 12 + (16-(32+len(body)+12)%16)%16
	size := 24 + 32 + len(body) + padding
	if cap(dst) < size {
		dst = make([]byte, size)
	} else {
		dst = dst[:size]
	}
	plain := dst[24:]
	binary.LittleEndian.PutUint64(plain[0:], uint64(salt))
	binary.LittleEndian.PutUint64(plain[8:], uint64(sessionID))
	binary.LittleEndian.PutUint64(plain[16:], uint64(msgID))
	binary.LittleEndian.PutUint32(plain[24:], uint32(seq))
	binary.LittleEndian.PutUint32(plain[28:], uint32(len(body)))
	copy(plain[32:], body)
	if _, err := io.ReadFull(rand.Reader, plain[32+len(body):]); err != nil {
		return nil, err
	}
	hash := sha256.New()
	hash.Write(key[88:120])
	hash.Write(plain)
	sum := hash.Sum(nil)
	msgKey := sum[8:24]
	aesKey, iv := deriveAES(key, msgKey, 0)
	if err := igeInto(plain, plain, aesKey[:], iv[:], true); err != nil {
		return nil, err
	}
	id := authKeyID(key)
	copy(dst, id[:])
	copy(dst[8:], msgKey)
	return dst, nil
}

type encryptedMessage struct {
	salt, sessionID, msgID int64
	seq                    int32
	body                   []byte
}

func openPacket(key [256]byte, sessionID int64, packet []byte) (encryptedMessage, error) {
	var out encryptedMessage
	if len(packet) < 24+48 || (len(packet)-24)%16 != 0 {
		return out, errInvalidMessage
	}
	id := authKeyID(key)
	if subtle.ConstantTimeCompare(id[:], packet[:8]) != 1 {
		return out, errInvalidMessage
	}
	msgKey := packet[8:24]
	aesKey, iv := deriveAES(key, msgKey, 8)
	plain := packet[24:]
	if err := igeInto(plain, plain, aesKey[:], iv[:], false); err != nil {
		return out, errInvalidMessage
	}
	hash := sha256.New()
	hash.Write(key[96:128])
	hash.Write(plain)
	sum := hash.Sum(nil)
	if subtle.ConstantTimeCompare(sum[8:24], msgKey) != 1 {
		return out, errInvalidMessage
	}
	out.salt = int64(binary.LittleEndian.Uint64(plain))
	out.sessionID = int64(binary.LittleEndian.Uint64(plain[8:]))
	out.msgID = int64(binary.LittleEndian.Uint64(plain[16:]))
	out.seq = int32(binary.LittleEndian.Uint32(plain[24:]))
	n := int64(int32(binary.LittleEndian.Uint32(plain[28:])))
	if out.sessionID != sessionID || out.msgID&1 != 1 || n <= 0 || n%4 != 0 || n > int64(len(plain)-32) {
		return encryptedMessage{}, errInvalidMessage
	}
	padding := int64(len(plain)-32) - n
	if padding < 12 || padding > 1024 {
		return encryptedMessage{}, errInvalidMessage
	}
	out.body = plain[32 : 32+int(n)]
	return out, nil
}
