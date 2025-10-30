package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/go-ini/ini"
)

type Config struct {
	Users   map[string]*User
	Groups  map[string]*Group
	Servers map[string]*Server
}

type User struct {
	Password string
	Groups   []string
}

type Group struct {
	Servers []string
}

type Server struct {
	Host     string
	Port     string
	Username string
	KeyPath  string
}

func LoadConfig(confPath string) (*Config, error) {
	config := &Config{
		Users:   make(map[string]*User),
		Groups:  make(map[string]*Group),
		Servers: make(map[string]*Server),
	}

	cfg, err := ini.Load(confPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load config file: %w", err)
	}

	// Load users
	for _, section := range cfg.Sections() {
		if strings.HasPrefix(section.Name(), "user:") {
			userName := strings.TrimPrefix(section.Name(), "user:")
			password := section.Key("password").String()
			groupsStr := section.Key("groups").String()

			groups := make([]string, 0)
			if groupsStr != "" {
				groups = strings.Split(groupsStr, ",")
				for i := range groups {
					groups[i] = strings.TrimSpace(groups[i])
				}
			}

			config.Users[userName] = &User{
				Password: password,
				Groups:   groups,
			}
		}
	}

	// Load groups
	for _, section := range cfg.Sections() {
		if strings.HasPrefix(section.Name(), "group:") {
			groupName := strings.TrimPrefix(section.Name(), "group:")
			serversStr := section.Key("servers").String()

			servers := make([]string, 0)
			if serversStr != "" {
				servers = strings.Split(serversStr, ",")
				for i := range servers {
					servers[i] = strings.TrimSpace(servers[i])
				}
			}

			config.Groups[groupName] = &Group{
				Servers: servers,
			}
		}
	}

	// Load servers
	serversDir := "servers"
	if _, err := os.Stat(serversDir); err == nil {
		files, err := os.ReadDir(serversDir)
		if err == nil {
			for _, file := range files {
				if strings.HasSuffix(file.Name(), ".ini") {
					serverName := strings.TrimSuffix(file.Name(), ".ini")
					serverPath := filepath.Join(serversDir, file.Name())

					serverCfg, err := ini.Load(serverPath)
					if err != nil {
						continue
					}

					host := serverCfg.Section("").Key("host").String()
					port := serverCfg.Section("").Key("port").String()
					if port == "" {
						port = "22"
					}
					username := serverCfg.Section("").Key("username").String()
					keyPath := serverCfg.Section("").Key("key").String()

					config.Servers[serverName] = &Server{
						Host:     host,
						Port:     port,
						Username: username,
						KeyPath:  keyPath,
					}
				}
			}
		}
	}

	return config, nil
}

type AuthHandler struct {
	config *Config
}

func NewAuthHandler(config *Config) *AuthHandler {
	return &AuthHandler{config: config}
}

func (a *AuthHandler) Authenticate(username, password string) error {
	user, ok := a.config.Users[username]
	if !ok {
		return fmt.Errorf("user not found")
	}

	// test only
	if user.Password != password {
		return fmt.Errorf("invalid password")
	}

	return nil
}

func (a *AuthHandler) GetUserServers(username string) []string {
	user, ok := a.config.Users[username]
	if !ok {
		return []string{}
	}

	serverSet := make(map[string]bool)
	for _, groupName := range user.Groups {
		group, ok := a.config.Groups[groupName]
		if !ok {
			continue
		}
		for _, serverName := range group.Servers {
			serverSet[serverName] = true
		}
	}

	servers := make([]string, 0, len(serverSet))
	for server := range serverSet {
		servers = append(servers, server)
	}

	return servers
}

func (s *Server) GetSSHConfig() (*ssh.ClientConfig, error) {
	config := &ssh.ClientConfig{
		User: s.Username,
		Auth: []ssh.AuthMethod{},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // test only
	}

	if s.KeyPath != "" {
		keyBytes, err := os.ReadFile(s.KeyPath)
		if err != nil {
			return nil, err
		}

		signer, err := ssh.ParsePrivateKey(keyBytes)
		if err != nil {
			return nil, err
		}

		config.Auth = append(config.Auth, ssh.PublicKeys(signer))
	} else {
		agent, err := sshAgent()
		if err == nil {
			config.Auth = append(config.Auth, agent)
		}
	}

	return config, nil
}

