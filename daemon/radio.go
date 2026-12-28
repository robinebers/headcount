package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"os/exec"
	"time"
)

const port = 7979

func listen(conn *net.UDPConn, f *fleet) {
	buf := make([]byte, 65536)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			return
		}
		if h, err := decodeHello(buf[:n]); err == nil {
			f.hear(h, time.Now())
		}
	}
}

func broadcasts() []net.IP {
	var ips []net.IP
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			network, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip := network.IP.To4()
			ones, bits := network.Mask.Size()
			if ip == nil || bits != 32 || ones >= 31 {
				continue
			}
			for i := range ip {
				ip[i] |= ^network.Mask[i]
			}
			ips = append(ips, ip)
		}
	}
	return ips
}

func tailscale(ctx context.Context) []net.IP {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, "tailscale", "status", "--json").Output()
	if err != nil {
		return nil
	}
	return onlinePeers(data)
}

func onlinePeers(data []byte) []net.IP {
	var status struct {
		Peer map[string]struct {
			OS           string
			Online       bool
			TailscaleIPs []string
		}
	}
	if json.Unmarshal(data, &status) != nil {
		return nil
	}
	var ips []net.IP
	for _, peer := range status.Peer {
		if (peer.OS == "macOS" || peer.OS == "linux") && peer.Online {
			for _, s := range peer.TailscaleIPs {
				if ip := net.ParseIP(s).To4(); ip != nil {
					ips = append(ips, ip)
					break
				}
			}
		}
	}
	return ips
}

func announce(conn *net.UDPConn, peers []net.IP, h Hello, data []byte) {
	// Radio.swift has a 2048-byte receive buffer. Preserve the base reading
	// even on hosts with enough GPUs to exceed it.
	if len(data) > 2048 {
		h.Reading.GPUs = nil
		data, _ = json.Marshal(h)
	}
	for _, ip := range append(broadcasts(), peers...) {
		if _, err := conn.WriteToUDP(data, &net.UDPAddr{IP: ip, Port: port}); err != nil {
			log.Printf("UDP to %s: %v", ip, err)
		}
	}
}
