// Package push mengirim Web Push (RFC 8030, 8291, dan 8292) memakai pustaka standar saja.
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// ErrGone berarti langganan sudah tidak berlaku dan perlu dihapus.
var ErrGone = errors.New("langganan push sudah berakhir")

type Subscription struct {
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"`
	Auth     string `json:"auth"`
}

type Sender struct {
	key     *ecdsa.PrivateKey
	public  []byte
	subject string
	client  *http.Client
}

var b64 = base64.RawURLEncoding

// New membaca kunci server, atau membuatnya saat pertama kali dijalankan. Jika berkasnya
// hilang, browser berlangganan ulang dengan kunci baru saat aplikasi dibuka.
func New(dataDir, baseURL string) (*Sender, error) {
	file := filepath.Join(dataDir, "vapid.pem")
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		if raw, err = createKey(file); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("%s rusak", file)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%s bukan kunci P-256", file)
	}
	pub, err := key.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: publicOnly}
	return &Sender{key: key, public: pub.Bytes(), subject: strings.Replace(baseURL, "http://", "https://", 1), // syarat RFC 8292
		client: &http.Client{
			Timeout:       10 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport:     &http.Transport{DialContext: dialer.DialContext, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 2, IdleConnTimeout: time.Minute},
		}}, nil
}

func createKey(file string) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	raw := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	return raw, os.WriteFile(file, raw, 0o600)
}

// PublicKey diberikan ke browser saat berlangganan.
func (s *Sender) PublicKey() string { return b64.EncodeToString(s.public) }

// Alamat khusus yang tidak dikenali oleh pemeriksaan bawaan netip.
var reserved = func() (out []netip.Prefix) {
	for _, v := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "2001::/23", "2001:db8::/32", "2002::/16"} {
		out = append(out, netip.MustParsePrefix(v))
	}
	return out
}()

// publicOnly dijalankan pada IP yang benar-benar dituju, setelah DNS dibaca, sehingga
// alamat dari browser tidak bisa dipakai untuk menyentuh jaringan internal.
func publicOnly(_, address string, _ syscall.RawConn) error {
	a, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := a.Addr().Unmap()
	ok := a.Port() == 443 && ip.IsGlobalUnicast() && !ip.IsPrivate()
	for _, p := range reserved {
		ok = ok && !p.Contains(ip)
	}
	if !ok {
		return fmt.Errorf("alamat push tidak diizinkan: %s", address)
	}
	return nil
}

// Valid memeriksa langganan yang dikirim browser.
func (v Subscription) Valid() bool {
	u, err := url.Parse(v.Endpoint)
	if err != nil || len(v.Endpoint) > 1000 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	_, _, err = v.keys()
	return err == nil
}

func (v Subscription) keys() (*ecdh.PublicKey, []byte, error) {
	raw, err := b64.DecodeString(v.P256dh)
	if err != nil {
		return nil, nil, err
	}
	pub, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		return nil, nil, err
	}
	auth, err := b64.DecodeString(v.Auth)
	if err == nil && len(auth) != 16 {
		err = errors.New("kunci auth harus 16 byte")
	}
	return pub, auth, err
}

func (s *Sender) Send(ctx context.Context, v Subscription, message []byte) error {
	salt := make([]byte, 16)
	rand.Read(salt)
	own, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	body, err := encrypt(v, message, salt, own)
	if err != nil {
		return err
	}
	token, err := s.token(v.Endpoint, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Authorization", "vapid t="+token+", k="+s.PublicKey())
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrGone
	case res.StatusCode/100 != 2:
		return fmt.Errorf("layanan push menjawab %d", res.StatusCode)
	}
	return nil
}

// token membuat JWT ES256 yang membuktikan pengirimnya (VAPID).
func (s *Sender) token(endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": s.subject})
	if err != nil {
		return "", err
	}
	text := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(text))
	r, z, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	z.FillBytes(sig[32:])
	return text + "." + b64.EncodeToString(sig), nil
}

// encrypt mengikuti RFC 8291 dengan satu rekaman, sehingga hanya browser tujuan yang dapat membacanya.
func encrypt(v Subscription, message, salt []byte, own *ecdh.PrivateKey) ([]byte, error) {
	const record = 4096
	if len(message) > record-17-86 {
		return nil, errors.New("pesan push terlalu panjang")
	}
	theirs, auth, err := v.keys()
	if err != nil {
		return nil, err
	}
	shared, err := own.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	mine := own.PublicKey().Bytes()
	derive := func(secret, salt []byte, info string, n int) []byte {
		out, e := hkdf.Key(sha256.New, secret, salt, info, n)
		if err == nil {
			err = e
		}
		return out
	}
	secret := derive(shared, auth, "WebPush: info\x00"+string(theirs.Bytes())+string(mine), 32)
	key := derive(secret, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce := derive(secret, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	head := binary.BigEndian.AppendUint32(bytes.Clone(salt), record)
	head = append(append(head, byte(len(mine))), mine...)
	return gcm.Seal(head, nonce, append(bytes.Clone(message), 2), nil), nil
}
