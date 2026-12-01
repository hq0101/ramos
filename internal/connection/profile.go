package connection

import (
	"github.com/cockroachdb/errors"
	"net"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Protocol string

const (
	SSH    Protocol = "SSH"
	RDP    Protocol = "RDP"
	VNC    Protocol = "VNC"
	Telnet Protocol = "Telnet"
	SFTP   Protocol = "SFTP"
	Serial Protocol = "Serial"
	FTP    Protocol = "FTP"
	FTPS   Protocol = "FTPS"
)

type ProtocolInfo struct {
	ID    Protocol `json:"id"`
	Port  int      `json:"port"`
	View  string   `json:"view"`
	Ready bool     `json:"ready"`
}

func Protocols() []ProtocolInfo {
	return []ProtocolInfo{
		{ID: SSH, Port: 22, View: "terminal", Ready: true},
		{ID: RDP, Port: 3389, View: "desktop", Ready: true},
		{ID: VNC, Port: 5900, View: "desktop", Ready: true},
		{ID: Telnet, Port: 23, View: "terminal", Ready: true},
		{ID: SFTP, Port: 22, View: "files", Ready: true},
		{ID: Serial, Port: 0, View: "terminal", Ready: true},
		{ID: FTP, Port: 21, View: "files", Ready: true},
		{ID: FTPS, Port: 21, View: "files", Ready: true},
	}
}

// Input intentionally excludes passwords, private keys and session tokens.
// Editing a profile never changes an already running session snapshot.
type Input struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Protocol      Protocol       `json:"protocol"`
	Host          string         `json:"host"`
	Port          int            `json:"port"`
	Username      string         `json:"username"`
	Domain        string         `json:"domain"`
	Group         string         `json:"group"`
	DesktopWidth  int            `json:"desktopWidth"`
	DesktopHeight int            `json:"desktopHeight"`
	Serial        *SerialOptions `json:"serial,omitempty"`
	JumpProfileID string         `json:"jumpProfileID,omitempty"`
	Tunnels       []Tunnel       `json:"tunnels,omitempty"`
	FTPSMode      string         `json:"ftpsMode,omitempty"`
	Note          string         `json:"note,omitempty"`
	Term          *TermOptions   `json:"term,omitempty"`
}

type Profile struct {
	Input
	UpdatedAt string `json:"updatedAt"`
}

func Normalize(input Input) (Input, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Host = strings.TrimSpace(input.Host)
	input.Username = strings.TrimSpace(input.Username)
	input.Domain = strings.TrimSpace(input.Domain)
	input.Group = strings.TrimSpace(input.Group)
	if !validText(input.Name, 80) || input.Name == "" {
		return input, errors.New("The connection name must be 1-80 characters")
	}
	if !validText(input.Username, 128) || !validText(input.Domain, 128) || !validText(input.Group, 80) {
		return input, errors.New("The username, domain or group contains invalid characters or is too long")
	}
	if input.Group == "" {
		input.Group = "未分组"
	}
	known := false
	for _, p := range Protocols() {
		if p.ID == input.Protocol {
			known = true
			break
		}
	}
	if !known {
		return input, errors.New("Unsupported connection protocol")
	}
	if err := normalizeOptions(&input); err != nil {
		return input, err
	}
	if input.Protocol == Serial {
		return input, nil
	}
	if input.Port < 1 || input.Port > 65535 {
		return input, errors.New("The port must be between 1 and 65535")
	}
	if strings.HasPrefix(input.Host, "[") && strings.HasSuffix(input.Host, "]") {
		input.Host = strings.TrimSuffix(strings.TrimPrefix(input.Host, "["), "]")
	}
	if !validHost(input.Host) {
		return input, errors.New("Enter a valid hostname, IPv4 or IPv6 address; enter the port separately")
	}
	if (input.Protocol == SSH || input.Protocol == SFTP || input.Protocol == RDP || input.Protocol == FTP || input.Protocol == FTPS) && input.Username == "" {
		return input, errors.New("This protocol requires a username")
	}
	if input.Protocol != RDP {
		input.Domain = ""
		input.DesktopWidth, input.DesktopHeight = 0, 0
	} else if (input.DesktopWidth != 0 || input.DesktopHeight != 0) && !ValidDesktopSize(input.DesktopWidth, input.DesktopHeight) {
		return input, errors.New("Desktop width must be 320-8192 and height 200-8192, with at most 16 million total pixels")
	}
	if input.Protocol == VNC || input.Protocol == Telnet {
		input.Username = ""
	}
	return input, nil
}

func ValidDesktopSize(width, height int) bool {
	return width >= 320 && height >= 200 && width <= 8192 && height <= 8192 && int64(width)*int64(height) <= 16000000
}

func validText(value string, max int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= max && !strings.ContainsFunc(value, unicode.IsControl)
}

func validHost(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	// ASCII DNS names only for now; international names can be entered as punycode.
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-') {
				return false
			}
		}
	}
	return true
}
