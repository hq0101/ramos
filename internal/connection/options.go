package connection

import (
	"fmt"
	"net"
	"strings"

	"github.com/cockroachdb/errors"
)

type SerialOptions struct {
	Device      string `json:"device"`
	BaudRate    int    `json:"baudRate"`
	DataBits    int    `json:"dataBits"`
	StopBits    string `json:"stopBits"`
	Parity      string `json:"parity"`
	FlowControl string `json:"flowControl"`
}

type Tunnel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	BindHost   string `json:"bindHost"`
	BindPort   int    `json:"bindPort"`
	TargetHost string `json:"targetHost"`
	TargetPort int    `json:"targetPort"`
}

// Options is the non-secret extension stored alongside a connection profile.
type TermOptions struct {
	FontSize    int     `json:"fontSize,omitempty"`
	FontFamily  string  `json:"fontFamily,omitempty"`
	LineHeight  float64 `json:"lineHeight,omitempty"`
	CursorStyle string  `json:"cursorStyle,omitempty"`
	CursorBlink *bool   `json:"cursorBlink,omitempty"`
	Scrollback  int     `json:"scrollback,omitempty"`
}

type Options struct {
	Serial        *SerialOptions `json:"serial,omitempty"`
	JumpProfileID string         `json:"jumpProfileID,omitempty"`
	Tunnels       []Tunnel       `json:"tunnels,omitempty"`
	FTPSMode      string         `json:"ftpsMode,omitempty"`
	Note          string         `json:"note,omitempty"`
	Term          *TermOptions   `json:"term,omitempty"`
}

func (p Input) Options() Options { return Options{p.Serial, p.JumpProfileID, p.Tunnels, p.FTPSMode, p.Note, p.Term} }
func (p *Input) SetOptions(o Options) {
	p.Serial, p.JumpProfileID, p.Tunnels, p.FTPSMode, p.Note, p.Term = o.Serial, o.JumpProfileID, o.Tunnels, o.FTPSMode, o.Note, o.Term
}

func normalizeOptions(p *Input) error {
	if p.Protocol == Serial {
		if p.Serial == nil {
			return errors.New("Select a serial device")
		}
		serial := *p.Serial
		p.Serial = &serial // normalization never mutates a running profile snapshot.
		serial.Device = strings.TrimSpace(serial.Device)
		if serial.Device == "" || !validText(serial.Device, 512) {
			return errors.New("The serial device path is invalid")
		}
		// Accept only serial device names, never a regular filesystem path.
		device := strings.TrimPrefix(strings.ToUpper(serial.Device), `\\.\`)
		windows := strings.HasPrefix(device, "COM") && len(device) > 3
		if windows {
			for _, ch := range device[3:] {
				if ch < '0' || ch > '9' {
					windows = false
					break
				}
			}
		}
		unix := strings.HasPrefix(serial.Device, "/dev/") && !strings.Contains(serial.Device, "..") && !strings.Contains(serial.Device, "\\")
		if !windows && !unix {
			return errors.New("The serial device must be a COM port or a device path under /dev/")
		}
		if serial.BaudRate == 0 {
			serial.BaudRate = 115200
		}
		if serial.DataBits == 0 {
			serial.DataBits = 8
		}
		if serial.StopBits == "" {
			serial.StopBits = "1"
		}
		if serial.Parity == "" {
			serial.Parity = "none"
		}
		if serial.FlowControl == "" {
			serial.FlowControl = "none"
		}
		if serial.BaudRate < 50 || serial.BaudRate > 4000000 {
			return errors.New("The baud rate must be between 50 and 4000000 and supported by the device")
		}
		if serial.DataBits < 5 || serial.DataBits > 8 {
			return errors.New("Serial data bits must be 5-8")
		}
		if serial.StopBits != "1" && serial.StopBits != "1.5" && serial.StopBits != "2" {
			return errors.New("Invalid serial stop bits")
		}
		switch serial.Parity {
		case "none", "odd", "even", "mark", "space":
		default:
			return errors.New("Invalid serial parity")
		}
		if serial.FlowControl != "none" {
			return errors.New("The current serial adapter only supports no flow control")
		}
		p.Host, p.Port = serial.Device, 0
		p.Username, p.Domain = "", ""
		p.DesktopWidth, p.DesktopHeight = 0, 0
		p.JumpProfileID, p.Tunnels, p.FTPSMode = "", nil, ""
		return nil
	}
	p.Serial = nil
	if p.Protocol != SSH && p.Protocol != SFTP {
		p.JumpProfileID = ""
		p.Tunnels = nil
	}
	if p.Protocol != SSH {
		p.Tunnels = nil
	}
	p.JumpProfileID = strings.TrimSpace(p.JumpProfileID)
	if !validText(p.JumpProfileID, 80) {
		return errors.New("The jump session ID is invalid")
	}
	if p.JumpProfileID != "" && p.JumpProfileID == p.ID {
		return errors.New("A session cannot use itself as a jump")
	}
	if len(p.Tunnels) > 8 {
		return errors.New("At most 8 tunnels can be configured per SSH session")
	}
	p.Tunnels = append([]Tunnel(nil), p.Tunnels...)
	ids, binds := map[string]bool{}, map[string]bool{}
	for i := range p.Tunnels {
		t := &p.Tunnels[i]
		t.ID, t.Name = strings.TrimSpace(t.ID), strings.TrimSpace(t.Name)
		if t.ID == "" {
			t.ID = fmt.Sprintf("tunnel-%d", i+1)
		}
		if !validText(t.ID, 80) || !validText(t.Name, 80) || ids[t.ID] {
			return errors.New("The tunnel name or ID is invalid; IDs must be unique")
		}
		ids[t.ID] = true
		switch t.Kind {
		case "local", "remote", "dynamic":
		default:
			return errors.New("Unsupported tunnel type")
		}
		t.BindHost = strings.TrimSpace(t.BindHost)
		if t.BindHost == "" || t.BindHost == "localhost" {
			t.BindHost = "127.0.0.1"
		}
		ip := net.ParseIP(t.BindHost)
		if ip == nil || !ip.IsLoopback() {
			return errors.New("Tunnels may only listen on loopback addresses (127.0.0.1 or ::1)")
		}
		t.BindHost = ip.String()
		if t.BindPort < 1 || t.BindPort > 65535 {
			return errors.New("The tunnel listen port must be between 1 and 65535")
		}
		side := "local"
		if t.Kind == "remote" {
			side = "remote"
		}
		bind := fmt.Sprintf("%s/%s:%d", side, t.BindHost, t.BindPort)
		if binds[bind] {
			return errors.New("Tunnel listen addresses and ports must be unique")
		}
		binds[bind] = true
		if t.Kind == "dynamic" {
			t.TargetHost = ""
			t.TargetPort = 0
		} else {
			t.TargetHost = strings.TrimSpace(t.TargetHost)
			if !validHost(t.TargetHost) || t.TargetPort < 1 || t.TargetPort > 65535 {
				return errors.New("The tunnel target host or port is invalid")
			}
		}
	}
	if p.Protocol == FTPS {
		if p.FTPSMode == "" {
			p.FTPSMode = "explicit"
		}
		if p.FTPSMode != "explicit" && p.FTPSMode != "implicit" {
			return errors.New("The FTPS mode must be explicit TLS or implicit TLS")
		}
	} else {
		p.FTPSMode = ""
	}
	return nil
}
