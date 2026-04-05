package stun

import (
	"log"
	"net"

	"github.com/pion/stun/v2"
)

// Server represents a STUN server
type Server struct {
	conn   *net.UDPConn
	closed chan struct{}
}

// NewServer creates a new STUN server
func NewServer() *Server {
	return &Server{
		closed: make(chan struct{}),
	}
}

// Start starts the STUN server on the specified address
func (s *Server) Start(address string) error {
	udpAddr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return err
	}

	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return err
	}

	s.conn = conn
	log.Printf("STUN server listening on %s", address)

	// Handle STUN requests
	go s.handleRequests()

	return nil
}

// handleRequests handles incoming STUN requests.
// Exits when the UDP connection is closed by Stop().
func (s *Server) handleRequests() {
	buffer := make([]byte, 1500)

	for {
		// ReadFromUDP blocks until a packet arrives or the conn is closed.
		// When Stop() closes the conn, this returns an error and we exit.
		n, addr, err := s.conn.ReadFromUDP(buffer)
		if err != nil {
			// Check if the server was intentionally stopped.
			select {
			case <-s.closed:
				return // clean shutdown
			default:
			}
			log.Printf("STUN UDP read error: %v", err)
			continue
		}

		// Check if it's a STUN message
		if !stun.IsMessage(buffer[:n]) {
			continue
		}

		// Parse STUN message
		message := stun.New()
		if err := stun.Decode(buffer[:n], message); err != nil {
			log.Printf("STUN decode error: %v", err)
			continue
		}

		// Only handle binding requests
		if message.Type != stun.BindingRequest {
			continue
		}

		s.handleBindingRequest(message, addr)
	}
}

// handleBindingRequest handles a STUN binding request and sends a response
func (s *Server) handleBindingRequest(request *stun.Message, clientAddr *net.UDPAddr) {
	// Build response message with XOR-MAPPED-ADDRESS
	response, err := stun.Build(
		stun.NewTransactionIDSetter(request.TransactionID),
		stun.BindingSuccess,
		stun.XORMappedAddress{
			IP:   clientAddr.IP,
			Port: clientAddr.Port,
		},
		stun.NewSoftware("signaling-stun-server"),
	)
	if err != nil {
		log.Printf("STUN build error: %v", err)
		return
	}

	// Send response
	if _, err := s.conn.WriteToUDP(response.Raw, clientAddr); err != nil {
		log.Printf("STUN write error: %v", err)
	}
}

// Stop stops the STUN server
func (s *Server) Stop() error {
	close(s.closed)
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}
