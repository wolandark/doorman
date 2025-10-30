#!/bin/bash

ssh-keygen -t rsa -b 4096 -f host_key -N "" -C "bastion-host-key"

echo "Host key generated: host_key"
echo "Don't forget to keep host_key.priv for the bastion server"

