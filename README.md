![Honey Bear GUI Window](misc/design/gui_window.jpg)

# Honey Bear Honey Pot

A SSH honeypot application that has a whimsical GUI application...and, if you prefer, can run on a hard hat!

See more information about this project: [honeybear.hydrox.fun](https://honeybear.hydrox.fun)

## Installation

### Install Script (recommended)

The quickest way to install on macOS or Linux — pipe to bash:

```bash
curl -fsSL https://raw.githubusercontent.com/mikeflynn/honeybearhoneypot/main/honeybear.sh | bash
```

On macOS, the script will detect Homebrew and offer to use it automatically. On Linux (or if you decline Homebrew), it downloads the pre-built binary from the latest GitHub release, verifies the SHA-256 checksum, and installs to `/usr/local/bin`. If no pre-built binary exists for your platform, it will offer to build from source.

**Upgrade to the latest release:**

```bash
curl -fsSL https://raw.githubusercontent.com/mikeflynn/honeybearhoneypot/main/honeybear.sh | bash -s -- --upgrade
```

If the binary was installed via Homebrew, `--upgrade` routes through `brew upgrade` automatically.

### Homebrew (macOS)

```bash
brew install mikeflynn/honeybearhoneypot/honeybearhoneypot
```

Upgrade:

```bash
brew upgrade honeybearhoneypot
```

### Linux Packages

You can download `.deb`, `.rpm`, and `.apk` packages from the [Releases](https://github.com/mikeflynn/honeybearhoneypot/releases) page.

**Debian/Ubuntu:**

```bash
sudo dpkg -i honeybearhoneypot_*.deb
```

**RHEL/CentOS/Fedora:**

```bash
sudo rpm -i honeybearhoneypot_*.rpm
```

**Alpine:**

```bash
apk add --allow-untrusted honeybearhoneypot_*.apk
```

### Manual Download

Download the latest binary or package for your architecture from the [Releases](https://github.com/mikeflynn/honeybearhoneypot/releases) page.

## Configuration

The honeypot can be configured using command-line flags when starting the application:

- `-version`: Print the version and exit
- `-fs`: Start the GUI in full screen mode
- `-debug-ui`: Show a DEBUG button on the bear that opens a panel for triggering GUI animations (notifications, the victory celebration, specific bears) without real SSH activity. Config file key: `debug_ui`
- `-lite-animations`: Use a lighter victory celebration (about a third as many moving pieces) for slow hardware such as a Raspberry Pi on battery. If a celebration runs below 30 fps without it, the log suggests turning it on. Config file key: `lite_animations`
- `-height`: Set the height of the GUI window
- `-width`: Set the width of the GUI window
- `-log-level`: Set logging level (debug, info, warn, error, fatal) (default "info")
- `-no-gui`: Run the honey pot without the GUI
- `-no-fun`: Disable non-standard commands (celebrate, ctf, matrix)
- `-pin-reset`: Reset the admin PIN to a specific value
- `-ssh-port`: The port(s) to listen on for honey pot SSH connections (comma separated for multiple ports, default "1337")
- `-export-format`: The format to export data to (json, csv, raw)
- `-export-path`: The directory to export data to
- `-export-types`: The types of data to export (events, options, ctf). Comma separated.
- `-tunnel`: Set up SSH reverse tunnel (format: user@server.com:22)
- `-tunnel-key`: Path to SSH key for reverse tunnel authentication
- `-tunnel-bind`: The address to bind to on the remote server (default "127.0.0.1")
- `-tunnel-remote-port`: The port to forward on the remote server (default "8022")
- `-rate-limit-window`: The window of time to count requests for rate limiting in seconds (e.g. 60)
- `-rate-limit-max`: The maximum number of requests allowed in the window
- `-rate-limit-ban`: The duration to ban an IP for if they exceed the rate limit in seconds (e.g. 300)
- `-idle-timeout`: Seconds without keyboard input before an interactive shell is disconnected (default 600; negative disables). Config file key: `idle_timeout`
- `-config`: Path to a JSON configuration file with the same options

The configuration file can also define additional settings like extra filesystem nodes or CTF tasks. See `misc/config.sample.json` for an example.

## Usage

### The GUI

The GUI provides a visual interface for monitoring and managing the honeypot:

- **Main Display**: Features an animated bear that reacts to user activity (sleeping, working, angry, etc.) and specific events (glitches, hacks). Talking bears move their mouths while their speech bubble is up, and the bear blinks every few seconds and glances over at each new notification as it slides in.
- **Current Users**: Shows active SSH connections and maximum allowed users.
- **Admin Menu**: Access administrative functions through a PIN-protected interface:
  - Stats: View login statistics, top commands, and recent activity
  - Map: View geolocation of recent connection origins as country pins on a world map (30/90/120-day filter)
  - SSH: Configure maximum concurrent users
  - App: System controls including PIN changes, fullscreen toggle, and a button to test the victory celebration
  - Data: Export options or event logs.
- **Broadcast**: Send messages or effects (Knock, Notice, Fake Join, Matrix, Confetti) to all active honeypot users, or kick them all.
- **Tunnel Status**: Indicates reverse tunnel connection status when configured.
- **Notifications**: Displays real-time SSH connection and command activity. New notifications slide in from the left with a brief highlight and slide back out when they expire.
- **Victory Celebration**: When someone completes a CTF task, the bear's face resets to happy, then it steps back from the screen into space, launches in a burst of confetti, and flies laps trailing a rainbow and sparkles while a heavy steel "FLAG CAPTURED!" plate slams down from the top of the screen. It then lands, puts on its sunglasses, cheers, and walks back up to the screen (at most once a minute).

### The SSH Honey Pot

The SSH honeypot component provides a simulated Linux environment ("Hardhat Linux"):

- Accepts any username/password combination for authentication
- Configurable maximum concurrent user limit
- Includes common Linux commands and utilities:
  - File system navigation (`ls`, `cd`, `pwd`)
  - File viewing (`cat`, `less`, `more`)
  - System information (`uname`, `w`, `history`, `id`, `ps`, `env`, `netstat`, `whoami`, `neofetch`)
  - Fun extras (`bearsay`, `cowsay`, `celebrate`, `matrix`)
- **CTF System**: Built-in Capture The Flag game
  - Run `ctf` to register/login and view tasks
  - Run `leaderboard` to see top players
  - Configure tasks via `config.json`
- Records all user activity including:
  - Login attempts
  - Commands executed
  - Connection details
- Optional SSH reverse tunnel support for remote access
- SQLite database for persistent activity logging

## Development / Running Locally

To run the application locally, you will need to have Go installed on your machine. Checkout the repo and run

```bash
$ go run main.go -h

Usage of honeybearhoneypot:
  -config string
        Path to optional JSON config file
  -debug-ui
        Show a debug panel on the bear for triggering GUI animations
  -export-format string
        The format to export data to (json, csv, raw)
  -export-path string
        The directory to export data to
  -export-types string
        The types of data to export (events, options, ctf). Comma separated.
  -fs
        Start the gui in full screen mode
  -height int
        The height of the GUI window
  -idle-timeout int
        Seconds without input before an interactive shell is disconnected (default 600; negative disables)
  -lite-animations
        Use a lighter victory celebration for slow hardware
  -log-level string
        Log level (debug, info, warn, error, fatal) (default "info")
  -no-fun
        Disable non-standard commands (celebrate, ctf, matrix)
  -no-gui
        Run the honey pot without the GUI
  -pin-reset string
        Reset the admin PIN to a specific value
  -rate-limit-ban int
        The duration to ban an IP for if they exceed the rate limit in seconds (e.g. 300)
  -rate-limit-max int
        The maximum number of requests allowed in the window
  -rate-limit-window int
        The window of time to count requests for rate limiting in seconds (e.g. 60)
  -ssh-port string
        The port to listen on for honey pot SSH connections. Comma separated list for multiple ports. (default "1337")
  -tunnel string
        The user and host to connect to via SSH. Ex: user@server.com:22
  -tunnel-bind string
        The address to bind to on the remote server. (default "127.0.0.1")
  -tunnel-key string
        The SSH key to use to connect to the specified remote host.
  -tunnel-remote-port string
        The port to forward on the remote server. (default "8022")
  -width int
        The width of the GUI window
```

On first run, it will be a bit slower, but you will see the GUI application pop up.

## Deployment / Exporting

To build a binary for your local environment, you can install the fyne app (`$ go install fyne.io/demo@latest`) and then run:

```bash
$ fyne build
```

If you would like to cross-compile a binary, you will need the [fyne-cross](https://github.com/fyne-io/fyne-cross) application and Docker to cross compile the application for different platforms.

```bash
$ go install github.com/fyne-io/fyne-cross@latest
$ fyne-cross linux
```

The app will be exported to the `fyne-cross/dist` directory as tar file with a Makefile and the application binary.

See more info on the [Fyne app site](https://fyne.io).

## Attribution

- GeoIP data by [DB-IP](https://db-ip.com) (IP-to-Country Lite), licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
- World map imagery from [Natural Earth](https://www.naturalearthdata.com/) (public domain).

## Contributing

Please feel free to submit issues, and especially pull requets!
