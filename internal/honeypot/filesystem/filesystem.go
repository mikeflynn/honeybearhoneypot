package filesystem

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
	"github.com/mikeflynn/honeybearhoneypot/internal/honeypot/confetti"
	"github.com/mikeflynn/honeybearhoneypot/internal/honeypot/ctf"
	"github.com/mikeflynn/honeybearhoneypot/internal/honeypot/embedded"
	"github.com/mikeflynn/honeybearhoneypot/internal/honeypot/matrix"
)

var (
	SystemRoot *Node
	SystemPath []string
	HomeDir    *Node
)

type (
	FileContentsMsg    []byte
	OutputMsg          string
	ClearOutputMsg     string
	HistoryListMsg     string
	SetRunningCmd      string
	ListActiveUsersMsg string
	ChangeDirMsg       struct {
		Path   string
		Node   *Node
		Silent bool
	}
	SetEnvMsg struct {
		Key   string
		Value string
	}
	UnsetEnvMsg string
	TickMsg     time.Time
)

func newDirectory(path string, children ...*Node) *Node {
	parts := strings.Split(path, "/")
	return &Node{
		Name:      parts[len(parts)-1],
		Path:      path,
		Owner:     "root",
		Group:     "root",
		Mode:      0755,
		Directory: true,
		Children:  children,
	}
}

func newFile(path string, content []byte, mode int) *Node {
	parts := strings.Split(path, "/")
	return &Node{
		Name:      parts[len(parts)-1],
		Path:      path,
		Owner:     "root",
		Group:     "root",
		Directory: false,
		Content:   func() []byte { return content },
		Mode:      mode,
	}
}

