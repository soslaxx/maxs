package protocol

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"
)

const (
	Version = 1
)

const (
	MsgConnect   byte = 0x01
	MsgData      byte = 0x02
	MsgClose     byte = 0x03
	MsgPing      byte = 0x04
	MsgConnectOK byte = 0x05
	MsgError     byte = 0x06
)

type HandshakeRequest struct {
	Version    int    `json:"version"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	ConfigName string `json:"config_name"`
	ClientPub  string `json:"client_pub"`
	Salt       string `json:"salt"`
	Timestamp  int64  `json:"timestamp"`
}

type HandshakeResponse struct {
	OK        bool     `json:"ok"`
	Error     string   `json:"error,omitempty"`
	ServerPub string   `json:"server_pub,omitempty"`
	SessionID string   `json:"session_id,omitempty"`
	Features  []string `json:"features,omitempty"`
}

type SessionCipher struct {
	aead interface {
		Seal(dst, nonce, plaintext, additionalData []byte) []byte
		Open(dst, nonce, ciphertext, additionalData []byte) ([]byte, error)
		NonceSize() int
		Overhead() int
	}
	nonceSalt []byte

	sendCounter uint64
	recvCounter uint64
	mu          sync.Mutex
}

func GenerateX25519Key() (*ecdh.PrivateKey, []byte, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	return priv, priv.PublicKey().Bytes(), nil
}

func DecodePublicKey(b64 string) (*ecdh.PublicKey, error) {
	b, err := base64.RawStdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	return ecdh.X25519().NewPublicKey(b)
}

func DecodeSalt(b64 string) ([]byte, error) {
	return base64.RawStdEncoding.DecodeString(b64)
}

func DeriveShared(priv *ecdh.PrivateKey, peer *ecdh.PublicKey) ([]byte, error) {
	return priv.ECDH(peer)
}

func DeriveSessionCipher(sharedSecret, salt []byte, context string) (*SessionCipher, error) {
	if len(sharedSecret) == 0 {
		return nil, errors.New("empty shared secret")
	}
	info := []byte("maxs-v1|" + context)
	h := hkdf.New(sha256.New, sharedSecret, salt, info)
	k := make([]byte, 32+12)
	if _, err := io.ReadFull(h, k); err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.New(k[:32])
	if err != nil {
		return nil, err
	}
	return &SessionCipher{
		aead:      aead,
		nonceSalt: append([]byte(nil), k[32:44]...),
	}, nil
}

func (s *SessionCipher) nonceFor(counter uint64) []byte {
	n := make([]byte, 12)
	copy(n, s.nonceSalt)
	var c [8]byte
	binary.BigEndian.PutUint64(c[:], counter)
	for i := 0; i < 8; i++ {
		n[4+i] ^= c[i]
	}
	return n
}

func (s *SessionCipher) Encrypt(plain []byte) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sendCounter++
	ctr := s.sendCounter

	header := make([]byte, 8)
	binary.BigEndian.PutUint64(header, ctr)

	nonce := s.nonceFor(ctr)
	ct := s.aead.Seal(nil, nonce, plain, header)

	out := make([]byte, 0, len(header)+len(ct))
	out = append(out, header...)
	out = append(out, ct...)
	return out, nil
}

func (s *SessionCipher) Decrypt(frame []byte) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(frame) < 8+s.aead.Overhead() {
		return nil, errors.New("frame too short")
	}
	header := frame[:8]
	ct := frame[8:]
	counter := binary.BigEndian.Uint64(header)
	if counter <= s.recvCounter {
		return nil, errors.New("replayed or out-of-order frame")
	}
	nonce := s.nonceFor(counter)
	plain, err := s.aead.Open(nil, nonce, ct, header)
	if err != nil {
		return nil, fmt.Errorf("aead open: %w", err)
	}
	s.recvCounter = counter
	return plain, nil
}

func EncodeMessage(msgType byte, payload []byte) []byte {
	out := make([]byte, 1+len(payload))
	out[0] = msgType
	copy(out[1:], payload)
	return out
}

func DecodeMessage(data []byte) (msgType byte, payload []byte, err error) {
	if len(data) < 1 {
		return 0, nil, errors.New("empty message")
	}
	return data[0], data[1:], nil
}

func ValidateClientTimestamp(ts int64, window time.Duration) bool {
	d := time.Since(time.Unix(ts, 0))
	if d < 0 {
		d = -d
	}
	return d <= window
}

func EncodePubB64(pub []byte) string {
	return base64.RawStdEncoding.EncodeToString(pub)
}

func EncodeSaltB64(s []byte) string {
	return base64.RawStdEncoding.EncodeToString(s)
}

func RandomSalt(size int) ([]byte, error) {
	if size <= 0 {
		size = 16
	}
	out := make([]byte, size)
	_, err := rand.Read(out)
	return out, err
}

func ParseConnectPayload(payload []byte) (string, error) {
	if len(payload) == 0 {
		return "", errors.New("empty connect payload")
	}
	if len(payload) > 1024 {
		return "", errors.New("connect payload too long")
	}
	return string(bytes.TrimSpace(payload)), nil
}

var _ = hmac.Equal
