package mrs1

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"

	"golang.org/x/crypto/hkdf"
	"golang.org/x/crypto/pbkdf2"
)

const (
	scramIterations = 100000
	secVersion      = 1
)

// Packet types for the MRS1 secure layer and ordinary MeshRelay payloads.
const (
	PacketTypeAudio     byte = 0x00
	PacketTypeHeartbeat byte = 0x02
	PacketTypeJoin      byte = 0x03
	PacketTypeLeave     byte = 0x04
	PacketTypeAudioOpus byte = 0x10

	PacketTypeFloorRequest byte = 0x20

	PacketTypeSecHello      byte = 0x40
	PacketTypeSecHelloReply byte = 0x41
	PacketTypeSecAuth       byte = 0x42
	PacketTypeSecAuthReply  byte = 0x43
	PacketTypeSecData       byte = 0x44
	PacketTypeSecRetry      byte = 0x45
)

// Verifier holds the SCRAM-style keys derived from a credential.
type Verifier struct {
	ClientKey [32]byte
	StoredKey [32]byte
	ServerKey [32]byte
}

// HashPassword returns lowercase hex SHA-256 of the credential string.
func HashPassword(password string) string {
	h := sha256.Sum256([]byte(password))
	return hex.EncodeToString(h[:])
}

// Salt returns SHA-256("MRS1-salt" | S | username).
func Salt(serverPub []byte, username string) []byte {
	h := sha256.New()
	h.Write([]byte("MRS1-salt"))
	h.Write(serverPub)
	h.Write([]byte(username))
	return h.Sum(nil)
}

// DeriveVerifier builds ClientKey / StoredKey / ServerKey from P (hex password hash).
func DeriveVerifier(pHex string, serverPub []byte, username string) Verifier {
	salted := pbkdf2.Key([]byte(pHex), Salt(serverPub, username), scramIterations, 32, sha256.New)
	var v Verifier
	copy(v.ClientKey[:], HMACSHA256(salted, []byte("Client Key")))
	v.StoredKey = sha256.Sum256(v.ClientKey[:])
	copy(v.ServerKey[:], HMACSHA256(salted, []byte("Server Key")))
	return v
}

// ClientProof = ClientKey XOR HMAC(StoredKey, authMessage).
func ClientProof(v Verifier, authMessage []byte) []byte {
	sig := HMACSHA256(v.StoredKey[:], authMessage)
	out := make([]byte, 32)
	for i := range out {
		out[i] = v.ClientKey[i] ^ sig[i]
	}
	return out
}

// ServerSignature = HMAC(ServerKey, authMessage).
func ServerSignature(v Verifier, authMessage []byte) []byte {
	return HMACSHA256(v.ServerKey[:], authMessage)
}

// Hash concatenates parts and returns SHA-256.
func Hash(parts ...[]byte) [32]byte {
	h := sha256.New()
	for _, p := range parts {
		h.Write(p)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// Expand is HKDF-Expand with info = label || th, length 32.
func Expand(prk []byte, label string, th []byte) []byte {
	out := make([]byte, 32)
	r := hkdf.Expand(sha256.New, prk, append([]byte(label), th...))
	if _, err := io.ReadFull(r, out); err != nil {
		panic(err)
	}
	return out
}

// Extract is HKDF-Extract with salt = "MRS1".
func Extract(ikm []byte) []byte {
	return hkdf.Extract(sha256.New, ikm, []byte("MRS1"))
}

// AEAD returns AES-256-GCM for a 32-byte key.
func AEAD(key []byte) cipher.AEAD {
	b, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		panic(err)
	}
	return g
}

// Nonce is 8 zero bytes followed by a big-endian counter.
func Nonce(ctr uint32) []byte {
	n := make([]byte, 12)
	binary.BigEndian.PutUint32(n[8:], ctr)
	return n
}

// HMACSHA256 returns HMAC-SHA256(key, data).
func HMACSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

// PutStr appends a length-prefixed UTF-8 string.
func PutStr(b []byte, v string) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(v)))
	return append(b, v...)
}

// SealData builds 0x44 | session | counter | AEAD(inner).
func SealData(aead cipher.AEAD, session, ctr uint32, inner []byte) []byte {
	out := make([]byte, 9, 9+len(inner)+16)
	out[0] = PacketTypeSecData
	binary.BigEndian.PutUint32(out[1:5], session)
	binary.BigEndian.PutUint32(out[5:9], ctr)
	return aead.Seal(out, Nonce(ctr), inner, out[:9])
}

// OpenData decrypts a 0x44 session packet. Returns the inner payload.
func OpenData(aead cipher.AEAD, session uint32, pkt []byte) ([]byte, uint32, error) {
	if len(pkt) < 9+16 || pkt[0] != PacketTypeSecData {
		return nil, 0, errBadPacket
	}
	if binary.BigEndian.Uint32(pkt[1:5]) != session {
		return nil, 0, errBadPacket
	}
	ctr := binary.BigEndian.Uint32(pkt[5:9])
	inner, err := aead.Open(nil, Nonce(ctr), pkt[9:], pkt[:9])
	return inner, ctr, err
}

type packetError string

func (e packetError) Error() string { return string(e) }

const errBadPacket = packetError("bad secure packet")
