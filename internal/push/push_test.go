package push

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func decode(t *testing.T, s string) []byte {
	t.Helper()
	b, err := b64.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Contoh resmi dari RFC 8291 lampiran A.
var example = Subscription{Endpoint: "https://push.example.net/push/x",
	P256dh: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", Auth: "BTBZMqHH6r4Tts7J_aSIgg"}

func TestEncryptRFC8291(t *testing.T) {
	own, err := ecdh.P256().NewPrivateKey(decode(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encrypt(example, []byte("When I grow up, I want to be a watermelon"), decode(t, "DGv6ra1nlYgDCS1FRnbzlw"), own)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Fatal(b64.EncodeToString(got))
	}
}

func TestSend(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, "https://sprintline.test")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := New(dir, ""); err != nil || again.PublicKey() != s.PublicKey() {
		t.Fatal("kunci tidak bertahan", err)
	}
	status, auth, hits := 201, "", 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		auth = r.Header.Get("Authorization")
		if b, _ := io.ReadAll(r.Body); len(b) < 100 || r.Header.Get("Content-Encoding") != "aes128gcm" || r.Header.Get("TTL") == "" {
			t.Errorf("permintaan salah: %v", r.Header)
		}
		w.Header().Set("Location", "/lain")
		w.WriteHeader(status)
	}))
	defer srv.Close()
	v := example
	v.Endpoint = srv.URL + "/x"

	// Alamat lokal ditolak sebelum tersambung.
	if err := s.Send(context.Background(), v, []byte("x")); err == nil || hits != 0 || !strings.Contains(err.Error(), "tidak diizinkan") {
		t.Fatal(err, hits)
	}
	redirect := s.client.CheckRedirect
	s.client = srv.Client()
	s.client.CheckRedirect = redirect
	if err := s.Send(context.Background(), v, []byte("x")); err != nil {
		t.Fatal(err)
	}
	token, key, _ := strings.Cut(strings.TrimPrefix(auth, "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	sig, sum := decode(t, parts[2]), sha256.Sum256([]byte(parts[0]+"."+parts[1]))
	if key != s.PublicKey() || !ecdsa.Verify(&s.key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("tanda tangan salah")
	}
	var claims struct{ Aud, Sub string }
	json.Unmarshal(decode(t, parts[1]), &claims)
	if claims.Aud != srv.URL || claims.Sub != "https://sprintline.test" {
		t.Fatalf("%+v", claims)
	}
	hits, status = 0, 307
	if err := s.Send(context.Background(), v, []byte("x")); err == nil || hits != 1 {
		t.Fatal("pengalihan diikuti", err, hits)
	}
	status = 410
	if err := s.Send(context.Background(), v, []byte("x")); !errors.Is(err, ErrGone) {
		t.Fatal(err)
	}
}

func TestPublicOnly(t *testing.T) {
	for address, want := range map[string]bool{
		"142.250.4.95:443": true, "[2404:6800:4003:c00::5f]:443": true, "142.250.4.95:80": false, "127.0.0.1:443": false, "10.1.2.3:443": false,
		"192.168.1.1:443": false, "172.16.0.1:443": false, "169.254.169.254:443": false, "100.64.0.1:443": false, "0.0.0.0:443": false, "255.255.255.255:443": false,
		"[::1]:443": false, "[::]:443": false, "[fe80::1]:443": false, "[fd00::1]:443": false, "[::ffff:127.0.0.1]:443": false, "[64:ff9b::7f00:1]:443": false, "[2002:7f00:1::]:443": false,
	} {
		if got := publicOnly("tcp", address, nil) == nil; got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
	for _, v := range []string{"http://push.example.net/x", "https://a@push.example.net/x", "https://push.example.net:8443/x", "https:///x", "file:///etc/passwd", "", "https://x/" + strings.Repeat("a", 1000)} {
		s := example
		if s.Endpoint = v; s.Valid() {
			t.Errorf("diterima: %s", v)
		}
	}
	bad := example
	bad.Auth = "AAAA"
	if !example.Valid() || bad.Valid() {
		t.Error("pemeriksaan kunci salah")
	}
}
