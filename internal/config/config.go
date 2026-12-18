package config

import (
	"encoding/json"
	"flag"
	"os"
	"strings"

	"github.com/mikeflynn/honeybearhoneypot/internal/honeypot/filesystem"
)

type Webhooks struct {
	Leaderboard *LeaderboardWebhook `json:"leaderboard,omitempty"`
}

type LeaderboardWebhook struct {
	URL              string `json:"url,omitempty"`
	Limit            int    `json:"limit,omitempty"`
	HeartbeatSeconds int    `json:"heartbeat_seconds,omitempty"`
	TimeoutSeconds   int    `json:"timeout_seconds,omitempty"`
}

type Task struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	Flag           string `json:"flag"`
	Points         int    `json:"points"`
	Archived       bool   `json:"archived,omitempty"`
	SuccessMessage string `json:"success_message,omitempty"`
}

type Config struct {
	SSHPorts         []string          `json:"ssh_ports,omitempty"`
	Tunnel           string            `json:"tunnel,omitempty"`
	TunnelKey        string            `json:"tunnel_key,omitempty"`
	TunnelBind       string            `json:"tunnel_bind,omitempty"`
	TunnelRemotePort string            `json:"tunnel_remote_port,omitempty"`
	NoGUI            bool              `json:"no_gui,omitempty"`
	NoFun            bool              `json:"no_fun,omitempty"`
	FullScreen       bool              `json:"full_screen,omitempty"`
	DebugUI          bool              `json:"debug_ui,omitempty"`
	LiteAnimations   bool              `json:"lite_animations,omitempty"`
	Width            int               `json:"width,omitempty"`
	Height           int               `json:"height,omitempty"`
	LogLevel         string            `json:"log_level,omitempty"`
	Filesystem       []filesystem.Node `json:"filesystem,omitempty"`
	Tasks            []Task            `json:"tasks,omitempty"`
	PinReset         string            `json:"pin,omitempty"`

	RateLimitWindow int `json:"rate_limit_window,omitempty"`
	RateLimitMax    int `json:"rate_limit_max,omitempty"`
	RateLimitBan    int `json:"rate_limit_ban,omitempty"`

	// IdleTimeout is the seconds without input before an interactive shell is
	// disconnected. 0 (unset) uses the default of 600; negative disables it.
	IdleTimeout int `json:"idle_timeout,omitempty"`

	ExportFormat string   `json:"export_format,omitempty"`
	ExportPath   string   `json:"export_path,omitempty"`
	ExportTypes  []string `json:"export_types,omitempty"`

	CurlResponses []filesystem.CurlResponse `json:"curl_responses,omitempty"`
	NmapHosts     []filesystem.NmapHost     `json:"nmap_hosts,omitempty"`

	Webhooks *Webhooks `json:"webhooks,omitempty"`

	LeaderboardExcludedUsers []string `json:"leaderboard_excluded_users,omitempty"`
}