func Initialize() {
	SystemPath = []string{
		"/usr/bin/",
	}

	homeFile := func(path string, content []byte, mode int) *Node {
		n := newFile(path, content, mode)
		n.Owner = "you"
		n.Group = "default"
		return n
	}

	homeDir := func(path string, children ...*Node) *Node {
		n := newDirectory(path, children...)
		n.Owner = "you"
		n.Group = "default"
		return n
	}

	awsCredentials := []byte(`[default]
aws_access_key_id = AKIA4HARDHATFOZZIE99
aws_secret_access_key = h0n3yB34r/H0n3yP0t+W3st2HardhatLinuxKey
region = us-west-2

[hardhat-prod]
aws_access_key_id = AKIA4HARDHATPRODBEAR1
aws_secret_access_key = pr0dB34rP4ws/D0NotC0mmit+ToTheR3p0Pls
region = us-east-1
`)

	idRsa := []byte(`-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAABlwAAAAdzc2gtcn
NhAAAAAwEAAQAAAYEAyH0n3yB3aR/Pl4YsH4rdH4tF0zZ13L1nuxAtT4ckERsB3aRSay5n
fozzieFoZZi3K3yD0NotUs3ThisAnyWh3reItIsAH0n3yp0tF4k3Pr1v4t3K3yF0rTh3B3
4rTh4tWat3rTh3HardhatLinuxBucketAndStaresAtY0uThr0ughTh3WindowAtNight
N0PrivateKeyTh4tStartsWithB3arShouldB3Tru3stedAndYouSh0uldHaveKn0wnTh
4tBy NowR34lly+Th1sIsAH0n3yp0tDontW4st3Y0urT1m3TryingT0Cr4ckTh1sK3y
AAAAAwEAAQAAAYBhardh4tFozz13B34rB4itK3yPl4nt3dF0rH0n3yp0tF1sh1ngAAAA
-----END OPENSSH PRIVATE KEY-----
`)

	idRsaPub := []byte("ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQDIfSffIHdpH8+XhiwfivOUrt6sf3hH36ofozzieKey4HardhatLinuxBearBaitH0n3yP0tF4k3Pub1icK3yD0NotTrust you@hardhat\n")

	authorizedKeys := []byte(`# Added by config-mgmt 2025-11-04
ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQDfozzieAdminH0n3yB34rR3m0t34cc3ssK3yPl4nt3dByH4rdh4tInfr4Pl34s3DontF1shM3 admin@hardhat-bastion
ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIH0n3yp0tBe4rB41tEd25519FozzieKeyJustB41t deploy@ci.hardhat.local
`)

	knownHosts := []byte(`hardhat-bastion.internal,10.42.0.7 ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQDhardh4tB4st10nHostK3yF0zz13B34rH0n3yp0tF4k3
git.hardhat.local,10.42.0.21 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGitH4rdh4tL0c4lFozzieEd25519H0stK3yB41t
github.com,140.82.112.4 ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQGitHubLooKsR34lButTh1sI5StillBaitFromAH0n3yp0t
|1|fozzieHASH=|fozzieMACHASH= ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQHashedHostNobodyW1llKn0wWh1chB34rTh1sIs
`)

	HomeDir = &Node{
		Name:      "you",
		Path:      "/home/you",
		Directory: true,
		Children: []*Node{
			{
				Name:      "patch.md",
				Path:      "/home/you/patch.md",
				Directory: false,
				Owner:     "you",
				Group:     "default",
				Mode:      0644,
				Content: func() []byte {
					//return []byte("This is a note.")

					fileData, err := embedded.Files.ReadFile("patch.md")
					if err != nil {
						return FileContentsMsg(fmt.Sprintf("\n%s: Error reading file.\n", err))
					}

					return fileData
				},
			},
			homeDir("/home/you/.ssh",
				homeFile("/home/you/.ssh/id_rsa", idRsa, 0600),
				homeFile("/home/you/.ssh/id_rsa.pub", idRsaPub, 0644),
				homeFile("/home/you/.ssh/authorized_keys", authorizedKeys, 0600),
				homeFile("/home/you/.ssh/known_hosts", knownHosts, 0644),
			),
			homeDir("/home/you/.aws",
				homeFile("/home/you/.aws/credentials", awsCredentials, 0600),
			),
		},
		Owner: "you",
		Group: "default",
	}

	catHelp := "Usage: cat [FILE]\n Displays the contents of a file."

	SystemRoot = &Node{
		Name:      "",
		Path:      "/",
		Directory: true,
		Children: []*Node{
			newDirectory("/opt"),
			newDirectory("/root"),
			newDirectory("/var"),
			newDirectory("/tmp"),
			newDirectory(
				"/etc",
				newFile(
					"/etc/os-release",
					[]byte("PRETTY_NAME=\"Hardhat Linux\"\nNAME=\"Hardhat Linux\"\nID=hardhat\nID_LIKE=debian\nVERSION_ID=\"1.0\"\nVERSION=\"1.0\"\nVERSION_CODENAME=\"fozzie\"\n"),
					0644,
				),
				newFile(
					"/etc/passwd",
					[]byte("root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin\nbin:x:2:2:bin:/bin:/usr/sbin/nologin\nsys:x:3:3:sys:/dev:/usr/sbin/nologin\nsync:x:4:65534:sync:/bin:/bin/sync\ngames:x:5:60:games:/usr/games:/usr/sbin/nologin\nman:x:6:12:man:/var/cache/man:/usr/sbin/nologin\nlp:x:7:7:lp:/var/spool/lpd:/usr/sbin/nologin\nmail:x:8:8:mail:/var/mail:/usr/sbin/nologin\nnews:x:9:9:news:/var/spool/news:/usr/sbin/nologin\nuucp:x:10:10:uucp:/var/spool/uucp:/usr/sbin/nologin\nproxy:x:13:13:proxy:/bin:/usr/sbin/nologin\nwww-data:x:33:33:www-data:/var/www:/usr/sbin/nologin\nbackup:x:34:34:backup:/var/backups:/usr/sbin/nologin\nlist:x:38:38:Mailing List Manager:/var/list:/usr/sbin/nologin\nirc:x:39:39:ircd:/var/run/ircd:/usr/sbin/nologin\ngnats:x:41:41:Gnats Bug-Reporting System (admin):/var/lib/gnats:/usr/sbin/nologin\nnobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin\nsystemd-network:x:100:102:systemd Network Management,,,:/run/systemd/netif:/usr/sbin/nologin\nsystemd-resolve:x:101:103:systemd Resolver,,,:/run/systemd/resolve:/usr/sbin/nologin\nsystemd-timesync:x:102:104:systemd Time Synchronization,,,:/run/systemd/timesync:/usr/sbin/nologin\nmessagebus:x:103:106::/nonexistent:/usr/sbin/nologin\nsyslog:x:104:110::/home/syslog:/usr/sbin/nologin\n_apt:x:105:65534::/nonexistent:/usr/sbin/nologin\ntss:x:106:111:TPM software stack,,,:/var/lib/tpm:/bin/false\nuuidd:x:107:112::/run/uuidd:/usr/sbin/nologin\ntcpdump:x:108:113::/nonexistent:/usr/sbin/nologin\nyou:x:1000:1000:you,,,:/home/you:/bin/bash\nsshd:x:109:65534::/run/sshd:/usr/sbin/nologin\n"),
					0644,
				),
				newFile(
					"/etc/shadow",
					[]byte("root:$6$nS6O/V.g$vK7D8Z5p8E6n6Z2J7/4f7E6R7v6W7k7m7z7x7c7v7b7n7m7/.1:19000:0:99999:7:::\ndaemon:*:18774:0:99999:7:::\nbin:*:18774:0:99999:7:::\nsys:*:18774:0:99999:7:::\nsync:*:18774:0:99999:7:::\ngames:*:18774:0:99999:7:::\nman:*:18774:0:99999:7:::\nlp:*:18774:0:99999:7:::\nmail:*:18774:0:99999:7:::\nnews:*:18774:0:99999:7:::\nuucp:*:18774:0:99999:7:::\nproxy:*:18774:0:99999:7:::\nwww-data:*:18774:0:99999:7:::\nbackup:*:18774:0:99999:7:::\nlist:*:18774:0:99999:7:::\nirc:*:18774:0:99999:7:::\ngnats:*:18774:0:99999:7:::\nnobody:*:18774:0:99999:7:::\nsystemd-network:*:18774:0:99999:7:::\nsystemd-resolve:*:18774:0:99999:7:::\nsystemd-timesync:*:18774:0:99999:7:::\nmessagebus:*:18774:0:99999:7:::\nsyslog:*:18774:0:99999:7:::\n_apt:*:18774:0:99999:7:::\ntss:*:18774:0:99999:7:::\nuuidd:*:18774:0:99999:7:::\ntcpdump:*:18774:0:99999:7:::\nyou:$6$vK7D8Z5p$nS6O/V.g8E6n6Z2J7/4f7E6R7v6W7k7m7z7x7c7v7b7n7m7/.1:19000:0:99999:7:::\nsshd:*:18774:0:99999:7:::\n"),
					0600,
				),
			),
			{
				Name:      "usr",
				Path:      "/usr",
				Directory: true,
				Children: []*Node{
					{
						Name:      "bin",
						Path:      "/usr/bin",
						Directory: true,
						Children: []*Node{
							{
								Name:      "ls",
								Path:      "/usr/bin/ls",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: ls [OPTION]... [FILE]...\n List information about the FILEs (the current directory by default).",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmd := tea.Cmd(func() tea.Msg {
										output := ""
										separater := "\t"
										targetPath := "."
										showHidden := false

										if len(params) > 0 {
											for _, param := range params {
												if strings.HasPrefix(param, "-") {
													if strings.Contains(param, "l") {
														separater = "\n"
													}

													if strings.Contains(param, "a") {
														showHidden = true
													}
												} else {
													targetPath = param
												}
											}
										}

										targetNode, err := GetNodeByPath(dir, targetPath)
										if err != nil {
											return OutputMsg("ls: cannot access '" + targetPath + "': No such file or directory")
										}

										if targetNode.IsDirectory() && len(targetNode.Children) > 0 {
											for _, child := range targetNode.Children {
												if child.IsCloaked() {
													continue
												}

												if !showHidden && strings.HasPrefix(child.Name, ".") {
													continue
												}

												output += child.Name + separater
											}
										}

										return OutputMsg(output)
									})

									return &cmd
								},
							},
							{
								Name:      "w",
								Path:      "/usr/bin/w",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "w - Show who is logged on and what they are doing.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmd := tea.Cmd(func() tea.Msg {
										return ListActiveUsersMsg("")
									})

									return &cmd
								},
							},
							{
								Name:      "clear",
								Path:      "/usr/bin/clear",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: clear\n Clear the terminal screen.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									var cmd tea.Cmd
									cmd = func() tea.Msg {
										return ClearOutputMsg("")
									}

									return &cmd
								},
							},
							{
								Name:      "bearsay",
								Path:      "/usr/bin/bearsay",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: bearsay [STRING]...\nDisplay a bear saying the STRING(s).",
								Exec:      bearSayExec,
							},
							{
								Name:      "neofetch",
								Path:      "/usr/bin/neofetch",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: neofetch\n Display system information.",
								Exec:      neofetchExec,
							},
							{
								Name:      "cowsay",
								Path:      "/usr/bin/cowsay",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: cowsay [STRING]...\nDisplay a bear (yes, a bear) saying the STRING(s).",
								Exec:      bearSayExec,
							},
							{
								Name:      "echo",
								Path:      "/usr/bin/echo",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: echo [SHORT-OPTION]... [STRING]...\nEcho the STRING(s) to standard output.\n\n  -n     do not output the trailing newline\n  -e     enable interpretation of backslash escapes\n  -E     disable interpretation of backslash escapes (default)",
								Exec:      echoExec,
							},
							{
								Name:      "ping",
								Path:      "/usr/bin/ping",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: ping\n Send a ping, get a pong.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									var cmd tea.Cmd
									cmd = func() tea.Msg {
										return OutputMsg("Pong!")
									}

									return &cmd
								},
							},
							{
								Name:      "curl",
								Path:      "/usr/bin/curl",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: curl [options] <url>\n Transfer a URL.",
								Exec:      curlExec,
							},
							{
								Name:      "nmap",
								Path:      "/usr/bin/nmap",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: nmap [Scan Type(s)] [Options] {target specification}",
								Exec:      nmapExec,
							},
							{
								Name:      "ip",
								Path:      "/usr/bin/ip",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: ip [ OPTIONS ] OBJECT { COMMAND | help }",
								Exec:      ipExec,
							},
							{
								Name:      "man",
								Path:      "/usr/bin/man",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: man [COMMAND]\n Display the manual page for a command.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									var cmd tea.Cmd
									cmd = func() tea.Msg {
										return OutputMsg("No man. Just use -h or --help on the command you want to learn about.")
									}

									return &cmd
								},
							},
							{
								Name:      "help",
								Path:      "/usr/bin/help",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: help\n Display this help text.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmds := []tea.Cmd{}
									cmds = append(cmds, tea.Cmd(func() tea.Msg {
										return SetRunningCmd("vi")
									}))

									cmds = append(cmds, tea.Cmd(func() tea.Msg {
										helpText, err := embedded.Files.ReadFile("help.txt")
										if err != nil {
											helpText = []byte("\nError reading file.\n")
										}

										return FileContentsMsg(helpText)
									}))

									batch := tea.Batch(cmds...)
									return &batch
								},
							},
							{
								Name:      "pwd",
								Path:      "/usr/bin/pwd",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: pwd\n Print the name of the current working directory.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmd := tea.Cmd(func() tea.Msg {
										return OutputMsg(dir.Path)
									})

									return &cmd
								},
							},
							{
								Name:      "id",
								Path:      "/usr/bin/id",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: id [OPTION]... [USER]...\n Print user and group information for each specified USER, or (when USER omitted) for the current user.",
								Exec:      idExec,
							},
							{
								Name:      "ps",
								Path:      "/usr/bin/ps",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: ps [options]\n Report a snapshot of the current processes.",
								Exec:      psExec,
							},
							{
								Name:      "env",
								Path:      "/usr/bin/env",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: env [OPTION]... [-] [NAME=VALUE]... [COMMAND [ARG]...]\n Set each NAME to VALUE in the environment and run COMMAND.",
								Exec:      envExec,
							},
							{
								Name:      "export",
								Path:      "/usr/bin/export",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: export [NAME[=VALUE]]...\n Set export attribute for shell variables.",
								Exec:      exportExec,
							},
							{
								Name:      "unset",
								Path:      "/usr/bin/unset",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: unset [NAME]...\n Unset values and attributes of shell variables.",
								Exec:      unsetExec,
							},
							{
								Name:      "netstat",
								Path:      "/usr/bin/netstat",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: netstat [address_family_options] [--tcp|-t] [--udp|-u] [--udplite|-U] [--sctp|-S] [--raw|-w] [--l2cap|-2] [--rfcomm|-f] [--all|-a] [--numeric|-n] [--numeric-hosts] [--numeric-ports] [--numeric-users] [--symbolic|-N] [--extend|-e[--extend|-e]] [--timers|-o] [--program|-p] [--verbose|-v] [--continuous|-c] [--wide|-W]\n netstat - Print network connections, routing tables, interface statistics, masquerade connections, and multicast memberships",
								Exec:      netstatExec,
							},
							{
								Name:      "whoami",
								Path:      "/usr/bin/whoami",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: whoami\n Print the user name associated with the current effective user ID.",
								Exec:      whoamiExec,
							},
							{
								Name:      "sudo",
								Path:      "/usr/bin/sudo",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: sudo [command]\n Execute a command as another user.",
								Exec:      sudoExec,
							},
							{
								Name:      "history",
								Path:      "/usr/bin/history",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: history\n Display the command history.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmd := tea.Cmd(func() tea.Msg {
										return HistoryListMsg("")
									})

									return &cmd
								},
							},
							{
								Name:      "cat",
								Path:      "/usr/bin/cat",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								Exec:      catExec,
								HelpText:  catHelp,
							},
							{
								Name:      "less",
								Path:      "/usr/bin/less",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								Exec:      viExec,
								HelpText:  catHelp,
							},
							{
								Name:      "more",
								Path:      "/usr/bin/more",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								Exec:      viExec,
								HelpText:  catHelp,
							},
							{
								Name:      "vi",
								Path:      "/usr/bin/vi",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								Exec:      viExec,
								HelpText:  "Usage: vi [file]\n A read-only fake vi editor. Use :q or ctrl+c to exit.",
							},
							{
								Name:      "celebrate",
								Path:      "/usr/bin/celebrate",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								Fun:       true,
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmds := []tea.Cmd{}
									cmds = append(cmds, tea.Cmd(func() tea.Msg {
										return SetRunningCmd("confetti")
									}))

									// Start the confetti animation after a short delay for the previous command to finish.
									cmds = append(cmds, tea.Cmd(func() tea.Msg {
										time.Sleep(time.Millisecond * 100)
										return confetti.Burst()
									}))

									// Reset the running command after the confetti has finished.
									cmds = append(cmds, tea.Cmd(func() tea.Msg {
										time.Sleep(time.Second * 4)
										return SetRunningCmd("")
									}))

									batch := tea.Batch(cmds...)
									return &batch
								},
							},
							{
								Name:      "matrix",
								Path:      "/usr/bin/matrix",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Fun:       true,
								Mode:      0711,
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmds := []tea.Cmd{}
									cmds = append(cmds, tea.Cmd(func() tea.Msg {
										return SetRunningCmd("matrix")
									}))

									cmds = append(cmds, tea.Cmd(func() tea.Msg {
										time.Sleep(time.Millisecond * 100)
										return matrix.Start()
									}))

									batch := tea.Batch(cmds...)
									return &batch
								},
							},
							{
								Name:      "ctf",
								Path:      "/usr/bin/ctf",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Fun:       true,
								Mode:      0711,
								HelpText:  "Play the Honey Bear Honey Pot Capture the Flag (CTF) game. flag{hbhphh_ctf} is a flag to get you started.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmds := []tea.Cmd{}
									cmds = append(cmds, tea.Cmd(func() tea.Msg { return SetRunningCmd("ctf") }))
									cmds = append(cmds, tea.Cmd(func() tea.Msg {
										time.Sleep(time.Millisecond * 100)
										return ctf.Start()
									}))
									batch := tea.Batch(cmds...)
									return &batch
								},
							},
							{
								Name:      "leaderboard",
								Path:      "/usr/bin/leaderboard",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Fun:       true,
								Mode:      0711,
								HelpText:  "Show CTF leaderboard. Usage: leaderboard [rows] (default 10, max 50)",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									var cmd tea.Cmd
									cmd = func() tea.Msg {
										board, err := entity.Leaderboard(leaderboardLimit(params))
										if err != nil {
											return OutputMsg(err.Error())
										}

										title := lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Bold(true)
										nameStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("12"))
										ptsStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("11"))

										lines := []string{title.Render("Honey Bear Honey Pot CTF Leaderboard")}
										for i, u := range board {
											col := "10"
											switch i {
											case 0:
												col = "220"
											case 1:
												col = "250"
											case 2:
												col = "166"
											}
											rank := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true)
											line := fmt.Sprintf("%s %s - %s",
												rank.Render(fmt.Sprintf("%2d.", i+1)),
												nameStyle.Render(u.Username),
												ptsStyle.Render(fmt.Sprintf("%d pts", u.Points)))
											lines = append(lines, line)
										}

										content := lipgloss.JoinVertical(lipgloss.Left, lines...)
										box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 2)
										return OutputMsg(box.Render(content))
									}

									return &cmd
								},
							},
							{
								Name:      "cd",
								Path:      "/usr/bin/cd",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: cd [DIRECTORY]\n Change the shell working directory.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									var cmd tea.Cmd
									cmd = func() tea.Msg {
										if len(params) == 0 {
											params = []string{"/home/you"}
										}

										newPath := params[0]
										newNode, err := GetNodeByPath(dir, newPath)
										if err != nil {
											return OutputMsg(err.Error())
										}

										if !newNode.Directory {
											return OutputMsg(fmt.Sprintf("-bash: cd: %s: Not a directory", newPath))
										}

										return ChangeDirMsg{
											Path: newPath,
											Node: newNode,
										}
									}

									return &cmd
								},
							},
							{
								Name:      "uname",
								Path:      "/usr/bin/uname",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "Usage: uname [OPTION]...\n Print system information.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									s := "Linux"
									n := "Hardhat"
									r := "6.22.0-81-generic"
									v := "#148-HardHat SMP Fri Mar 14 19:05:48 UTC 2025"
									m := "x86_64"
									o := "Hardhat Linux"
									output := []string{}

									if len(params) == 0 {
										output = append(output, o)
									} else {
										for _, param := range params {
											switch param {
											case "-a":
												output = append(output, fmt.Sprintf("%s %s %s %s %s %s", s, n, r, v, m, o))
											case "-s":
												output = append(output, s)
											case "-n":
												output = append(output, n)
											case "-r":
												output = append(output, r)
											case "-v":
												output = append(output, v)
											case "-m", "-p", "-i":
												output = append(output, m)
											case "-o":
												output = append(output, o)
											default:
												output = []string{fmt.Sprintf("uname: invalid option -- '%s'", param)}
											}
										}
									}

									cmd := tea.Cmd(func() tea.Msg {
										return OutputMsg(strings.Join(output, " "))
									})

									return &cmd
								},
							},
							{
								Name:      "lsb_release",
								Path:      "/usr/bin/lsb_release",
								Directory: false,
								Owner:     "root",
								Group:     "root",
								Mode:      0711,
								HelpText:  "w - Show who is logged on and what they are doing.",
								Exec: func(dir *Node, params []string, user, group string, env map[string]string) *tea.Cmd {
									cmd := tea.Cmd(func() tea.Msg {
										if len(params) == 0 {
											return OutputMsg("No LSB modules are available.")
										}

										for _, param := range params {
											switch param {
											case "-a":
												return OutputMsg("Distributor ID: Hardhat\nDescription: Hardhat Linux 1.0\nRelease: 1.0\nCodename: hardhat")
											case "-d":
												return OutputMsg("Description: Hardhat Linux 1.0")
											case "-r":
												return OutputMsg("Release: 1.0")
											case "-c":
												return OutputMsg("Codename: hardhat")
											case "-i":
												return OutputMsg("Distributor ID: Hardhat")
											case "-s":
												return OutputMsg("Hardhat")
											case "-v":
												return OutputMsg("Hardhat Linux 1.0")
											default:
												return OutputMsg("lsb_release: invalid option -- '" + param + "'")
											}
										}

										return OutputMsg("lsb_release: no options provided")
									})

									return &cmd
								},
							},
						},
						Owner: "root",
						Group: "root",
					},
					{
						Name:      "local",
						Path:      "/usr/local",
						Directory: true,
						Children:  []*Node{},
						Owner:     "root",
						Group:     "root",
					},
				},
				Owner: "root",
				Group: "root",
			},
			{
				Name:      "home",
				Path:      "/home",
				Directory: true,
				Children: []*Node{
					HomeDir,
				},
				Owner: "root",
				Group: "root",
			},
		},
		Owner: "root",
		Group: "root",
	}

	applyAdditionalNodes()
}

const (
	leaderboardDefaultRows = 10
	leaderboardMaxRows     = 50
)

// leaderboardLimit parses the optional row count for the leaderboard command.
// Missing, non-numeric, or non-positive values use the default (SQLite treats a
// negative LIMIT as unlimited); values above the max are clamped so output stays
// readable on one screen and the query stays bounded.
func leaderboardLimit(params []string) int {
	if len(params) == 0 {
		return leaderboardDefaultRows
	}
	v, err := strconv.Atoi(params[0])
	if err != nil || v < 1 {
		return leaderboardDefaultRows
	}
	return min(v, leaderboardMaxRows)
}

// AllDirectories returns every directory node reachable from the system root
// via a breadth-first walk, skipping cloaked nodes.
func AllDirectories() []*Node {
	root := GetRoot()
	if root == nil {
		return nil
	}
	var out []*Node
	queue := []*Node{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if n == nil || n.IsCloaked() || !n.IsDirectory() {
			continue
		}
		out = append(out, n)
		for _, child := range n.Children {
			if child != nil && child.IsDirectory() {
				queue = append(queue, child)
			}
		}
	}
	return out
}
