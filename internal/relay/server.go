package relay

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"log"
	"math/rand"
	"net"
	"strings"
	"sync"
)

type Session struct {
	ID            uint32
	RoomCode      string
	AuthToken     uint32
	HostTCP       net.Conn
	ClientTCP     net.Conn
	HostUDPAddr   *net.UDPAddr
	ClientUDPAddr *net.UDPAddr
	mu            sync.RWMutex
}

func (s *Session) setHostUDP(addr *net.UDPAddr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.HostUDPAddr = addr
}

func (s *Session) setClientUDP(addr *net.UDPAddr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ClientUDPAddr = addr
}

func (s *Session) getHostUDP() *net.UDPAddr {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.HostUDPAddr
}

func (s *Session) getClientUDP() *net.UDPAddr {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ClientUDPAddr
}

type Server struct {
	tcpPort  string
	udpPort  string
	sessions map[uint32]*Session
	rooms    map[string]uint32
	mu       sync.RWMutex
}

func NewServer(tcpPort, udpPort string) *Server {
	return &Server{
		tcpPort:  tcpPort,
		udpPort:  udpPort,
		sessions: make(map[uint32]*Session),
		rooms:    make(map[string]uint32),
	}
}

func (s *Server) Start() error {
	go s.startUDP()
	return s.startTCP()
}

func (s *Server) startTCP() error {
	l, err := net.Listen("tcp", s.tcpPort)
	if err != nil {
		return err
	}
	log.Printf("TCP Signaling server listening on %s", s.tcpPort)

	for {
		conn, err := l.Accept()
		if err != nil {
			log.Println("TCP accept error:", err)
			continue
		}
		go s.handleTCPConnection(conn)
	}
}

func (s *Server) removeSession(sessionID uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session, exists := s.sessions[sessionID]; exists {
		delete(s.rooms, session.RoomCode)
		delete(s.sessions, sessionID)
		log.Printf("Session %d (Room %s) cleaned up and removed.", sessionID, session.RoomCode)
	}
}

func (s *Server) handleTCPConnection(conn net.Conn) {
	reader := bufio.NewReader(conn)
	defer conn.Close()

	var currentSessionID uint32
	isHost := false

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			// Disconnect handling
			if isHost && currentSessionID != 0 {
				log.Printf("Host disconnected, cleaning up session %d", currentSessionID)
				s.removeSession(currentSessionID)
			}
			return
		}
		line = strings.TrimSpace(line)
		parts := strings.Split(line, " ")

		if len(parts) == 0 {
			continue
		}

		switch parts[0] {
		case "CREATE":
			s.mu.Lock()
			sessionID := rand.Uint32()
			var roomCode string
			for {
				roomCode = fmt.Sprintf("%06d", rand.Intn(1000000))
				if _, exists := s.rooms[roomCode]; !exists {
					break
				}
			}
			authToken := rand.Uint32()
			session := &Session{
				ID:        sessionID,
				RoomCode:  roomCode,
				AuthToken: authToken,
				HostTCP:   conn,
			}
			s.sessions[sessionID] = session
			s.rooms[roomCode] = sessionID
			s.mu.Unlock()

			currentSessionID = sessionID
			isHost = true

			fmt.Fprintf(conn, "ROOM:%s SESSION:%d TOKEN:%d\n", roomCode, sessionID, authToken)
			log.Printf("Created room %s with session %d", roomCode, sessionID)

		case "JOIN":
			if len(parts) < 2 {
				fmt.Fprintf(conn, "ERROR: Missing room code\n")
				continue
			}
			roomCode := parts[1]

			s.mu.Lock()
			sessionID, exists := s.rooms[roomCode]
			if !exists {
				s.mu.Unlock()
				fmt.Fprintf(conn, "ERROR: Room not found\n")
				continue
			}
			session := s.sessions[sessionID]
			session.ClientTCP = conn
			hostConn := session.HostTCP
			authToken := session.AuthToken
			s.mu.Unlock()

			fmt.Fprintf(conn, "SESSION:%d TOKEN:%d\n", sessionID, authToken)
			if hostConn != nil {
				fmt.Fprintf(hostConn, "CLIENT_JOINED\n")
			}
			log.Printf("Client joined room %s", roomCode)
		}
	}
}

func (s *Server) startUDP() {
	addr, err := net.ResolveUDPAddr("udp", s.udpPort)
	if err != nil {
		log.Fatal(err)
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("UDP Relay server listening on %s", s.udpPort)

	buf := make([]byte, 65507)
	for {
		n, clientAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			log.Println("UDP read error:", err)
			continue
		}
		// Expect: [SessionID (4)][AuthToken (4)][Flag (1)][Payload...]
		if n < 9 {
			continue
		}

		sessionID := binary.BigEndian.Uint32(buf[0:4])
		authToken := binary.BigEndian.Uint32(buf[4:8])
		flag := buf[8]

		s.mu.RLock()
		session, exists := s.sessions[sessionID]
		s.mu.RUnlock()

		if !exists || session.AuthToken != authToken {
			continue // Drop invalid or spoofed packet
		}

		switch flag {
		case 0x00: // Host registering UDP
			session.setHostUDP(clientAddr)
		case 0x01: // Client registering UDP
			session.setClientUDP(clientAddr)
		case 0x02: // Data from Host -> Client
			clientUDP := session.getClientUDP()
			if clientUDP != nil {
				conn.WriteToUDP(buf[9:n], clientUDP)
			}
		case 0x03: // Data from Client -> Host
			hostUDP := session.getHostUDP()
			if hostUDP != nil {
				conn.WriteToUDP(buf[9:n], hostUDP)
			}
		}
	}
}