var (
	configPath           = flag.String("config", "", "Path to optional JSON config file")
	noGuiFlag            = flag.Bool("no-gui", false, "Run the honey pot without the GUI")
	noFunFlag            = flag.Bool("no-fun", false, "Disable non-standard commands (celebrate, ctf, matrix)")
	fullScreen           = flag.Bool("fs", false, "Start the gui in full screen mode")
	debugUIFlag          = flag.Bool("debug-ui", false, "Show a debug panel on the bear for triggering GUI animations")
	liteAnimationsFlag   = flag.Bool("lite-animations", false, "Use a lighter victory celebration for slow hardware")
	sshPort              = flag.String("ssh-port", "", "The port to listen on for honey pot SSH connections. Comma separated list for multiple ports.")
	widthFlag            = flag.Int("width", 0, "The width of the GUI window")
	heightFlag           = flag.Int("height", 0, "The height of the GUI window")
	logLevelFlag         = flag.String("log-level", "", "Log level (debug, info, warn, error, fatal)")
	pinResetFlag         = flag.String("pin-reset", "", "Reset the admin PIN to a specific value")
	tunnelHost           = flag.String("tunnel", "", "The user and host to connect to via SSH. Ex: user@server.com:22")
	tunnelKeyFlag        = flag.String("tunnel-key", "", "The SSH key to use to connect to the specified remote host.")
	tunnelBindFlag       = flag.String("tunnel-bind", "127.0.0.1", "The address to bind to on the remote server.")
	tunnelRemotePortFlag = flag.String("tunnel-remote-port", "8022", "The port to forward on the remote server.")

	rateLimitWindowFlag = flag.Int("rate-limit-window", 0, "The window of time to count requests for rate limiting in seconds (e.g. 60)")
	rateLimitMaxFlag    = flag.Int("rate-limit-max", 0, "The maximum number of requests allowed in the window")
	rateLimitBanFlag    = flag.Int("rate-limit-ban", 0, "The duration to ban an IP for if they exceed the rate limit in seconds (e.g. 300)")
	idleTimeoutFlag     = flag.Int("idle-timeout", 0, "Seconds without input before an interactive shell is disconnected (default 600; negative disables)")

	exportFormatFlag = flag.String("export-format", "", "The format to export data to (json, csv, raw)")
	exportPathFlag   = flag.String("export-path", "", "The directory to export data to")
	exportTypesFlag  = flag.String("export-types", "", "The types of data to export (events, options, ctf). Comma separated.")

	leaderboardWebhookURLFlag       = flag.String("leaderboard-webhook-url", "", "URL to POST CTF leaderboard snapshots to (enables leaderboard webhook)")
	leaderboardWebhookHeartbeatFlag = flag.Int("leaderboard-webhook-heartbeat", 0, "Heartbeat interval in seconds for leaderboard webhook (0 disables)")
)

// Active holds the configuration loaded via Parse so it can be referenced by
// other packages at runtime.
var Active *Config

