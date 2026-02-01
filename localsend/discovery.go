package localsend

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	announceInterval = 2 * time.Second
	deviceTimeout    = 15 * time.Second
)

// Discovery handles device discovery via UDP multicast
type Discovery struct {
	deviceInfo *DeviceInfo
	devices    map[string]*DeviceInfo // fingerprint -> device
	mu         sync.RWMutex
	conn       *net.UDPConn
	ctx        context.Context
	cancel     context.CancelFunc

	// Callback when a new device is discovered
	OnDeviceDiscovered func(*DeviceInfo)
	// Callback when a device is removed
	OnDeviceRemoved func(*DeviceInfo)
}

// NewDiscovery creates a new discovery service
func NewDiscovery(info *DeviceInfo) *Discovery {
	ctx, cancel := context.WithCancel(context.Background())
	return &Discovery{
		deviceInfo: info,
		devices:    make(map[string]*DeviceInfo),
		ctx:        ctx,
		cancel:     cancel,
	}
}

// Start begins the discovery service
func (d *Discovery) Start() error {
	log.Printf("[Discovery] Starting discovery service")
	log.Printf("[Discovery] Our fingerprint: %s", d.deviceInfo.Fingerprint)
	log.Printf("[Discovery] Our alias: %s", d.deviceInfo.Alias)

	// Resolve multicast address
	addr, err := net.ResolveUDPAddr("udp4", MulticastAddr)
	if err != nil {
		log.Printf("[Discovery] Failed to resolve multicast address %s: %v", MulticastAddr, err)
		return err
	}
	log.Printf("[Discovery] Multicast address resolved: %s", addr.String())

	// Create UDP connection for sending on any available port
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		log.Printf("[Discovery] Failed to create UDP connection: %v", err)
		return err
	}
	d.conn = conn
	log.Printf("[Discovery] UDP send connection created on %s", conn.LocalAddr().String())

	// Join multicast group for receiving
	go d.listenMulticast(addr)

	// Start announcement goroutine
	go d.announceLoop(addr)

	// Start cleanup goroutine
	go d.cleanupLoop()

	log.Printf("[Discovery] Discovery service started")
	return nil
}

// Stop stops the discovery service
func (d *Discovery) Stop() {
	d.cancel()
	if d.conn != nil {
		d.conn.Close()
	}
}

// listenMulticast listens for multicast announcements on all interfaces
func (d *Discovery) listenMulticast(addr *net.UDPAddr) {
	log.Printf("[Discovery] Starting multicast listeners on %s", addr.String())

	// Join multicast on ALL interfaces
	var conns []*net.UDPConn

	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		// Skip loopback and interfaces that are down or don't support multicast
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		// Check if interface has an IPv4 address
		addrs, _ := iface.Addrs()
		hasIPv4 := false
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				hasIPv4 = true
				log.Printf("[Discovery] Interface %s has IPv4: %s", iface.Name, ipnet.IP.String())
				break
			}
		}
		if !hasIPv4 {
			continue
		}

		conn, err := net.ListenMulticastUDP("udp4", &iface, addr)
		if err == nil {
			log.Printf("[Discovery] Joined multicast group on interface %s", iface.Name)
			conns = append(conns, conn)
		} else {
			log.Printf("[Discovery] Failed to join multicast on %s: %v", iface.Name, err)
		}
	}

	if len(conns) == 0 {
		log.Printf("[Discovery] Failed to join multicast on any interface, trying without interface binding")
		conn, err := net.ListenMulticastUDP("udp4", nil, addr)
		if err != nil {
			log.Printf("[Discovery] Failed to join multicast group: %v", err)
			log.Printf("[Discovery] Multicast discovery will not work - devices must use HTTP registration")
			return
		}
		conns = append(conns, conn)
	}

	defer func() {
		for _, conn := range conns {
			conn.Close()
		}
	}()

	log.Printf("[Discovery] Multicast listeners active on %d interfaces", len(conns))

	// Start a reader goroutine for each connection
	for _, conn := range conns {
		go d.readFromConn(conn)
	}

	// Wait for context cancellation
	<-d.ctx.Done()
	log.Printf("[Discovery] Multicast listener stopped")
}

// readFromConn reads multicast announcements from a single connection
func (d *Discovery) readFromConn(conn *net.UDPConn) {
	buf := make([]byte, 4096)
	for {
		select {
		case <-d.ctx.Done():
			return
		default:
		}

		conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		n, remoteAddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			// Connection might be closed
			return
		}

		// Parse device info
		var info DeviceInfo
		if err := json.Unmarshal(buf[:n], &info); err != nil {
			log.Printf("[Discovery] Failed to parse announcement: %v", err)
			continue
		}

		// Skip our own announcements silently
		if info.Fingerprint == d.deviceInfo.Fingerprint {
			continue
		}

		// Only log external devices
		log.Printf("[Discovery] Received from %s: %s (%s)", remoteAddr.IP, info.Alias, info.DeviceModel)

		// Set IP from remote address
		info.IP = remoteAddr.IP.String()
		info.LastSeen = time.Now().Unix()
		d.addDevice(&info)
	}
}

