package raknet

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

var Magic = []byte{0x00, 0xff, 0xff, 0x00, 0xfe, 0xfe, 0xfe, 0xfe, 0xfd, 0xfd, 0xfd, 0xfd, 0x12, 0x34, 0x56, 0x78}

// IsUnconnectedPing checks if a packet is a RakNet Unconnected Ping
func IsUnconnectedPing(data []byte) bool {
	if len(data) < 25 { // 1 (ID) + 8 (Time) + 16 (Magic)
		return false
	}
	// ID 0x01 or 0x02 is Unconnected Ping
	if data[0] != 0x01 && data[0] != 0x02 {
		return false
	}
	// Check magic
	return bytes.Equal(data[9:25], Magic)
}

// GetPingTime extracts the timestamp from a ping packet
func GetPingTime(data []byte) uint64 {
	if len(data) < 9 {
		return 0
	}
	return binary.BigEndian.Uint64(data[1:9])
}

// GenerateUnconnectedPong creates a pong packet to respond to Minecraft LAN discovery
// Optimized to minimize allocations.
func GenerateUnconnectedPong(pingTime uint64, serverGUID uint64, serverIdString string) []byte {
	strBytes := []byte(serverIdString)
	strLen := len(strBytes)
	
	// Total length: 1 (ID) + 8 (Time) + 8 (GUID) + 16 (Magic) + 2 (StrLen) + StrLen
	totalLen := 35 + strLen
	pong := make([]byte, totalLen)
	
	// ID (0x1c)
	pong[0] = 0x1c
	
	// Time
	binary.BigEndian.PutUint64(pong[1:9], pingTime)
	
	// Server GUID
	binary.BigEndian.PutUint64(pong[9:17], serverGUID)
	
	// Magic
	copy(pong[17:33], Magic)
	
	// String length (uint16)
	binary.BigEndian.PutUint16(pong[33:35], uint16(strLen))
	
	// String
	copy(pong[35:], strBytes)

	return pong
}

// GenerateDefaultServerString creates a standard MCPE server string
func GenerateDefaultServerString(serverName string, currentPlayers int, maxPlayers int) string {
	// Format: MCPE;Server Name;Protocol Version;Game Version;Current Players;Max Players;Server UID;SubName;Game Mode
	// We use protocol 589 (approx 1.20.0), game version 1.20.0.
	return fmt.Sprintf("MCPE;%s;589;1.20.0;%d;%d;1337;OmletClone;Survival;1;19132;19133;", serverName, currentPlayers, maxPlayers)
}
