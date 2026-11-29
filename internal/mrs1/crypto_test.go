package mrs1

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type vectors struct {
	AuthMessage     string `json:"auth_message"`
	ClientKey       string `json:"client_key"`
	ClientProof     string `json:"client_proof"`
	DataC2SKey      string `json:"data_c2s_key"`
	HsTagKey        string `json:"hs_tag_key"`
	Iterations      string `json:"iterations"`
	PHex            string `json:"p_hex"`
	Password        string `json:"password"`
	PRK             string `json:"prk"`
	Salt            string `json:"salt"`
	SealedLeave     string `json:"sealed_leave"`
	ServerKey       string `json:"server_key"`
	ServerPublic    string `json:"server_public"`
	ServerSignature string `json:"server_signature"`
	StoredKey       string `json:"stored_key"`
	TH1             string `json:"th1"`
	Username        string `json:"username"`
}

func loadVectors(t *testing.T) vectors {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "mrs1_vectors.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMRS1Vectors(t *testing.T) {
	v := loadVectors(t)
	serverPub := mustHex(t, v.ServerPublic)

	if got := HashPassword(v.Password); got != v.PHex {
		t.Fatalf("p_hex: got %s want %s", got, v.PHex)
	}
	if got := hex.EncodeToString(Salt(serverPub, v.Username)); got != v.Salt {
		t.Fatalf("salt mismatch")
	}

	ver := DeriveVerifier(v.PHex, serverPub, v.Username)
	if hex.EncodeToString(ver.ClientKey[:]) != v.ClientKey {
		t.Fatalf("client_key mismatch")
	}
	if hex.EncodeToString(ver.StoredKey[:]) != v.StoredKey {
		t.Fatalf("stored_key mismatch")
	}
	if hex.EncodeToString(ver.ServerKey[:]) != v.ServerKey {
		t.Fatalf("server_key mismatch")
	}

	th1 := Hash([]byte("MRS1-th1"),
		bytes.Repeat([]byte{1}, 32),
		bytes.Repeat([]byte{2}, 16),
		bytes.Repeat([]byte{3}, 32),
		serverPub,
		bytes.Repeat([]byte{4}, 16),
	)
	if hex.EncodeToString(th1[:]) != v.TH1 {
		t.Fatalf("th1 mismatch\ngot  %s\nwant %s", hex.EncodeToString(th1[:]), v.TH1)
	}

	am := Hash([]byte("MRS1-auth"), th1[:], []byte(v.Username))
	if hex.EncodeToString(am[:]) != v.AuthMessage {
		t.Fatalf("auth_message mismatch")
	}
	proof := ClientProof(ver, am[:])
	if hex.EncodeToString(proof) != v.ClientProof {
		t.Fatalf("client_proof mismatch")
	}
	if hex.EncodeToString(ServerSignature(ver, am[:])) != v.ServerSignature {
		t.Fatalf("server_signature mismatch")
	}

	prk := Extract(bytes.Repeat([]byte{5}, 64))
	if hex.EncodeToString(prk) != v.PRK {
		t.Fatalf("prk mismatch")
	}
	if hex.EncodeToString(Expand(prk, "MRS1 hs tag", th1[:])) != v.HsTagKey {
		t.Fatalf("hs_tag_key mismatch")
	}
	dataKey := Expand(prk, "MRS1 data c2s", th1[:])
	if hex.EncodeToString(dataKey) != v.DataC2SKey {
		t.Fatalf("data_c2s_key mismatch")
	}

	sealed := SealData(AEAD(dataKey), 7, 1, []byte{PacketTypeLeave})
	if hex.EncodeToString(sealed) != v.SealedLeave {
		t.Fatalf("sealed_leave mismatch\ngot  %s\nwant %s", hex.EncodeToString(sealed), v.SealedLeave)
	}
}

func TestPacketBuilders(t *testing.T) {
	j := JoinPacket("gw1", 105)
	if j[0] != PacketTypeJoin {
		t.Fatal("join type")
	}
	o := OpusAudioPacket("gw1", []byte{1, 2, 3})
	if o[0] != PacketTypeAudioOpus {
		t.Fatal("opus type")
	}
	f := FloorRequestPacket(150, "inj1", 1)
	if f[0] != PacketTypeFloorRequest {
		t.Fatal("floor type")
	}
}
