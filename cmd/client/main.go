package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"golang.org/x/crypto/ssh"
)

type Server struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     string `json:"port"`
	Username string `json:"username"`
	Key      string `json:"key,omitempty"` // Optional
}

type ServerList struct {
	Count   int      `json:"servers"`
	Servers []Server `json:"data"`
}

func getServerListFromBastion(bastionAddr, username, password string) (ServerList, error) {
	config := &ssh.ClientConfig{
		User: username,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	bastionClient, err := ssh.Dial("tcp", bastionAddr, config)
	if err != nil {
		return ServerList{}, fmt.Errorf("failed to establish SSH connection: %w", err)
	}
	defer bastionClient.Close()

	session, err := bastionClient.NewSession()
	if err != nil {
		return ServerList{}, fmt.Errorf("failed to create session: %w", err)
	}
	defer session.Close()

	output, err := session.Output("list")
	if err != nil {
		errStr := err.Error()
		if errStr != "EOF" && errStr != "exit status 0" {
			return ServerList{}, fmt.Errorf("failed to get server list: %w", err)
		}
	}

	var serverList ServerList
	if len(output) == 0 {
		return ServerList{}, fmt.Errorf("no data received from server")
	}

	if err := json.Unmarshal(output, &serverList); err != nil {
		return ServerList{}, fmt.Errorf("failed to parse server list: %w", err)
	}

	if len(serverList.Servers) == 0 {
		return ServerList{}, fmt.Errorf("server returned empty list")
	}

	return serverList, nil
}

func showServerListTUI(servers ServerList) *Server {
	app := tview.NewApplication()
	list := tview.NewList()

	for i, server := range servers.Servers {
		list.AddItem(server.Name, fmt.Sprintf("%s@%s:%s", server.Username, server.Host, server.Port), 0, nil)
		if i == 0 {
			list.SetCurrentItem(0)
		}
	}

	var selectedServer *Server
	list.SetSelectedFunc(func(index int, text, _ string, _ rune) {
		selectedServer = &servers.Servers[index]
		app.Stop()
	})

	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEsc, tcell.KeyCtrlC:
			app.Stop()
			return nil
		}
		return event
	})

	if err := app.SetRoot(list, true).SetFocus(list).Run(); err != nil {
		log.Printf("Failed to run TUI: %v", err)
		return nil
	}

	return selectedServer
}

func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: client <bastion-addr> <username> [password]")
		os.Exit(1)
	}

	bastionAddr := os.Args[1]
	username := os.Args[2]
	password := ""
	if len(os.Args) > 3 {
		password = os.Args[3]
	}

	// Main loop
	for {
		serverList, err := getServerListFromBastion(bastionAddr, username, password)
		if err != nil {
			log.Fatalf("Failed to get server list: %v", err)
		}

		selectedServer := showServerListTUI(serverList)
		if selectedServer == nil {
			// User cancelled
			break
		}

		// Small delay to ensure terminal is fully restored
		time.Sleep(100 * time.Millisecond)

		connectToServer(*selectedServer)

		time.Sleep(200 * time.Millisecond)
	}
}

func connectToServer(server Server) {
	args := []string{
		fmt.Sprintf("%s@%s", server.Username, server.Host),
		"-p", server.Port,
		"-o", "StrictHostKeyChecking=no",
	}

	if server.Key != "" {
		args = append(args, "-i", server.Key)
	}

	cmd := exec.Command("ssh", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// this will take over the terminal
	// Don't exit on error, show TUI again
	cmd.Run()
}
