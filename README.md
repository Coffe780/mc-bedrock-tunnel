# MC Bedrock Tunnel (Omlet Arcade Clone)

A lightweight UDP tunneling proxy written in Go, designed to enable multiplayer in Minecraft Bedrock Edition over the internet without needing VPNs or root access. It uses local proxying and RakNet UDP broadcasts to simulate a LAN network, heavily inspired by the architecture of Omlet Arcade.

## Architecture
1. **Relay Server:** A central server that manages rooms (sessions) over TCP and relays raw UDP game traffic between players.
2. **Host Client:** Connects to the Relay Server, creates a room with an Auth Token, and forwards incoming traffic to the local Minecraft instance.
3. **Join Client:** Connects to the Relay Server using a Room Code, opens a local UDP proxy port, and broadcasts fake `RakNet Unconnected Pong` packets so the Minecraft game discovers it in the "Friends" LAN tab.

## Building
```bash
go build -o server cmd/server/main.go
go build -o client cmd/client/main.go
```

## Usage
**1. Start the Relay Server**
```bash
./server
```

**2. Start the Host (World Creator)**
```bash
./client -mode host
```
Copy the 6-digit room code generated in the console.

**3. Start the Client (Friend Joining)**
```bash
./client -mode join -code <ROOM_CODE>
```
Open Minecraft, go to the "Friends" tab, and you will see "Friend's World (Omlet Tunnel)". Join it to play!