// Default contains the base configuration values used when no CLI flags or config file options are provided.
var Default = Config{
	SSHPorts:         []string{"1337"},
	LogLevel:         "info",
	TunnelBind:       "127.0.0.1",
	TunnelRemotePort: "8022",
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Parse reads CLI flags and an optional JSON configuration file, returning the
// merged settings along with the value of the pin reset flag.
func Parse() (*Config, string, error) {
	flag.Parse()

	cfg := Default

	if *configPath != "" {
		loaded, err := Load(*configPath)
		if err != nil {
			return nil, "", err
		}
		merge(&cfg, loaded)
	}

	if *sshPort != "" {
		cfg.SSHPorts = strings.Split(*sshPort, ",")
	}
	if *tunnelHost != "" {
		cfg.Tunnel = *tunnelHost
	}
	if *tunnelKeyFlag != "" {
		cfg.TunnelKey = *tunnelKeyFlag
	}
	if *tunnelBindFlag != "" && *tunnelBindFlag != "127.0.0.1" {
		cfg.TunnelBind = *tunnelBindFlag
	}
	if *tunnelRemotePortFlag != "" && *tunnelRemotePortFlag != "8022" {
		cfg.TunnelRemotePort = *tunnelRemotePortFlag
	}
	if *noGuiFlag {
		cfg.NoGUI = true
	}
	if *noFunFlag {
		cfg.NoFun = true
	}
	if *fullScreen {
		cfg.FullScreen = true
	}
	if *debugUIFlag {
		cfg.DebugUI = true
	}
	if *liteAnimationsFlag {
		cfg.LiteAnimations = true
	}
	if *widthFlag != 0 {
		cfg.Width = *widthFlag
	}
	if *heightFlag != 0 {
		cfg.Height = *heightFlag
	}
	if *logLevelFlag != "" {
		cfg.LogLevel = *logLevelFlag
	}

	if *pinResetFlag != "" {
		cfg.PinReset = *pinResetFlag
	}

	if *rateLimitWindowFlag != 0 {
		cfg.RateLimitWindow = *rateLimitWindowFlag
	}
	if *rateLimitMaxFlag != 0 {
		cfg.RateLimitMax = *rateLimitMaxFlag
	}
	if *rateLimitBanFlag != 0 {
		cfg.RateLimitBan = *rateLimitBanFlag
	}
	if *idleTimeoutFlag != 0 {
		cfg.IdleTimeout = *idleTimeoutFlag
	}

	if *exportFormatFlag != "" {
		cfg.ExportFormat = *exportFormatFlag
	}
	if *exportPathFlag != "" {
		cfg.ExportPath = *exportPathFlag
	}
	if *exportTypesFlag != "" {
		cfg.ExportTypes = strings.Split(*exportTypesFlag, ",")
	}

	if *leaderboardWebhookURLFlag != "" {
		if cfg.Webhooks == nil {
			cfg.Webhooks = &Webhooks{}
		}
		if cfg.Webhooks.Leaderboard == nil {
			cfg.Webhooks.Leaderboard = &LeaderboardWebhook{}
		}
		cfg.Webhooks.Leaderboard.URL = *leaderboardWebhookURLFlag
	}
	if *leaderboardWebhookHeartbeatFlag != 0 {
		if cfg.Webhooks == nil {
			cfg.Webhooks = &Webhooks{}
		}
		if cfg.Webhooks.Leaderboard == nil {
			cfg.Webhooks.Leaderboard = &LeaderboardWebhook{}
		}
		cfg.Webhooks.Leaderboard.HeartbeatSeconds = *leaderboardWebhookHeartbeatFlag
	}

	Active = &cfg
	return Active, cfg.PinReset, nil
}

func merge(dst *Config, src *Config) {
	if len(src.SSHPorts) > 0 {
		dst.SSHPorts = src.SSHPorts
	}
	if src.Tunnel != "" {
		dst.Tunnel = src.Tunnel
	}
	if src.TunnelKey != "" {
		dst.TunnelKey = src.TunnelKey
	}
	if src.TunnelBind != "" {
		dst.TunnelBind = src.TunnelBind
	}
	if src.TunnelRemotePort != "" {
		dst.TunnelRemotePort = src.TunnelRemotePort
	}
	if src.NoGUI {
		dst.NoGUI = true
	}
	if src.NoFun {
		dst.NoFun = true
	}
	if src.FullScreen {
		dst.FullScreen = true
	}
	if src.DebugUI {
		dst.DebugUI = true
	}
	if src.LiteAnimations {
		dst.LiteAnimations = true
	}
	if src.Width != 0 {
		dst.Width = src.Width
	}
	if src.Height != 0 {
		dst.Height = src.Height
	}
	if src.LogLevel != "" {
		dst.LogLevel = src.LogLevel
	}
	if src.Filesystem != nil {
		dst.Filesystem = src.Filesystem
	}
	if src.Tasks != nil {
		dst.Tasks = src.Tasks
	}
	if src.RateLimitWindow != 0 {
		dst.RateLimitWindow = src.RateLimitWindow
	}
	if src.RateLimitMax != 0 {
		dst.RateLimitMax = src.RateLimitMax
	}
	if src.RateLimitBan != 0 {
		dst.RateLimitBan = src.RateLimitBan
	}
	if src.IdleTimeout != 0 {
		dst.IdleTimeout = src.IdleTimeout
	}
	if src.ExportFormat != "" {
		dst.ExportFormat = src.ExportFormat
	}
	if src.ExportPath != "" {
		dst.ExportPath = src.ExportPath
	}
	if len(src.ExportTypes) > 0 {
		dst.ExportTypes = src.ExportTypes
	}
	if len(src.CurlResponses) > 0 {
		dst.CurlResponses = src.CurlResponses
	}
	if len(src.NmapHosts) > 0 {
		dst.NmapHosts = src.NmapHosts
	}
	if len(src.LeaderboardExcludedUsers) > 0 {
		dst.LeaderboardExcludedUsers = src.LeaderboardExcludedUsers
	}
	if src.Webhooks != nil {
		if dst.Webhooks == nil {
			dst.Webhooks = &Webhooks{}
		}
		if src.Webhooks.Leaderboard != nil {
			if dst.Webhooks.Leaderboard == nil {
				dst.Webhooks.Leaderboard = &LeaderboardWebhook{}
			}
			lb := src.Webhooks.Leaderboard
			dlb := dst.Webhooks.Leaderboard
			if lb.URL != "" {
				dlb.URL = lb.URL
			}
			if lb.Limit != 0 {
				dlb.Limit = lb.Limit
			}
			if lb.HeartbeatSeconds != 0 {
				dlb.HeartbeatSeconds = lb.HeartbeatSeconds
			}
			if lb.TimeoutSeconds != 0 {
				dlb.TimeoutSeconds = lb.TimeoutSeconds
			}
		}
	}
}
