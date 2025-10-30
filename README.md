## Usage
### Start the Bastion Server

```bash
make run-server
# or
./bin/bastion-server
```

### Connect from Client

```bash
./bin/bastion-client localhost:2222 username [password]
```

You'll see a TUI with available servers. Use arrow keys to navigate and Enter to connect.

## Example Configuration

Based on your requirements:

### Users and Groups

**Group A** (user1, user2):
- srv1.ini
- srv2.ini

**Group B** (user1, user3):
- srv1.ini
- srv34.ini

So user1 has access to all three servers (srv1, srv2, srv34), user2 has access to srv1 and srv2, and user3 has access to srv1 and srv34.

## Project Structure

```
.
├── cmd/
│   ├── server/
│   │   └── main.go       # Bastion server
│   └── client/
│       └── main.go       # TUI client
├── servers/
│   ├── srv1.ini          # Server definitions
│   ├── srv2.ini
│   └── srv34.ini
├── config.go             # Configuration parsing
├── auth.go               # Authentication handler
├── bastion.conf          # Main configuration
├── Makefile              # Build automation
└── go.mod                # Dependencies
```

## Development

```bash
# Run with custom port
./bin/bastion-server :2223

# Clean build artifacts
make clean
```

## TODO

- [ ] Implement proper password hashing
- [ ] Add PAM integration
- [ ] Host key verification
- [ ] Better TUI with server details
- [ ] Config file reloading
- [ ] Logging and audit trail
- [ ] Support for SSH agent forwarding
- [ ] Connection pooling and management

