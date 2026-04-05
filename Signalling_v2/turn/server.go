// Package turn implements a TURN server using pion/turn for NAT traversal.
package turn

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/pion/turn/v5"
)

// Server wraps pion TURN server for use by the signaling backend.
type Server struct {
	server *turn.Server
}

// NewServer creates a TURN server that will listen on the given config.
// When secret is set, time-limited token auth is used (username format: expireTimestamp:clientId).
// When secret is empty, static users (username=password) are used. Returns (nil, nil) when disabled.
func NewServer(publicIP, port, users, realm, secret string, minPort, maxPort uint16) (*Server, error) {
	if publicIP == "" {
		return nil, nil
	}
	useTokenAuth := secret != ""
	if !useTokenAuth && users == "" {
		return nil, nil
	}

	relayIP := net.ParseIP(publicIP)
	if relayIP == nil {
		return nil, fmt.Errorf("TURN: invalid public IP: %s", publicIP)
	}

	udpListener, err := net.ListenPacket("udp4", net.JoinHostPort("0.0.0.0", port))
	if err != nil {
		return nil, fmt.Errorf("TURN: failed to listen on port %s: %w", port, err)
	}

	var authHandler func(ra *turn.RequestAttributes) (string, []byte, bool)
	if useTokenAuth {
		authHandler = func(ra *turn.RequestAttributes) (string, []byte, bool) {
			log.Printf("TURN auth attempt (token) user=%q", ra.Username)

			parts := strings.SplitN(ra.Username, ":", 2)
			if len(parts) != 2 {
				log.Printf("TURN auth failed (token): invalid username format user=%q", ra.Username)
				return "", nil, false
			}
			expireUnix, err := strconv.ParseInt(parts[0], 10, 64)
			if err != nil {
				log.Printf("TURN auth failed (token): invalid timestamp user=%q value=%q err=%v", ra.Username, parts[0], err)
				return "", nil, false
			}
			now := time.Now().Unix()
			if now > expireUnix {
				log.Printf("TURN auth failed (token): expired user=%q exp=%d now=%d", ra.Username, expireUnix, now)
				return "", nil, false
			}
			mac := hmac.New(sha1.New, []byte(secret))
			mac.Write([]byte(ra.Username))
			password := base64.StdEncoding.EncodeToString(mac.Sum(nil))
			key := turn.GenerateAuthKey(ra.Username, realm, password)
			log.Printf("TURN auth success (token) user=%q exp=%d", ra.Username, expireUnix)
			return ra.Username, key, true
		}
	} else {
		usersMap := map[string][]byte{}
		for _, userPass := range strings.Split(users, ",") {
			parts := strings.SplitN(strings.TrimSpace(userPass), "=", 2)
			if len(parts) != 2 {
				continue
			}
			usersMap[parts[0]] = turn.GenerateAuthKey(parts[0], realm, parts[1])
		}
		authHandler = func(ra *turn.RequestAttributes) (string, []byte, bool) {
			if key, ok := usersMap[ra.Username]; ok {
				log.Printf("TURN auth success (static) user=%q", ra.Username)
				return ra.Username, key, true
			}
			log.Printf("TURN auth failed (static): unknown user=%q", ra.Username)
			return "", nil, false
		}
	}

	srv, err := turn.NewServer(turn.ServerConfig{
		Realm:       realm,
		AuthHandler: authHandler,
		PacketConnConfigs: []turn.PacketConnConfig{
			{
				PacketConn: udpListener,
				RelayAddressGenerator: &turn.RelayAddressGeneratorPortRange{
					RelayAddress: relayIP,
					Address:      "0.0.0.0",
					MinPort:      minPort,
					MaxPort:      maxPort,
				},
			},
		},
	})
	if err != nil {
		udpListener.Close()
		return nil, fmt.Errorf("TURN: failed to create server: %w", err)
	}

	return &Server{server: srv}, nil
}

// Close shuts down the TURN server.
func (s *Server) Close() error {
	if s.server == nil {
		return nil
	}
	return s.server.Close()
}
