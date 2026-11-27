#!/bin/bash

# ==========================================================================
#  __  __       _ _      _       _           _
# |  \/  | __ _(_) |    / \   __| |_ __ ___ (_)_ __
# | |\/| |/ _` | | |   / _ \ / _` | '_ ` _ \| | '_ \
# | |  | | (_| | | |  / ___ \ (_| | | | | | | | | | |
# |_|  |_|\__,_|_|_| /_/   \_\__,_|_| |_| |_|_|_| |_|
#
# MailAdmin - Professional Native Installer & Updater
# ==========================================================================
# (c) 2026 Standalone Version. No Docker. No Cron.
# ==========================================================================

set -e

# --- Configuration ---
INSTALL_DIR="/opt/mailadmin"
GITHUB_REPO="https://github.com/kirpicheff/mailadmin.git"

# --- UI Helpers ---
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

info()  { echo -e "${BLUE}[INFO]${NC}  $1"; }
ok()    { echo -e "${GREEN}[OK]${NC}    $1"; }
warn()  { echo -e "${YELLOW}[WARN]${NC}  $1"; }
error() { echo -e "${RED}[ERROR]${NC} $1"; exit 1; }

# --- Check Root ---
if [ "$EUID" -ne 0 ]; then
  error "This script must be run as root. Try: sudo $0"
fi

# --- Dependency Check ---
check_deps() {
    info "Checking system dependencies..."
    for cmd in git go npm node; do
        if ! command -v $cmd >/dev/null 2>&1; then
            error "$cmd is not installed. Please install it and try again."
        fi
    done
    ok "All dependencies found."
}

# --- Build & Restart Logic ---
build_and_restart() {
    info "Starting build process..."
    
    # Backend Build
    if [ -d "$INSTALL_DIR/backend" ]; then
        info "Building Go backend..."
        cd "$INSTALL_DIR/backend"
        go mod tidy
        go build -o "$INSTALL_DIR/mailadmin-bin" ./main.go
        ok "Backend binary created at $INSTALL_DIR/mailadmin-bin"
    else
        error "Backend directory not found in $INSTALL_DIR"
    fi

    # Frontend Build
    if [ -d "$INSTALL_DIR/frontend" ]; then
        info "Building Vue frontend (this may take a minute)..."
        cd "$INSTALL_DIR/frontend"
        npm install --no-audit --no-fund

        ENV_FILE="$INSTALL_DIR/backend/.env"
        WEB_BASE_PATH=""
        if [ -f "$ENV_FILE" ]; then
            WEB_BASE_PATH=$(grep -E '^WEB_BASE_PATH=' "$ENV_FILE" | tail -n 1 | cut -d '=' -f2- | tr -d '\r' | sed 's/^["'\'']//;s/["'\'']$//')
        fi

        if [ -n "$WEB_BASE_PATH" ]; then
            # Нормализация базового пути: должен начинаться и заканчиваться на /
            [[ "$WEB_BASE_PATH" != /* ]] && WEB_BASE_PATH="/$WEB_BASE_PATH"
            [[ "$WEB_BASE_PATH" != */ ]] && WEB_BASE_PATH="$WEB_BASE_PATH/"

            if [ "$WEB_BASE_PATH" = "/" ]; then
                API_URL="/api"
            else
                API_URL="${WEB_BASE_PATH%/}/api"
            fi

            info "Building frontend with base=${WEB_BASE_PATH} and VITE_API_URL=${API_URL}..."
            VITE_API_URL="$API_URL" npm run build -- --base="$WEB_BASE_PATH"
        else
            npm run build
        fi

        ok "Frontend built successfully in $INSTALL_DIR/frontend/dist"
    else
        error "Frontend directory not found in $INSTALL_DIR"
    fi

    # Service Management
    info "Configuring and restarting systemd services..."
    systemctl daemon-reload
    systemctl restart mailadmin-agent
    systemctl restart mailadmin-web
    ok "Services are now running."
    
    for svc in mailadmin-agent mailadmin-web; do
        status=$(systemctl is-active $svc)
        if [ "$status" == "active" ]; then
            ok "$svc is ACTIVE and running."
        else
            warn "Service $svc started but status is: $status. Check logs: journalctl -u $svc"
        fi
    done
}

