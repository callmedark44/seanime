package dlna

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseSSDPResponse(t *testing.T) {
	response := "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nLOCATION: http://192.168.1.20:49152/description.xml\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\n\r\n"
	require.Equal(t, "http://192.168.1.20:49152/description.xml", parseSSDPResponse(response))
	require.Empty(t, parseSSDPResponse("HTTP/1.1 200 OK\r\n\r\n"))
}

func TestParseDeviceDescription(t *testing.T) {
	desc, err := parseDeviceDescription([]byte(`<root><device><friendlyName>Living Room TV</friendlyName><UDN>uuid:test</UDN><serviceList>
		<service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><controlURL>/avt</controlURL></service>
		<service><serviceType>urn:schemas-upnp-org:service:RenderingControl:1</serviceType><controlURL>/rc</controlURL></service>
	</serviceList></device></root>`))
	require.NoError(t, err)
	require.Equal(t, "Living Room TV", desc.Device.FriendlyName)
	require.Equal(t, "uuid:test", desc.Device.UDN)
	require.Len(t, desc.Device.ServiceList.Services, 2)
}

func TestRewriteForLAN(t *testing.T) {
	original := getLANIP
	getLANIP = func() string { return "192.168.1.50" }
	t.Cleanup(func() { getLANIP = original })

	require.Equal(t, "http://192.168.1.50:43211/api/video", RewriteForLAN("http://localhost:43211/api/video"))
	require.Equal(t, "http://192.168.1.50:43211/api/video", RewriteForLAN("http://127.0.0.1:43211/api/video"))
	require.Equal(t, "https://example.com/api/video", RewriteForLAN("https://example.com/api/video"))
}

func TestFormatSeekTime(t *testing.T) {
	require.Equal(t, "00:00:00", formatSeekTime(-1))
	require.Equal(t, "01:02:03", formatSeekTime(3723))
}

func TestBuildSOAPEnvelopeAndValue(t *testing.T) {
	envelope := buildSOAPEnvelope(AVTransportServiceType, "Pause", "<InstanceID>0</InstanceID>")
	require.Contains(t, envelope, `<u:Pause xmlns:u="urn:schemas-upnp-org:service:AVTransport:1">`)
	require.Equal(t, "PLAYING", xmlValue([]byte(`<Envelope><Body><Response><CurrentTransportState>PLAYING</CurrentTransportState></Response></Body></Envelope>`), "CurrentTransportState"))
}

func TestManagerLoadMedia(t *testing.T) {
	actions := make(map[string]string)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/description.xml" {
			_, _ = w.Write([]byte(`<root><device><friendlyName>TV</friendlyName><UDN>uuid:tv</UDN><serviceList>
				<service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><controlURL>/avt</controlURL></service>
			</serviceList></device></root>`))
			return
		}
		data, _ := io.ReadAll(r.Body)
		actions[r.Header.Get("SOAPAction")] = string(data)
		_, _ = w.Write([]byte(`<Envelope><Body><Response><CurrentTransportState>PLAYING</CurrentTransportState></Response></Body></Envelope>`))
	}))
	defer server.Close()

	manager := NewManager()
	devices, err := manager.collectDevices(map[string]struct{}{server.URL + "/description.xml": {}})
	require.NoError(t, err)
	require.Len(t, devices, 1)
	require.NoError(t, manager.Connect(devices[0].ID))
	require.NoError(t, manager.LoadMedia("http://192.168.1.2/video.mp4", "Episode & 1", "video/mp4"))
	require.Contains(t, actions, "\"urn:schemas-upnp-org:service:AVTransport:1#SetAVTransportURI\"")
	require.Contains(t, actions["\"urn:schemas-upnp-org:service:AVTransport:1#SetAVTransportURI\""], "Episode &amp;amp; 1")
	require.Contains(t, actions, "\"urn:schemas-upnp-org:service:AVTransport:1#Play\"")

	status, err := manager.GetStatus()
	require.NoError(t, err)
	require.True(t, status.Connected)
	require.Equal(t, "PLAYING", status.State)
	require.Contains(t, actions, "\"urn:schemas-upnp-org:service:AVTransport:1#GetTransportInfo\"")
}