// announceLoop periodically announces this device
func (d *Discovery) announceLoop(addr *net.UDPAddr) {
	// Send burst of 3 announcements quickly on start for faster discovery
	for i := 0; i < 3; i++ {
		d.sendAnnouncement(addr)
		time.Sleep(200 * time.Millisecond)
	}

	ticker := time.NewTicker(announceInterval)
	defer ticker.Stop()

	for {
		select {
		case <-d.ctx.Done():
			return
		case <-ticker.C:
			d.sendAnnouncement(addr)
		}
	}
}

// sendAnnouncement sends a multicast announcement on all interfaces
func (d *Discovery) sendAnnouncement(addr *net.UDPAddr) {
	info := *d.deviceInfo
	info.Announce = true
	info.Announcement = true

	data, err := json.Marshal(info)
	if err != nil {
		log.Printf("[Discovery] Failed to marshal announcement: %v", err)
		return
	}

	// Send on all network interfaces
	interfaces, _ := net.Interfaces()
	sent := false
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}

			// Create a connection bound to this interface's IP
			localAddr := &net.UDPAddr{IP: ipnet.IP, Port: 0}
			conn, err := net.DialUDP("udp4", localAddr, addr)
			if err != nil {
				continue
			}

			_, err = conn.Write(data)
			conn.Close()

			if err == nil {
				sent = true
			}
		}
	}

	if !sent {
		// Fallback to default connection
		d.conn.WriteToUDP(data, addr)
	}
}

// cleanupLoop removes stale devices
func (d *Discovery) cleanupLoop() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-d.ctx.Done():
			return
		case <-ticker.C:
			d.cleanup()
		}
	}
}

// cleanup removes devices that haven't been seen recently
func (d *Discovery) cleanup() {
	now := time.Now().Unix()
	threshold := int64(deviceTimeout.Seconds())

	d.mu.Lock()
	defer d.mu.Unlock()

	for fingerprint, device := range d.devices {
		if now-device.LastSeen > threshold {
			delete(d.devices, fingerprint)
			if d.OnDeviceRemoved != nil {
				go d.OnDeviceRemoved(device)
			}
		}
	}
}

// addDevice adds or updates a discovered device
func (d *Discovery) addDevice(info *DeviceInfo) {
	d.mu.Lock()
	_, exists := d.devices[info.Fingerprint]
	d.devices[info.Fingerprint] = info
	d.mu.Unlock()

	if !exists {
		log.Printf("[Discovery] New device discovered: %s (%s) @ %s", info.Alias, info.Fingerprint[:16], info.IP)
		if d.OnDeviceDiscovered != nil {
			go d.OnDeviceDiscovered(info)
		}
		// Try to register with the new device
		go d.registerWithDevice(info)
	}
}

// AddDeviceFromHTTP adds a device discovered via HTTP registration
func (d *Discovery) AddDeviceFromHTTP(info *DeviceInfo) {
	info.LastSeen = time.Now().Unix()
	d.addDevice(info)
}

// GetDevices returns all discovered devices
func (d *Discovery) GetDevices() []*DeviceInfo {
	d.mu.RLock()
	defer d.mu.RUnlock()

	devices := make([]*DeviceInfo, 0, len(d.devices))
	for _, device := range d.devices {
		devices = append(devices, device)
	}
	return devices
}

// GetDevice returns a device by fingerprint
func (d *Discovery) GetDevice(fingerprint string) *DeviceInfo {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.devices[fingerprint]
}

// GetDeviceByIP returns a device by IP address
func (d *Discovery) GetDeviceByIP(ip string) *DeviceInfo {
	d.mu.RLock()
	defer d.mu.RUnlock()

	for _, device := range d.devices {
		if device.IP == ip {
			return device
		}
	}
	return nil
}

// DeviceCount returns the number of discovered devices
func (d *Discovery) DeviceCount() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.devices)
}

// registerWithDevice sends an HTTP registration to the device so it knows about us
// This is optional - devices are already discovered via multicast, so failures are silent
func (d *Discovery) registerWithDevice(device *DeviceInfo) {
	reqBody := RegisterRequest{
		Alias:       d.deviceInfo.Alias,
		Version:     d.deviceInfo.Version,
		DeviceModel: d.deviceInfo.DeviceModel,
		DeviceType:  d.deviceInfo.DeviceType,
		Fingerprint: d.deviceInfo.Fingerprint,
		Port:        d.deviceInfo.Port,
		Protocol:    d.deviceInfo.Protocol,
		Download:    d.deviceInfo.Download,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return
	}

	url := fmt.Sprintf("https://%s:%d/api/localsend/v2/register", device.IP, device.Port)

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
			},
		},
		Timeout: 2 * time.Second,
	}

	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return
	}
	resp.Body.Close()
}
