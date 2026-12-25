#!/usr/bin/env bash
# Zen Browser Portable Launcher (Linux / macOS)
#
# This Source Code Form is subject to the terms of the Mozilla Public
# License, v. 2.0. If a copy of the MPL was not distributed with this
# file, You can obtain one at http://mozilla.org/MPL/2.0/.

set -euo pipefail

# ── Resolve the portable directory (handles symlinks) ───────────────
SOURCE="${BASH_SOURCE[0]}"
while [ -L "$SOURCE" ]; do
    DIR="$(cd -P "$(dirname "$SOURCE")" && pwd)"
    SOURCE="$(readlink "$SOURCE")"
    [[ $SOURCE != /* ]] && SOURCE="$DIR/$SOURCE"
done
PORTABLE_DIR="$(cd -P "$(dirname "$SOURCE")" && pwd)"

# ── Default directory layout & options ──────────────────────────────
APP_DIR_CFG=""
PROFILE_DIR_CFG="Data/profile"
SETTINGS_DIR_CFG=""
TEMP_DIR_CFG="Data/temp"
CACHE_DIR_CFG="Data/cache"
EXECUTABLE_CFG=""
ADDITIONAL_PARAMS=""
LOCAL_HOMEPAGE=""
ALLOW_MULTIPLE="true"

# ── Parse portable.ini if present ───────────────────────────────────
trim() {
    local var="$1"
    var="${var#"${var%%[![:space:]]*}"}"
    var="${var%"${var##*[![:space:]]}"}"
    printf '%s' "$var"
}

resolve_path() {
    local p="${1//\\//}"
    if [[ "$p" = /* ]]; then
        printf '%s' "$p"
    else
        printf '%s' "$PORTABLE_DIR/$p"
    fi
}

INI_FILE="$PORTABLE_DIR/portable.ini"
if [ -f "$INI_FILE" ]; then
    while IFS= read -r raw_line || [ -n "$raw_line" ]; do
        line="${raw_line%$'\r'}"
        line="$(trim "$line")"
        case "$line" in
            ""|";"*|"#"*|"["*"]") continue ;;
        esac
        if [[ "$line" != *=* ]]; then
            continue
        fi
        key="$(trim "${line%%=*}")"
        val="$(trim "${line#*=}")"
        [ -z "$val" ] && continue
        key_lower="$(printf '%s' "$key" | tr '[:upper:]' '[:lower:]')"
        case "$key_lower" in
            appdirectory|firefoxdirectory|zendirectory) APP_DIR_CFG="$val" ;;
            profiledirectory) PROFILE_DIR_CFG="$val" ;;
            settingsdirectory) SETTINGS_DIR_CFG="$val" ;;
            tempdirectory) TEMP_DIR_CFG="$val" ;;
            cachedirectory) CACHE_DIR_CFG="$val" ;;
            executable|firefoxexecutable|zenexecutable) EXECUTABLE_CFG="$val" ;;
            additionalparameters) ADDITIONAL_PARAMS="$val" ;;
            localhomepage) LOCAL_HOMEPAGE="$val" ;;
            allowmultipleinstances)
                val_lower="$(printf '%s' "$val" | tr '[:upper:]' '[:lower:]')"
                case "$val_lower" in
                    false|0|no|off) ALLOW_MULTIPLE="false" ;;
                    true|1|yes|on) ALLOW_MULTIPLE="true" ;;
                esac
                ;;
        esac
    done < "$INI_FILE"
fi

# ── Directory layout ───────────────────────────────────────────────
DATA_DIR="$PORTABLE_DIR/Data"
if [ -n "$APP_DIR_CFG" ]; then
    APP_DIR="$(resolve_path "$APP_DIR_CFG")"
else
    APP_DIR="$PORTABLE_DIR/App"
fi
PROFILE_DIR="$(resolve_path "$PROFILE_DIR_CFG")"
TEMP_DIR="$(resolve_path "$TEMP_DIR_CFG")"
CACHE_DIR="$(resolve_path "$CACHE_DIR_CFG")"

# ── Create data directories ────────────────────────────────────────
mkdir -p "$PROFILE_DIR" "$TEMP_DIR" "$CACHE_DIR"
if [ -n "$SETTINGS_DIR_CFG" ]; then
    mkdir -p "$(resolve_path "$SETTINGS_DIR_CFG")"
fi

# ── Seed user.js on first run ──────────────────────────────────────
USER_JS="$PROFILE_DIR/user.js"
DEFAULT_JS="$PORTABLE_DIR/defaults/user.js"
if [ ! -f "$USER_JS" ] && [ -f "$DEFAULT_JS" ]; then
    cp "$DEFAULT_JS" "$USER_JS"
    echo "Zen Portable: created default user.js"
fi

# ── Environment overrides ──────────────────────────────────────────
export TMPDIR="$TEMP_DIR"
export TEMP="$TEMP_DIR"
export TMP="$TEMP_DIR"
export MOZ_CRASHREPORTER_DISABLE=1

# ── Linux XDG isolation & dependency check ─────────────────────────
if [ "$(uname)" = "Linux" ]; then
    mkdir -p "$DATA_DIR/config"
    export XDG_CONFIG_HOME="$DATA_DIR/config"
    export XDG_CACHE_HOME="$CACHE_DIR"

    MISSING=""
    PACKAGES=""

    check_lib() {
        if ! ldconfig -p 2>/dev/null | grep -q "$1"; then
            MISSING="$MISSING  - $1 ($2)\n"
            PACKAGES="$PACKAGES $3"
        fi
    }

    check_lib "libasound.so.2"      "ALSA audio"        "libasound2"
    check_lib "libgtk-3.so.0"       "GTK 3"             "libgtk-3-0"
    check_lib "libdbus-1.so.3"      "D-Bus"             "libdbus-1-3"
    check_lib "libX11.so.6"         "X11"               "libx11-6"
    check_lib "libXt.so.6"          "Xt toolkit"        "libxt6"
    check_lib "libXtst.so.6"        "Xt testing"        "libxtst6"

    if [ -n "$MISSING" ]; then
        echo "Zen Browser Portable: missing system libraries:"
        echo ""
        printf "$MISSING"
        echo ""
        echo "Install them with:"
        echo "  sudo apt install libasound-dev libgtk-3-dev libdbus-1-dev libx11-dev libxt-dev libxtst-dev  # Debian/Ubuntu"
        echo "  sudo dnf install alsa-lib gtk3 dbus-libs libX11 libXt libXtst  # Fedora"
        echo "  sudo pacman -S alsa-lib gtk3 dbus libx11 libxt libxtst         # Arch"
        echo ""
        echo "Then try again."
        exit 1
    fi
fi

# ── Find zen executable ────────────────────────────────────────────
ZEN_EXE=""

if [ -n "$EXECUTABLE_CFG" ] && [ -f "$APP_DIR/$EXECUTABLE_CFG" ]; then
    ZEN_EXE="$APP_DIR/$EXECUTABLE_CFG"
elif [ -f "$APP_DIR/zen" ]; then
    # Linux: binary directly in App/
    ZEN_EXE="$APP_DIR/zen"
elif [ -f "$APP_DIR/zen-bin" ]; then
    # Linux: some builds use zen-bin
    ZEN_EXE="$APP_DIR/zen-bin"
fi

# macOS: look for .app bundle
if [ -z "$ZEN_EXE" ]; then
    for app in "$APP_DIR"/*.app; do
        if [ -d "$app" ]; then
            candidate="$app/Contents/MacOS/zen"
            if [ -f "$candidate" ]; then
                ZEN_EXE="$candidate"
                break
            fi
        fi
    done
fi

if [ -z "$ZEN_EXE" ] || [ ! -f "$ZEN_EXE" ]; then
    echo "Error: Zen Browser executable not found!"
    echo ""
    echo "Expected one of:"
    echo "  $APP_DIR/zen          (Linux)"
    echo "  $APP_DIR/*.app/       (macOS)"
    echo ""
    echo "Make sure the 'App' folder contains the Zen Browser files."
    exit 1
fi

# ── Build launch arguments ─────────────────────────────────────────
ARGS=(--profile "$PROFILE_DIR")
if [ "$ALLOW_MULTIPLE" = "true" ]; then
    ARGS+=(--no-remote)
fi
if [ -n "$ADDITIONAL_PARAMS" ]; then
    # shellcheck disable=SC2206
    eval "EXTRA_ARGS=($ADDITIONAL_PARAMS)"
    ARGS+=("${EXTRA_ARGS[@]}")
fi
if [ $# -gt 0 ]; then
    ARGS+=("$@")
elif [ -n "$LOCAL_HOMEPAGE" ]; then
    if [[ "$LOCAL_HOMEPAGE" == *"://"* ]]; then
        ARGS+=("$LOCAL_HOMEPAGE")
    else
        ARGS+=("$(resolve_path "$LOCAL_HOMEPAGE")")
    fi
fi

# ── Launch ──────────────────────────────────────────────────────────
# Ensure execute permission (may be lost on FAT32/exFAT or after extract)
chmod +x "$ZEN_EXE" 2>/dev/null || true
exec "$ZEN_EXE" "${ARGS[@]}"
