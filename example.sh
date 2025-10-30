#!/bin/bash


echo "Setting up SSH Bastion Example..."

mkdir -p servers

cat > servers/web1.ini << 'EOF'
host = 192.168.1.100
port = 22
username = deploy
key = /home/user/.ssh/id_rsa
EOF

cat > servers/web2.ini << 'EOF'
host = 192.168.1.101
port = 22
username = deploy
key = /home/user/.ssh/id_rsa
EOF

cat > servers/db1.ini << 'EOF'
host = 192.168.1.50
port = 22
username = admin
key = /home/user/.ssh/db_key
EOF

echo "Server definitions created in servers/"
echo "Edit these files with your actual server information"
echo ""
echo "Next steps:"
echo "1. Edit bastion.conf with your users and groups"
echo "2. Edit servers/*.ini with your server details"
echo "3. Run: make build && make run-server"
echo "4. Connect: ./bin/bastion-client localhost:2222 user1 password123"

