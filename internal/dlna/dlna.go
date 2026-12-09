package dlna

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	MediaRendererDeviceType = "urn:schemas-upnp-org:device:MediaRenderer:1"
	AVTransportServiceType  = "urn:schemas-upnp-org:service:AVTransport:1"
	RenderingServiceType    = "urn:schemas-upnp-org:service:RenderingControl:1"
	ssdpAddress             = "239.255.255.250:1900"
)

type DLNADevice struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Location            string `json:"location"`
	AVTransportURL      string `json:"-"`
	RenderingControlURL string `json:"-"`
}

type DLNAStatus struct {
	Connected bool        `json:"connected"`
	Device    *DLNADevice `json:"device"`
	State     string      `json:"state"`
	Position  string      `json:"position"`
	Volume    int         `json:"volume"`
	Muted     bool        `json:"muted"`
}

type Manager struct {
	mu        sync.Mutex
	client    *http.Client
	devices   map[string]*DLNADevice
	connected *DLNADevice
}

func NewManager() *Manager {
	return &Manager{
		client:  &http.Client{Timeout: 5 * time.Second},
		devices: make(map[string]*DLNADevice),
	}
}

func getDefaultManager() *Manager {
	defaultManagerOnce.Do(func() {
		defaultManager = NewManager()
	})
	return defaultManager
}

var (
	defaultManager     *Manager
	defaultManagerOnce sync.Once
)

func Discover(ctx context.Context, timeout time.Duration) ([]*DLNADevice, error) {
	return getDefaultManager().Discover(ctx, timeout)
}

var getLANIP = func() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() {
			continue
		}
		if ip4 := ipNet.IP.To4(); ip4 != nil && ip4.IsPrivate() {
			return ip4.String()
		}
	}
	return ""
}

// RewriteForLAN replaces loopback hosts with the server's LAN address so a TV can fetch the media.
func RewriteForLAN(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return rawURL
	}
	host := parsed.Hostname()
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return rawURL
	}
	lanIP := getLANIP()
	if lanIP == "" {
		return rawURL
	}
	port := parsed.Port()
	if port == "" {
		port = "80"
	}
	parsed.Host = net.JoinHostPort(lanIP, port)
	return parsed.String()
}

func Connect(id string) error { return getDefaultManager().Connect(id) }
func Disconnect()             { getDefaultManager().Disconnect() }
func LoadMedia(mediaURL, title, mimeType string) error {
	return getDefaultManager().LoadMedia(mediaURL, title, mimeType)
}
func Play() error                     { return getDefaultManager().Play() }
func Pause() error                    { return getDefaultManager().Pause() }
func Stop() error                     { return getDefaultManager().Stop() }
func Seek(seconds int) error          { return getDefaultManager().Seek(seconds) }
func SetVolume(volume int) error      { return getDefaultManager().SetVolume(volume) }
func SetMuted(muted bool) error       { return getDefaultManager().SetMuted(muted) }
func GetStatus() (*DLNAStatus, error) { return getDefaultManager().GetStatus() }

func (m *Manager) Discover(ctx context.Context, timeout time.Duration) ([]*DLNADevice, error) {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	message := strings.Join([]string{
		"M-SEARCH * HTTP/1.1",
		"HOST: " + ssdpAddress,
		`MAN: "ssdp:discover"`,
		"MX: 2",
		"ST: " + MediaRendererDeviceType,
		"", "",
	}, "\r\n")

	addr, err := net.ResolveUDPAddr("udp4", ssdpAddress)
	if err != nil {
		return nil, err
	}
	if _, err := conn.WriteToUDP([]byte(message), addr); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	_ = conn.SetReadDeadline(deadline)

	locations := make(map[string]struct{})
	buf := make([]byte, 4096)
	for {
		select {
		case <-ctx.Done():
			return m.collectDevices(locations)
		default:
		}
		if time.Now().After(deadline) {
			break
		}
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) || isTimeout(err) {
				break
			}
			break
		}
		if location := parseSSDPResponse(string(buf[:n])); location != "" {
			locations[location] = struct{}{}
		}
	}

	return m.collectDevices(locations)
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func (m *Manager) collectDevices(locations map[string]struct{}) ([]*DLNADevice, error) {
	ret := make([]*DLNADevice, 0, len(locations))
	m.mu.Lock()
	defer m.mu.Unlock()

	for location := range locations {
		device, err := m.fetchDevice(location)
		if err != nil {
			continue
		}
		m.devices[device.ID] = device
		ret = append(ret, device)
	}
	return ret, nil
}