# --- User and Group Setup ---
ensure_user() {
    # Создание группы и пользователя для разделения привилегий
    if ! getent group mailadmin >/dev/null; then
        info "Creating mailadmin group..."
        groupadd -r mailadmin
    fi

    if ! id -u mailadmin >/dev/null 2>&1; then
        info "Creating mailadmin user..."
        EXTRA_GROUPS=""
        for grp in adm mail dovecot; do
            if getent group "$grp" >/dev/null; then
                if [ -z "$EXTRA_GROUPS" ]; then
                    EXTRA_GROUPS="$grp"
                else
                    EXTRA_GROUPS="${EXTRA_GROUPS},${grp}"
                fi
            fi
        done

        if [ -n "$EXTRA_GROUPS" ]; then
            useradd -r -g mailadmin -s /bin/false -G "$EXTRA_GROUPS" mailadmin
        else
            useradd -r -g mailadmin -s /bin/false mailadmin
        fi
    fi
}

# --- Environment Configuration ---
setup_env() {
    ensure_user
    ENV_FILE="$INSTALL_DIR/backend/.env"
    if [ ! -f "$ENV_FILE" ]; then
        info "Interactive configuration setup..."
        
        # DB_DSN
        DEFAULT_DSN="postfix:password@tcp(127.0.0.1:3306)/postfix?charset=utf8mb4&parseTime=True&loc=Local"
        printf "${YELLOW}Enter Database DSN${NC} [${DEFAULT_DSN}]: "
        read -r USER_DSN </dev/tty
        DB_DSN=${USER_DSN:-$DEFAULT_DSN}

        # JWT_SECRET
        DEFAULT_JWT=$(head /dev/urandom | tr -dc A-Za-z0-9 | head -c 32)
        printf "${YELLOW}Enter JWT Secret${NC} (blank for random): "
        read -r USER_JWT </dev/tty
        JWT_SECRET=${USER_JWT:-$DEFAULT_JWT}

        # LISTEN_ADDR
        DEFAULT_LISTEN=":8080"
        printf "${YELLOW}Enter API Port${NC} [${DEFAULT_LISTEN}]: "
        read -r USER_LISTEN </dev/tty
        LISTEN_ADDR=${USER_LISTEN:-$DEFAULT_LISTEN}

        # WEB_BASE_PATH
        DEFAULT_BASE_PATH="/mailadmin/"
        printf "${YELLOW}Enter Web Base Path (e.g. / or /mailadmin/)${NC} [${DEFAULT_BASE_PATH}]: "
        read -r USER_BASE_PATH </dev/tty
        WEB_BASE_PATH=${USER_BASE_PATH:-$DEFAULT_BASE_PATH}
        [[ "$WEB_BASE_PATH" != /* ]] && WEB_BASE_PATH="/$WEB_BASE_PATH"
        [[ "$WEB_BASE_PATH" != */ ]] && WEB_BASE_PATH="$WEB_BASE_PATH/"

        # Save to file
        cat <<EOF > "$ENV_FILE"
DB_DSN=$DB_DSN
JWT_SECRET=$JWT_SECRET
LISTEN_ADDR=$LISTEN_ADDR
WEB_BASE_PATH=$WEB_BASE_PATH
EOF
        chown mailadmin:mailadmin "$ENV_FILE" 2>/dev/null || chown mailadmin:mail "$ENV_FILE"
        chmod 600 "$ENV_FILE"
        ok "Environment file created and secured at $ENV_FILE"
    else
        info "Using existing configuration at $ENV_FILE"
    fi
}

