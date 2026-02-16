# TTS Build Server - Deployment Guide

## Prerequisites (Ubuntu Server)

```bash
# Install Go (if not already installed)
wget https://go.dev/dl/go1.23.6.linux-amd64.tar.gz
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf go1.23.6.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin' >> ~/.bashrc
source ~/.bashrc
go version

# Install Git (if not already installed)
sudo apt update && sudo apt install -y git
```

## Step 1: Clone the Repository

```bash
sudo mkdir -p /opt/buildserver
sudo chown $USER:$USER /opt/buildserver
git clone https://github.com/krisk248/buildserver.git /opt/buildserver/src
cd /opt/buildserver/src
```

## Step 2: Build the Binary

```bash
cd /opt/buildserver/src
go build -o /usr/local/bin/buildserver ./cmd/buildserver
buildserver version
```

## Step 3: Create Directory Structure

```bash
sudo mkdir -p /etc/buildserver
sudo mkdir -p /var/lib/buildserver
sudo mkdir -p /var/log/buildserver
sudo mkdir -p /etc/buildserver/projects
```

## Step 4: Copy Configuration

```bash
# Copy and edit the server config
sudo cp /opt/buildserver/src/configs/config.example.toml /etc/buildserver/config.toml
sudo nano /etc/buildserver/config.toml
```

Edit the config to match your environment:

```toml
[server]
host = "0.0.0.0"
port = 8080
data_dir = "/var/lib/buildserver"
log_level = "info"
max_parallel_builds = 2
build_timeout = "30m"

[paths]
source_root = "/tts/ttsbuild"
output_root = "/tts/outputttsbuild"
projects_dir = "/etc/buildserver/projects"
log_dir = "/var/log/buildserver"

[git]
default_pull = true
fetch_before_build = true

[auth]
enabled = false
api_key = ""

[rollback]
keep_last = 5

[update]
source_dir = "/opt/buildserver/src"
binary_path = "/usr/local/bin/buildserver"
service_name = "buildserver"
```

## Step 5: Add Project Configurations

Copy the demo template and edit for your projects:

```bash
sudo cp /opt/buildserver/src/configs/project.example.toml /etc/buildserver/projects/my-project.toml
sudo nano /etc/buildserver/projects/my-project.toml
```

Each project file follows this format:

```toml
[project]
name = "my-project"
description = "My application"
tags = ["production"]

[[components]]
name = "frontend"
type = "angular"
source_dir = "/tts/ttsbuild/MyProject/frontend"
output_dir = "/tts/outputttsbuild/MyProject/frontend"
branch = "master"
auto_pull = true
npm_install = true
context = "/MyApp/"
dist_folder = "my-app"
clear_before_deploy = true

[[components]]
name = "backend"
type = "maven"
source_dir = "/tts/ttsbuild/MyProject/backend"
output_dir = "/tts/outputttsbuild/MyProject/backend"
branch = "master"
auto_pull = true
java_version = "17.0.10-tem"
skip_tests = true
clear_before_deploy = true
```

## Step 6: Validate Configuration

```bash
buildserver validate -c /etc/buildserver/config.toml
```

You should see all projects listed as valid.

## Step 7: Install systemd Service

```bash
sudo cp /opt/buildserver/src/scripts/buildserver.service /etc/systemd/system/buildserver.service
```

Verify the service file contents:

```ini
[Unit]
Description=TTS Build Server
After=network.target

[Service]
Type=simple
User=root
ExecStart=/usr/local/bin/buildserver serve -c /etc/buildserver/config.toml
Restart=on-failure
RestartSec=5
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

If the user needs to be different from root, edit the service file:

```bash
sudo nano /etc/systemd/system/buildserver.service
# Change User=root to your user if needed
```

## Step 8: Start the Service

```bash
sudo systemctl daemon-reload
sudo systemctl enable buildserver
sudo systemctl start buildserver
sudo systemctl status buildserver
```

## Step 9: Verify

```bash
# Check service is running
curl http://localhost:8080/api/health

# Open in browser
echo "Open http://$(hostname -I | awk '{print $1}'):8080 in your browser"
```

## Step 10: Firewall (if needed)

```bash
# Allow port 8080 through firewall
sudo ufw allow 8080/tcp
```

---

## Updating the Build Server

After pushing new code to GitHub:

```bash
buildserver update -c /etc/buildserver/config.toml
```

This will: git pull, rebuild the binary, and restart the service.

To check if updates are available without applying:

```bash
buildserver update --check -c /etc/buildserver/config.toml
```

---

## Quick Copy Commands (from laptop to server)

If you want to manually copy the binary instead of building on the server:

```bash
# On your laptop - cross-compile for Linux AMD64
GOOS=linux GOARCH=amd64 go build -o buildserver-linux ./cmd/buildserver

# Copy to server
scp buildserver-linux user@your-server:/usr/local/bin/buildserver

# On the server - restart
sudo systemctl restart buildserver
```

---

## Troubleshooting

```bash
# Check service logs
sudo journalctl -u buildserver -f

# Check if port is in use
sudo lsof -i :8080

# Test config
buildserver validate -c /etc/buildserver/config.toml

# Run manually for debugging
buildserver serve -c /etc/buildserver/config.toml
```

---

## Directory Layout (after deployment)

```
/usr/local/bin/buildserver          # Binary
/etc/buildserver/config.toml        # Server configuration
/etc/buildserver/projects/          # Project TOML files
/var/lib/buildserver/               # SQLite database
/var/log/buildserver/               # Build logs
/opt/buildserver/src/               # Git source (for updates)
```