func parseSSDPResponse(response string) string {
	lines := strings.Split(strings.ReplaceAll(response, "\r\n", "\n"), "\n")
	for _, line := range lines {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "LOCATION") {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

type deviceDescription struct {
	Device struct {
		FriendlyName string `xml:"friendlyName"`
		UDN          string `xml:"UDN"`
		ServiceList  struct {
			Services []struct {
				ServiceType string `xml:"serviceType"`
				ControlURL  string `xml:"controlURL"`
			} `xml:"service"`
		} `xml:"serviceList"`
	} `xml:"device"`
}

func (m *Manager) fetchDevice(location string) (*DLNADevice, error) {
	parsed, err := url.Parse(location)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("invalid device location")
	}
	host := parsed.Hostname()
	ip := net.ParseIP(host)
	if ip == nil || !isLocalAddress(ip) {
		return nil, errors.New("device location is not on the local network")
	}

	req, err := http.NewRequest(http.MethodGet, location, nil)
	if err != nil {
		return nil, err
	}
	res, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("device description returned %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	desc, err := parseDeviceDescription(body)
	if err != nil {
		return nil, err
	}

	device := &DLNADevice{
		ID:       desc.Device.UDN,
		Name:     desc.Device.FriendlyName,
		Location: location,
	}
	if device.ID == "" {
		device.ID = location
	}
	if device.Name == "" {
		device.Name = host
	}
	for _, service := range desc.Device.ServiceList.Services {
		controlURL := resolveURL(parsed, service.ControlURL)
		switch service.ServiceType {
		case AVTransportServiceType:
			device.AVTransportURL = controlURL
		case RenderingServiceType:
			device.RenderingControlURL = controlURL
		}
	}
	if device.AVTransportURL == "" {
		return nil, errors.New("device has no AVTransport service")
	}
	return device, nil
}

func parseDeviceDescription(body []byte) (*deviceDescription, error) {
	var desc deviceDescription
	if err := xml.Unmarshal(body, &desc); err != nil {
		return nil, err
	}
	return &desc, nil
}

func resolveURL(base *url.URL, ref string) string {
	parsed, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return base.ResolveReference(parsed).String()
}

func isLocalAddress(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func (m *Manager) Connect(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	device, ok := m.devices[id]
	if !ok {
		return errors.New("device not found")
	}
	m.connected = device
	return nil
}

func (m *Manager) Disconnect() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = nil
}

func (m *Manager) getConnected() *DLNADevice {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.connected
}

func (m *Manager) LoadMedia(mediaURL, title, mimeType string) error {
	device := m.getConnected()
	if device == nil {
		return errors.New("no device connected")
	}
	if mimeType == "" {
		mimeType = "video/mp4"
	}
	metadata := buildDIDLMetadata(mediaURL, title, mimeType)
	body := fmt.Sprintf("<InstanceID>0</InstanceID><CurrentURI>%s</CurrentURI><CurrentURIMetaData>%s</CurrentURIMetaData>",
		xmlEscape(mediaURL), xmlEscape(metadata))
	if _, err := m.soap(device, AVTransportServiceType, device.AVTransportURL, "SetAVTransportURI", body); err != nil {
		return err
	}
	_, err := m.soap(device, AVTransportServiceType, device.AVTransportURL, "Play", "<InstanceID>0</InstanceID><Speed>1</Speed>")
	return err
}

func (m *Manager) Play() error {
	return m.avAction("Play", "<InstanceID>0</InstanceID><Speed>1</Speed>")
}
func (m *Manager) Pause() error { return m.avAction("Pause", "<InstanceID>0</InstanceID>") }
func (m *Manager) Stop() error  { return m.avAction("Stop", "<InstanceID>0</InstanceID>") }
func (m *Manager) Seek(seconds int) error {
	return m.avAction("Seek", fmt.Sprintf("<InstanceID>0</InstanceID><Unit>REL_TIME</Unit><Target>%s</Target>", formatSeekTime(seconds)))
}

func (m *Manager) avAction(action, body string) error {
	device := m.getConnected()
	if device == nil {
		return errors.New("no device connected")
	}
	_, err := m.soap(device, AVTransportServiceType, device.AVTransportURL, action, body)
	return err
}

func (m *Manager) SetVolume(volume int) error {
	device := m.getConnected()
	if device == nil {
		return errors.New("no device connected")
	}
	if device.RenderingControlURL == "" {
		return errors.New("device has no volume control")
	}
	volume = max(0, min(100, volume))
	_, err := m.soap(device, RenderingServiceType, device.RenderingControlURL, "SetVolume",
		fmt.Sprintf("<InstanceID>0</InstanceID><Channel>Master</Channel><DesiredVolume>%d</DesiredVolume>", volume))
	return err
}

func (m *Manager) SetMuted(muted bool) error {
	device := m.getConnected()
	if device == nil {
		return errors.New("no device connected")
	}
	if device.RenderingControlURL == "" {
		return errors.New("device has no volume control")
	}
	_, err := m.soap(device, RenderingServiceType, device.RenderingControlURL, "SetMute",
		fmt.Sprintf("<InstanceID>0</InstanceID><Channel>Master</Channel><DesiredMute>%t</DesiredMute>", muted))
	return err
}

func (m *Manager) GetStatus() (*DLNAStatus, error) {
	device := m.getConnected()
	status := &DLNAStatus{Connected: device != nil, Device: device}
	if device == nil {
		return status, nil
	}
	body, err := m.soap(device, AVTransportServiceType, device.AVTransportURL, "GetTransportInfo", "<InstanceID>0</InstanceID>")
	if err == nil {
		status.State = xmlValue(body, "CurrentTransportState")
	}
	body, err = m.soap(device, AVTransportServiceType, device.AVTransportURL, "GetPositionInfo", "<InstanceID>0</InstanceID>")
	if err == nil {
		status.Position = xmlValue(body, "RelTime")
	}
	if device.RenderingControlURL != "" {
		body, err = m.soap(device, RenderingServiceType, device.RenderingControlURL, "GetVolume", "<InstanceID>0</InstanceID><Channel>Master</Channel>")
		if err == nil {
			fmt.Sscanf(xmlValue(body, "CurrentVolume"), "%d", &status.Volume)
		}
		body, err = m.soap(device, RenderingServiceType, device.RenderingControlURL, "GetMute", "<InstanceID>0</InstanceID><Channel>Master</Channel>")
		if err == nil {
			status.Muted = xmlValue(body, "CurrentMute") == "1" || strings.EqualFold(xmlValue(body, "CurrentMute"), "true")
		}
	}
	return status, nil
}

func (m *Manager) soap(device *DLNADevice, serviceType, controlURL, action, body string) ([]byte, error) {
	if controlURL == "" {
		return nil, errors.New("missing control URL")
	}
	parsed, err := url.Parse(controlURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("invalid control URL")
	}
	location, _ := url.Parse(device.Location)
	if location == nil || parsed.Hostname() != location.Hostname() {
		return nil, errors.New("control URL does not match device")
	}
	ip := net.ParseIP(parsed.Hostname())
	if ip == nil || !isLocalAddress(ip) {
		return nil, errors.New("control URL is not on the local network")
	}

	envelope := buildSOAPEnvelope(serviceType, action, body)
	req, err := http.NewRequest(http.MethodPost, controlURL, bytes.NewReader([]byte(envelope)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", fmt.Sprintf(`"%s#%s"`, serviceType, action))
	res, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	responseBody, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("SOAP %s returned %d", action, res.StatusCode)
	}
	return responseBody, nil
}

func buildSOAPEnvelope(serviceType, action, body string) string {
	return `<?xml version="1.0" encoding="utf-8"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">` +
		`<s:Body><u:` + action + ` xmlns:u="` + serviceType + `">` + body + `</u:` + action + `></s:Body></s:Envelope>`
}

func buildDIDLMetadata(mediaURL, title, mimeType string) string {
	return `<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/">` +
		`<item id="0" parentID="-1" restricted="1"><dc:title>` + xmlEscape(title) + `</dc:title>` +
		`<upnp:class>object.item.videoItem</upnp:class>` +
		`<res protocolInfo="http-get:*:` + xmlEscape(mimeType) + `:*">` + xmlEscape(mediaURL) + `</res></item></DIDL-Lite>`
}

func xmlEscape(value string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(value))
	return buf.String()
}

func xmlValue(body []byte, tag string) string {
	var value struct {
		Value string `xml:",chardata"`
	}
	decoder := xml.NewDecoder(bytes.NewReader(body))
	for {
		token, err := decoder.Token()
		if err != nil {
			return ""
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != tag {
			continue
		}
		if err := decoder.DecodeElement(&value, &start); err != nil {
			return ""
		}
		return strings.TrimSpace(value.Value)
	}
}

func formatSeekTime(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, (seconds%3600)/60, seconds%60)
}
