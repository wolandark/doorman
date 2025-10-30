package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	DefaultBindAddr = ":2222"
)

func main() {
	bindAddr := DefaultBindAddr
	if len(os.Args) > 1 {
		bindAddr = os.Args[1]
	}

	config, err := LoadConfig("bastion.conf")
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	sshConfig := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			user := c.User()
			authHandler := NewAuthHandler(config)

			if err := authHandler.Authenticate(user, string(pass)); err != nil {
				return nil, fmt.Errorf("authentication failed: %w", err)
			}

			// Note: servers are retrieved later when needed

			perm := &ssh.Permissions{
				Extensions: map[string]string{
					"user": user,
				},
			}
			return perm, nil
		},
		ServerVersion: "SSH-2.0-bastion",
	}

	// Load host key
	hostKey, err := os.ReadFile("host_key")
	if err != nil {
		log.Fatalf("Failed to load host key: %v", err)
	}
	privateKey, err := ssh.ParsePrivateKey(hostKey)
	if err != nil {
		log.Fatalf("Failed to parse host key: %v", err)
	}
	sshConfig.AddHostKey(privateKey)

	listener, err := net.Listen("tcp", bindAddr)
	if err != nil {
		log.Fatalf("Failed to listen on %s: %v", bindAddr, err)
	}
	log.Printf("Bastion server listening on %s", bindAddr)

	// Handle shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var wg sync.WaitGroup
	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
		<-sigChan
		log.Println("Shutting down...")
		cancel()
		listener.Close()
	}()

	// Accept connections
	for {
		conn, err := listener.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				log.Printf("Failed to accept connection: %v", err)
				continue
			}
		}

		wg.Add(1)
		go func(conn net.Conn) {
			defer wg.Done()
			handleConnection(ctx, conn, sshConfig, config)
		}(conn)
	}
}

func handleConnection(ctx context.Context, conn net.Conn, config *ssh.ServerConfig, bastionConfig *Config) {
	defer conn.Close()

	// deadline
	conn.SetDeadline(time.Now().Add(30 * time.Second))

	// SSH handshake
	sshConn, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer sshConn.Close()

	// out-of-band requests
	go ssh.DiscardRequests(reqs)

	perm := sshConn.Permissions
	user := perm.Extensions["user"]
	authHandler := NewAuthHandler(bastionConfig)
	servers := authHandler.GetUserServers(user)

	for {
		select {
		case <-ctx.Done():
			return
		case newChannel := <-chans:
			if newChannel == nil {
				return
			}

			channelType := newChannel.ChannelType()
			if channelType == "session" {
				channel, requests, err := newChannel.Accept()
				if err != nil {
					continue
				}

				handleSession(ctx, channel, requests, servers, bastionConfig)
				return
			} else {
				newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
			}

		case <-time.After(30 * time.Second):
			return
		}
	}
}

func handleSession(ctx context.Context, channel ssh.Channel, requests <-chan *ssh.Request, servers []string, config *Config) {
	defer channel.Close()

	log.Printf("DEBUG: handleSession started with %d servers for user", len(servers))

	go func() {
		data := make([]byte, 1024)
		for {
			n, err := channel.Read(data)
			if err != nil {
				return
			}
			_ = n // discard any input
		}
	}()

	log.Printf("DEBUG: Starting request handler, waiting for requests...")
	reqCount := 0
	sentServerList := false

	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()

	for {
		select {
		case req, ok := <-requests:
			if !ok {
				log.Printf("DEBUG: Requests channel closed")
				if !sentServerList {
					log.Printf("DEBUG: Channel closed without exec request, sending server list anyway")
					sendServerList(channel, servers, config)
					channel.CloseWrite()
				}
				return
			}
			timeout.Reset(5 * time.Second)
			reqCount++
			if req == nil {
				log.Printf("DEBUG: Received nil request")
				continue
			}
			log.Printf("DEBUG: Received request #%d, type: %s, wantReply: %v", reqCount, req.Type, req.WantReply)
			switch req.Type {
			case "exec":
				req.Reply(true, nil)
				log.Printf("DEBUG: Exec request received, sending server list")
				if !sentServerList {
					sendServerList(channel, servers, config)
					sentServerList = true
				}
				exitStatus := struct {
					Status uint32
				}{uint32(0)}
				channel.SendRequest("exit-status", false, ssh.Marshal(&exitStatus))
				channel.CloseWrite()
				return
			case "shell", "pty-req":
				if !sentServerList {
					sendServerList(channel, servers, config)
					sentServerList = true
					channel.CloseWrite()
				}
				req.Reply(true, nil)
			case "subsystem":
				req.Reply(false, nil)
			default:
				log.Printf("DEBUG: Unknown request type: %s", req.Type)
				req.Reply(false, nil)
			}
		case <-timeout.C:
			log.Printf("DEBUG: Request handler timeout - no requests received, sending server list anyway")
			if !sentServerList {
				sendServerList(channel, servers, config)
				channel.CloseWrite()
			}
			return
		case <-ctx.Done():
			log.Printf("DEBUG: Request handler cancelled")
			return
		}
	}
}

func sendServerList(channel ssh.Channel, servers []string, config *Config) {
	result := make([]map[string]string, 0, len(servers))
	log.Printf("DEBUG: sendServerList called with %d server names: %v", len(servers), servers)
	log.Printf("DEBUG: Available servers in config: %v", getServerNames(config.Servers))

	for _, serverName := range servers {
		serverInfo, ok := config.Servers[serverName]
		if !ok {
			log.Printf("DEBUG: Server '%s' not found in config", serverName)
			continue
		}

		serverMap := map[string]string{
			"name":     serverName,
			"host":     serverInfo.Host,
			"port":     serverInfo.Port,
			"username": serverInfo.Username,
		}
		if serverInfo.KeyPath != "" {
			serverMap["key"] = serverInfo.KeyPath
		}
		result = append(result, serverMap)
	}

	log.Printf("DEBUG: Sending %d servers in result", len(result))
	jsonData, err := json.Marshal(map[string]interface{}{
		"servers": len(result),
		"data":    result,
	})
	if err != nil {
		log.Printf("Failed to marshal server list: %v", err)
		return
	}

	log.Printf("DEBUG: JSON data length: %d bytes, attempting to write to channel", len(jsonData))
	n, err := channel.Write(jsonData)
	if err != nil {
		log.Printf("ERROR: Failed to write server list: wrote %d/%d bytes, err=%v (channel might be closed)", n, len(jsonData), err)
		return
	}
	if n != len(jsonData) {
		log.Printf("WARNING: Partial write: wrote %d/%d bytes", n, len(jsonData))
		return
	}
	log.Printf("DEBUG: Successfully wrote %d bytes to channel", n)
}

func getServerNames(servers map[string]*Server) []string {
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	return names
}
