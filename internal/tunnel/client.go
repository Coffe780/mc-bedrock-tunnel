package tunnel

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"log"
	"math/rand"
	"net"
	"strings"
	"sync"
	"time"

	"omlet-clone/internal/raknet"
)

func StartClient(relayTCPAddr, relayUDPAddr, roomCode string) error {
	// Connect to TCP signaling
	tcpConn, err := net.Dial("tcp", relayTCPAddr)
	if err != nil {
		return fmt.Errorf("failed to connect to relay TCP: %w", err)
	}
	defer tcpConn.Close()

	fmt.Fprintf(tcpConn, "JOIN %s\n", roomCode)

	reader := bufio.NewReader(tcpConn)
	line, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed to read from relay: %w", err)
	}
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "ERROR") {
		return fmt.Errorf("relay error: %s", line)
	}
	
	// Expected: SESSION:<id> TOKEN:<token>
	var sessionID, authToken uint32
	fmt.Sscanf(line, "SESSION:%d TOKEN:%d", &sessionID, &authToken)

	log.Printf("Successfully joined room! Session ID: %d", sessionID)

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

	// Register with relay UDP (Flag 0x01)
	regMsg := make([]byte, 9)
	binary.BigEndian.PutUint32(regMsg[0:4], sessionID)
	binary.BigEndian.PutUint32(regMsg[4:8], authToken)
	regMsg[8] = 0x01
	relayUDPConn.Write(regMsg)
	
	// Keepalive
	go func() {
		for {
			time.Sleep(5 * time.Second)
			relayUDPConn.Write(regMsg)
		}
	}()

	// Open local proxy port
	proxyAddr, err := net.ResolveUDPAddr("udp", "0.0.0.0:19133")
	if err != nil {
		return err
	}
	proxyConn, err := net.ListenUDP("udp", proxyAddr)
	if err != nil {
		return err
	}
	defer proxyConn.Close()

	log.Println("==================================================")
	log.Println("✅ CLIENT TUNNEL OPEN!")
	log.Println("🎮 Open Minecraft, go to 'Friends' tab.")
	log.Println("🎮 You should see 'Friend's World (Omlet Tunnel)' in LAN games.")
	log.Println("==================================================")

	serverGUID := rand.Uint64() // Generate once for stability

	// Broadcast PONG packets to LAN
	go func() {
		bcastAddr, _ := net.ResolveUDPAddr("udp", "255.255.255.255:19132")
		bcastConn, err := net.DialUDP("udp", nil, bcastAddr)
		if err == nil {
			defer bcastConn.Close()
		}

		localAddr, _ := net.ResolveUDPAddr("udp", "127.0.0.1:19132")
		localConn, _ := net.DialUDP("udp", nil, localAddr)
		if localConn != nil {
			defer localConn.Close()
		}

		serverStr := raknet.GenerateDefaultServerString("Friend's World (Omlet Tunnel)", 1, 10)
		
		for {
			pong := raknet.GenerateUnconnectedPong(0, serverGUID, serverStr)
			
			if bcastConn != nil {
				bcastConn.Write(pong)
			}
			if localConn != nil {
				localConn.Write(pong)
			}
			
			time.Sleep(2 * time.Second)
		}
	}()

	var latestMCAddr *net.UDPAddr
	var mcAddrMutex sync.RWMutex // Protect latestMCAddr

	// Read from proxy (Minecraft), send to Relay
	go func() {
		readBuf := make([]byte, 65535)
		writeBuf := make([]byte, 65535)
		binary.BigEndian.PutUint32(writeBuf[0:4], sessionID)
		binary.BigEndian.PutUint32(writeBuf[4:8], authToken)
		writeBuf[8] = 0x03 // Flag 0x03: Data from Client to Host

		for {
			n, addr, err := proxyConn.ReadFromUDP(readBuf)
			if err != nil {
				log.Println("Proxy read error:", err)
				return
			}
			
			mcAddrMutex.Lock()
			latestMCAddr = addr
			mcAddrMutex.Unlock()

			if raknet.IsUnconnectedPing(readBuf[:n]) {
				pingTime := raknet.GetPingTime(readBuf[:n])
				serverStr := raknet.GenerateDefaultServerString("Friend's World (Omlet Tunnel)", 1, 10)
				pong := raknet.GenerateUnconnectedPong(pingTime, serverGUID, serverStr)
				proxyConn.WriteToUDP(pong, addr)
				continue
			}

			// Forward RakNet traffic to Relay
			copy(writeBuf[9:], readBuf[:n])
			relayUDPConn.Write(writeBuf[:9+n])
		}
	}()

	// Read from Relay, send to proxy (Minecraft)
	relayReadBuf := make([]byte, 65535)
	for {
		n, _, err := relayUDPConn.ReadFromUDP(relayReadBuf)
		if err != nil {
			log.Println("Relay UDP read error:", err)
			return err
		}
		
		mcAddrMutex.RLock()
		target := latestMCAddr
		mcAddrMutex.RUnlock()

		if target != nil {
			proxyConn.WriteToUDP(relayReadBuf[:n], target)
		}
	}
}
