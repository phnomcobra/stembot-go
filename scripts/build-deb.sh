#!/usr/bin/bash
set -e

PACKAGE_NAME="stembot-go"
VERSION="3.1.0"
ARCH="amd64"
DEB_NAME="${PACKAGE_NAME}_${VERSION}_${ARCH}.deb"
DIST_DIR="$(dirname "$0")/../dist"
BUILD_DIR="$(mktemp -d)"

# Ensure dist directory exists
mkdir -p "$DIST_DIR"

# Remove any existing deb file
rm -f "$DIST_DIR"/*.deb

# Build release binaries (STEMBOT_DEBIAN=1 is read at runtime, not build time,
# to select /var/agt/ for database storage; no build tag is needed since the
# Go binaries are statically linked and CGO-free).
REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
pushd "$REPO_ROOT" >/dev/null
CGO_ENABLED=0 GOARCH="$ARCH" go build -o "$BUILD_DIR/agt-server-bin"    ./cmd/agt-server
CGO_ENABLED=0 GOARCH="$ARCH" go build -o "$BUILD_DIR/agt-configure-bin" ./cmd/agt-configure
CGO_ENABLED=0 GOARCH="$ARCH" go build -o "$BUILD_DIR/agt-control-bin"   ./cmd/agt-control
popd >/dev/null

# Set up deb package directory structure
mkdir -p "$BUILD_DIR/DEBIAN"
mkdir -p "$BUILD_DIR/usr/bin"
mkdir -p "$BUILD_DIR/lib/systemd/system"

# Copy binaries
cp "$BUILD_DIR/agt-server-bin"    "$BUILD_DIR/usr/bin/agt-server"
cp "$BUILD_DIR/agt-configure-bin" "$BUILD_DIR/usr/bin/agt-configure"
cp "$BUILD_DIR/agt-control-bin"   "$BUILD_DIR/usr/bin/agt-control"

# Copy service file
cp "$(dirname "$0")/../etc/agt-server.service" "$BUILD_DIR/lib/systemd/system/"

# Write control file
cat > "$BUILD_DIR/DEBIAN/control" <<EOF
Package: $PACKAGE_NAME
Version: $VERSION
Architecture: $ARCH
Maintainer: Justin Dierking <phnomcobra@gmail.com>
Depends: ca-certificates
Description: Stembot Go Agent
EOF

# Write postinst script
cat > "$BUILD_DIR/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
mkdir -p /var/agt
systemctl daemon-reload
systemctl enable agt-server
systemctl start agt-server
EOF
chmod 0755 "$BUILD_DIR/DEBIAN/postinst"

# Write prerm script
cat > "$BUILD_DIR/DEBIAN/prerm" <<'EOF'
#!/bin/sh
set -e
systemctl stop agt-server || true
systemctl disable agt-server || true
EOF
chmod 0755 "$BUILD_DIR/DEBIAN/prerm"

# Build the .deb package
dpkg-deb --build --root-owner-group "$BUILD_DIR" "$DIST_DIR/$DEB_NAME"

echo "Built $DIST_DIR/$DEB_NAME"