# --- Systemd Setup ---
setup_service() {
    info "Installing systemd unit files..."
    ensure_user
    
    info "Creating socket directory..."
    mkdir -p /var/run/mailadmin
    chown root:mailadmin /var/run/mailadmin
    chmod 775 /var/run/mailadmin # Группа может заходить в директорию

    # Agent Service (Root)
    cat <<EOF > "/etc/systemd/system/mailadmin-agent.service"
[Unit]
Description=MailAdmin Agent (Privileged)
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory=$INSTALL_DIR/backend
ExecStart=$INSTALL_DIR/mailadmin-bin --agent
Restart=always

[Install]
WantedBy=multi-user.target
EOF

    # Web Service (Unprivileged)
    cat <<EOF > "/etc/systemd/system/mailadmin-web.service"
[Unit]
Description=MailAdmin Web (Unprivileged)
After=network.target mariadb.service mysql.service mailadmin-agent.service
Requires=mailadmin-agent.service

[Service]
Type=simple
User=mailadmin
WorkingDirectory=$INSTALL_DIR/backend
ExecStart=$INSTALL_DIR/mailadmin-bin --web
Restart=always
EnvironmentFile=$INSTALL_DIR/backend/.env

[Install]
WantedBy=multi-user.target
EOF

    systemctl daemon-reload
    
    # Disable old single service if it existed
    if systemctl is-enabled mailadmin >/dev/null 2>&1; then
        systemctl disable --now mailadmin || true
        rm -f /etc/systemd/system/mailadmin.service
        systemctl daemon-reload
    fi
    
    systemctl enable mailadmin-agent
    systemctl enable mailadmin-web
    ok "Systemd services registered."
}

ensure_services() {
    # Установка unit-файлов, если предыдущая установка была прервана
    if [ ! -f "/etc/systemd/system/mailadmin-agent.service" ] || [ ! -f "/etc/systemd/system/mailadmin-web.service" ]; then
        warn "Systemd services not found. Installing..."
        setup_service
    fi
}

# --- Main Entry Point ---
echo -e "${BLUE}====================================================${NC}"
echo -e "${BLUE}   MailAdmin Installation & Update Manager${NC}"
echo -e "${BLUE}====================================================${NC}"

if [ -d "$INSTALL_DIR/.git" ]; then
    # --- UPDATE FLOW ---
    info "Detected existing installation in $INSTALL_DIR"
    cd "$INSTALL_DIR"
    
    info "Checking for updates on GitHub..."
    git fetch origin main
    
    LOCAL_HASH=$(git rev-parse HEAD)
    REMOTE_HASH=$(git rev-parse origin/main)
    
    if [ "$LOCAL_HASH" != "$REMOTE_HASH" ]; then
        warn "Update available! Current: ${LOCAL_HASH:0:7}, Remote: ${REMOTE_HASH:0:7}"
        read -p "Do you want to update now? [Y/n]: " DO_UPDATE </dev/tty
        if [[ ! "$DO_UPDATE" =~ ^[Nn]$ ]]; then
            info "Updating source code..."
            git pull origin main
            setup_env
            ensure_services
            build_and_restart
            ok "MailAdmin updated to the latest version."
        else
            info "Update cancelled."
        fi
    else
        ok "You are already on the latest version."
        read -p "Would you like to force a rebuild? [y/N]: " FORCE </dev/tty
        if [[ "$FORCE" =~ ^[Yy]$ ]]; then
            setup_env
            ensure_services
            build_and_restart
        fi
    fi
else
    # --- INSTALL FLOW ---
    info "Installing MailAdmin to $INSTALL_DIR..."
    check_deps
    
    if [ ! -d "$INSTALL_DIR" ]; then
        git clone "$GITHUB_REPO" "$INSTALL_DIR"
        ok "Repository cloned."
    fi
    
    cd "$INSTALL_DIR"
    ensure_user
    setup_env
    setup_service
    build_and_restart
    
    echo -e "${GREEN}====================================================${NC}"
    ok "INSTALLATION FINISHED!"
    info "API Port: $LISTEN_ADDR"
    info "Web Base Path: $WEB_BASE_PATH"
    warn "Make sure to point your Nginx to $INSTALL_DIR/frontend/dist"
    echo -e "${GREEN}====================================================${NC}"
fi
