#!/bin/bash
set -e

echo "Installing TTS Build Server..."

# Check if running as root
if [ "$EUID" -ne 0 ]; then
    echo "Please run as root or with sudo"
    exit 1
fi

# Build the binary
echo "Building buildserver binary..."
make build

# Install binary
echo "Installing binary to /usr/local/bin..."
cp bin/buildserver /usr/local/bin/
chmod +x /usr/local/bin/buildserver

# Create directories
echo "Creating directories..."
mkdir -p /etc/buildserver/projects
mkdir -p /var/lib/buildserver
mkdir -p /var/log/buildserver/builds

# Install config if not exists
if [ ! -f /etc/buildserver/config.toml ]; then
    echo "Installing default config..."
    cp configs/config.example.toml /etc/buildserver/config.toml
    echo "Please edit /etc/buildserver/config.toml to match your environment"
else
    echo "Config already exists at /etc/buildserver/config.toml"
fi

# Set permissions
echo "Setting permissions..."
chmod 755 /usr/local/bin/buildserver
chmod 755 /etc/buildserver
chmod 755 /var/lib/buildserver
chmod 755 /var/log/buildserver

# Install systemd service (optional)
if [ -d /etc/systemd/system ]; then
    echo "Installing systemd service..."
    cp scripts/buildserver.service /etc/systemd/system/
    systemctl daemon-reload
    echo "Service installed. Enable with: systemctl enable buildserver"
    echo "Start with: systemctl start buildserver"
fi

echo ""
echo "Installation complete!"
echo ""
echo "Next steps:"
echo "1. Edit /etc/buildserver/config.toml"
echo "2. Add project configs to /etc/buildserver/projects/"
echo "3. Run 'buildserver validate' to verify configuration"
echo "4. Run 'buildserver list' to see available projects"
echo "5. Run 'buildserver build <project-name>' to build a project"
