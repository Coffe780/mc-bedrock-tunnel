package tunnel

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"strings"
	"time"
)

func StartHost(relayTCPAddr, relayUDPAddr string) error {
	// Connect to TCP signaling
	tcpConn, err := net.Dial("tcp", relayTCPAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to relay TCP: %w", err)
	}
	defer tcpConn.Close()

	fmt.Fprintf(tcpConn, "CREATE\n")

	reader := bufio.NewReader(tcpConn)
	line, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed to read from relay: %w", err)
	}
	line = strings.TrimSpace(line)
	// Expected: ROOM:123456 SESSION:1001 TOKEN:9999
	parts := strings.Split(line, " ")
	if len(parts) < 3 {
		return fmt.Errorf("invalid response from relay: %s", line)
	}
	
	roomCode := strings.Split(parts[0], ":")[1]
	
	var sessionID, authToken uint32
	fmt.Sscanf(parts[1], "SESSION:%d", &sessionID)
	fmt.Sscanf(parts[2], "TOKEN:%d", &authToken)

	log.Printf("==================================================")
	log.Printf("🚀 HOST READY!")
	log.Printf("🎮 Share this Room Code with your friend: %s", roomCode)
	log.Printf("==================================================")
	log.Printf("Waiting for client to join...")

	// Connect to Relay UDP
	rUDPAddr, err := net.ResolveUDPAddr("udp", relayUDPAddr)
	if err != nil {
		return err
	}
	relayUDPConn, err := net.DialUDP("udp", nil, rUDPAddr)
	if err != nil {
		return err
	}
	defer relayUDPConn.Close()

	// Register with relay UDP (Flag 0x00)
	// [SessionID (4)][AuthToken (4)][Flag (1)]
	regMsg := make([]byte, 9)
	binary.BigEndian.PutUint32(regMsg[0:4], sessionID)
	binary.BigEndian.PutUint32(regMsg[4:8], authToken)
	regMsg[8] = 0x00
	relayUDPConn.Write(regMsg)
	
	// Keepalive to keep NAT open
	go func() {
		for {
			time.Sleep(5 * time.Second)
			relayUDPConn.Write(regMsg)
		}
	}()

	// Local Minecraft connection
	mcAddr, err := net.ResolveUDPAddr("udp", "127.0.0.1:19132")
	if err != nil {
		return err
	}
	mcConn, err := net.DialUDP("udp", nil, mcAddr)
	if err != nil {
		return err
	}
	defer mcConn.Close()

	log.Println("Tunnel to local Minecraft port 19132 opened.")

	// Goroutine: Read from Relay UDP, write to Local MC
	go func() {
		buf := make([]byte, 65535)
		for {
			n, _, err := relayUDPConn.ReadFromUDP(buf)
			if err != nil {
				log.Println("Relay UDP read error:", err)
				return
			}
			mcConn.Write(buf[:n])
		}
	}()

	// Read from Local MC, write to Relay UDP (wrapped)
	// Buffer reuse to avoid memory leaks/GC pressure
	readBuf := make([]byte, 65535)
	writeBuf := make([]byte, 65535)
	binary.BigEndian.PutUint32(writeBuf[0:4], sessionID)
	binary.BigEndian.PutUint32(writeBuf[4:8], authToken)
	writeBuf[8] = 0x02 // Flag 0x02: Data from Host to Client

	for {
		n, _, err := mcConn.ReadFromUDP(readBuf)
		if err != nil {
			// Do not crash the tunnel just because MC isn't running yet
			continue
		}
		
		copy(writeBuf[9:], readBuf[:n])
		relayUDPConn.Write(writeBuf[:9+n])
	}
}
