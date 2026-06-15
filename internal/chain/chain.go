package chain

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"maxs/internal/config"
	"maxs/internal/protocol"
)

type UpstreamConn struct {
	ws      *websocket.Conn
	session *protocol.SessionCipher
	wmu     sync.Mutex
	rbuf    []byte
	closed  bool
	cmu     sync.Mutex
}

func Dial(up *config.UpstreamConfig, target string, dialTimeout time.Duration) (*UpstreamConn, error) {
	if up == nil {
		return nil, errors.New("nil upstream")
	}
	host := net.JoinHostPort(up.Address, fmt.Sprintf("%d", up.Port))
	u := url.URL{Scheme: "wss", Host: host, Path: up.Path}
	alpn := up.ALPN
	if len(alpn) == 0 {
		alpn = []string{"http/1.1"}
	}
	if dialTimeout <= 0 {
		dialTimeout = 8 * time.Second
	}
	dialer := websocket.Dialer{
		TLSClientConfig: &tls.Config{
			MinVersion:         tls.VersionTLS13,
			ServerName:         up.SNI,
			InsecureSkipVerify: up.Insecure,
			NextProtos:         alpn,
		},
		HandshakeTimeout: dialTimeout,
	}
	ws, _, err := dialer.Dial(u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("upstream dial: %w", err)
	}

	priv, pub, err := protocol.GenerateX25519Key()
	if err != nil {
		ws.Close()
		return nil, err
	}
	salt, err := protocol.RandomSalt(16)
	if err != nil {
		ws.Close()
		return nil, err
	}
	req := protocol.HandshakeRequest{
		Version:    protocol.Version,
		Username:   up.Username,
		Password:   "hash:" + up.PasswordHash,
		ConfigName: up.ConfigName,
		ClientPub:  protocol.EncodePubB64(pub),
		Salt:       protocol.EncodeSaltB64(salt),
		Timestamp:  time.Now().Unix(),
	}
	b, _ := json.Marshal(req)
	if err := ws.WriteMessage(websocket.TextMessage, b); err != nil {
		ws.Close()
		return nil, err
	}
	_, respMsg, err := ws.ReadMessage()
	if err != nil {
		ws.Close()
		return nil, err
	}
	var resp protocol.HandshakeResponse
	if err := json.Unmarshal(respMsg, &resp); err != nil {
		ws.Close()
		return nil, err
	}
	if !resp.OK {
		ws.Close()
		if resp.Error == "" {
			resp.Error = "upstream rejected"
		}
		return nil, errors.New(resp.Error)
	}
	peer, err := protocol.DecodePublicKey(resp.ServerPub)
	if err != nil {
		ws.Close()
		return nil, err
	}
	shared, err := protocol.DeriveShared(priv, peer)
	if err != nil {
		ws.Close()
		return nil, err
	}
	session, err := protocol.DeriveSessionCipher(shared, salt, up.Username+"|"+up.ConfigName)
	if err != nil {
		ws.Close()
		return nil, err
	}

	c := &UpstreamConn{ws: ws, session: session}
	if err := c.sendMsg(protocol.MsgConnect, []byte(target)); err != nil {
		ws.Close()
		return nil, err
	}

	_, frame, err := ws.ReadMessage()
	if err != nil {
		ws.Close()
		return nil, err
	}
	plain, err := session.Decrypt(frame)
	if err != nil {
		ws.Close()
		return nil, err
	}
	typ, payload, err := protocol.DecodeMessage(plain)
	if err != nil {
		ws.Close()
		return nil, err
	}
	if typ == protocol.MsgError {
		ws.Close()
		return nil, fmt.Errorf("upstream connect failed: %s", string(payload))
	}
	if typ != protocol.MsgConnectOK {
		ws.Close()
		return nil, fmt.Errorf("unexpected upstream response: %d", typ)
	}
	return c, nil
}

func (c *UpstreamConn) sendMsg(msgType byte, payload []byte) error {
	plain := protocol.EncodeMessage(msgType, payload)
	enc, err := c.session.Encrypt(plain)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.ws.SetWriteDeadline(time.Now().Add(15 * time.Second))
	return c.ws.WriteMessage(websocket.BinaryMessage, enc)
}

func (c *UpstreamConn) Read(p []byte) (int, error) {
	if len(c.rbuf) > 0 {
		n := copy(p, c.rbuf)
		c.rbuf = c.rbuf[n:]
		return n, nil
	}
	for {
		_, frame, err := c.ws.ReadMessage()
		if err != nil {
			return 0, err
		}
		plain, err := c.session.Decrypt(frame)
		if err != nil {
			return 0, err
		}
		typ, payload, err := protocol.DecodeMessage(plain)
		if err != nil {
			return 0, err
		}
		switch typ {
		case protocol.MsgData:
			if len(payload) == 0 {
				continue
			}
			n := copy(p, payload)
			if n < len(payload) {
				c.rbuf = append(c.rbuf, payload[n:]...)
			}
			return n, nil
		case protocol.MsgClose:
			return 0, net.ErrClosed
		case protocol.MsgError:
			return 0, fmt.Errorf("upstream: %s", string(payload))
		case protocol.MsgPing:
			continue
		default:
			return 0, fmt.Errorf("unknown upstream msg %d", typ)
		}
	}
}

func (c *UpstreamConn) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if err := c.sendMsg(protocol.MsgData, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *UpstreamConn) Close() error {
	c.cmu.Lock()
	defer c.cmu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	_ = c.sendMsg(protocol.MsgClose, nil)
	return c.ws.Close()
}

func (c *UpstreamConn) LocalAddr() net.Addr  { return c.ws.LocalAddr() }
func (c *UpstreamConn) RemoteAddr() net.Addr { return c.ws.RemoteAddr() }

func (c *UpstreamConn) SetDeadline(t time.Time) error {
	_ = c.ws.SetReadDeadline(t)
	return c.ws.SetWriteDeadline(t)
}
func (c *UpstreamConn) SetReadDeadline(t time.Time) error  { return c.ws.SetReadDeadline(t) }
func (c *UpstreamConn) SetWriteDeadline(t time.Time) error { return c.ws.SetWriteDeadline(t) }
