package mocktarget

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/gosnmp/gosnmp"
	"golang.org/x/crypto/ssh"
)

type Server struct {
	SNMPAddr string
	SSHAddr  string

	udpConn     *net.UDPConn
	sshLn       net.Listener
	polls       atomic.Int64
	sshPull     atomic.Int64
	cntMu       sync.Mutex
	lastSeq     int64
	countersIn  [3]uint64
	countersOut [3]uint64
}

type oidEntry struct {
	oid   string
	parts []int
	pduFn func(pollNum int64) gosnmp.SnmpPDU
}

func parseOIDParts(oid string) []int {
	trimmed := strings.TrimPrefix(strings.TrimSpace(oid), ".")
	if trimmed == "" {
		return nil
	}
	segs := strings.Split(trimmed, ".")
	out := make([]int, 0, len(segs))
	for _, s := range segs {
		v, _ := strconv.Atoi(s)
		out = append(out, v)
	}
	return out
}

func cmpOIDParts(a, b []int) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

// Start launches an in-process UDP SNMPv2c responder and read-only SSH mock device target
// on loopback addresses for zero-hardware testing & live showcase demonstrations.
func Start(ctx context.Context, snmpListenAddr, sshListenAddr string) (*Server, error) {
	uAddr, err := net.ResolveUDPAddr("udp", snmpListenAddr)
	if err != nil {
		return nil, fmt.Errorf("resolve snmp addr: %w", err)
	}
	udpConn, err := net.ListenUDP("udp", uAddr)
	if err != nil {
		return nil, fmt.Errorf("listen snmp udp %s: %w", snmpListenAddr, err)
	}

	sshLn, err := net.Listen("tcp", sshListenAddr)
	if err != nil {
		_ = udpConn.Close()
		return nil, fmt.Errorf("listen ssh tcp %s: %w", sshListenAddr, err)
	}

	privKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		_ = udpConn.Close()
		_ = sshLn.Close()
		return nil, fmt.Errorf("gen ssh host key: %w", err)
	}
	signer, err := ssh.NewSignerFromKey(privKey)
	if err != nil {
		_ = udpConn.Close()
		_ = sshLn.Close()
		return nil, fmt.Errorf("ssh signer: %w", err)
	}

	sshCfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == "siteward" && string(pass) == "siteward123" {
				return nil, nil
			}
			return nil, fmt.Errorf("unauthorized mock user")
		},
	}
	sshCfg.AddHostKey(signer)

	srv := &Server{
		SNMPAddr:    udpConn.LocalAddr().String(),
		SSHAddr:     sshLn.Addr().String(),
		udpConn:     udpConn,
		sshLn:       sshLn,
		countersIn:  [3]uint64{4_000_000_000, 2_800_000_000, 900_000_000},
		countersOut: [3]uint64{3_500_000_000, 2_200_000_000, 750_000_000},
	}

	go srv.serveSNMP(ctx)
	go srv.serveSSH(ctx, sshCfg)
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	return srv, nil
}

func (s *Server) Close() error {
	if s.udpConn != nil {
		_ = s.udpConn.Close()
	}
	if s.sshLn != nil {
		_ = s.sshLn.Close()
	}
	return nil
}

func (s *Server) counterValue(pollNum int64, isOut bool, idx int) uint64 {
	s.cntMu.Lock()
	defer s.cntMu.Unlock()
	for s.lastSeq < pollNum {
		s.lastSeq++
		seq := s.lastSeq
		wave := 0.85 + 0.45*math.Sin(float64(seq)*0.38) + 0.25*math.Cos(float64(seq)*0.19)
		if seq%11 == 0 || seq%11 == 1 {
			wave += 0.95
		}
		inBases := [3]float64{48_500_000, 32_100_000, 11_400_000}
		outBases := [3]float64{39_200_000, 27_600_000, 8_900_000}
		for i := 0; i < 3; i++ {
			s.countersIn[i] += uint64(math.Max(1_000_000, inBases[i]*wave))
			s.countersOut[i] += uint64(math.Max(800_000, outBases[i]*wave))
		}
	}
	if isOut {
		return s.countersOut[idx]
	}
	return s.countersIn[idx]
}

func (s *Server) buildMIB() []oidEntry {
	add := func(oid string, fn func(int64) gosnmp.SnmpPDU) oidEntry {
		return oidEntry{oid: oid, parts: parseOIDParts(oid), pduFn: fn}
	}
	entries := []oidEntry{
		// IF-MIB::ifName (.1.3.6.1.2.1.31.1.1.1.1)
		add(".1.3.6.1.2.1.31.1.1.1.1.1", func(int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.1.1", Type: gosnmp.OctetString, Value: []byte("25GE1/0/1")}
		}),
		add(".1.3.6.1.2.1.31.1.1.1.1.2", func(int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.1.2", Type: gosnmp.OctetString, Value: []byte("25GE1/0/2")}
		}),
		add(".1.3.6.1.2.1.31.1.1.1.1.3", func(int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.1.3", Type: gosnmp.OctetString, Value: []byte("GE1/0/1")}
		}),
		// IF-MIB::ifHCInOctets (.1.3.6.1.2.1.31.1.1.1.6)
		add(".1.3.6.1.2.1.31.1.1.1.6.1", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.6.1", Type: gosnmp.Counter64, Value: s.counterValue(n, false, 0)}
		}),
		add(".1.3.6.1.2.1.31.1.1.1.6.2", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.6.2", Type: gosnmp.Counter64, Value: s.counterValue(n, false, 1)}
		}),
		add(".1.3.6.1.2.1.31.1.1.1.6.3", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.6.3", Type: gosnmp.Counter64, Value: s.counterValue(n, false, 2)}
		}),
		// IF-MIB::ifHCOutOctets (.1.3.6.1.2.1.31.1.1.1.10)
		add(".1.3.6.1.2.1.31.1.1.1.10.1", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.10.1", Type: gosnmp.Counter64, Value: s.counterValue(n, true, 0)}
		}),
		add(".1.3.6.1.2.1.31.1.1.1.10.2", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.10.2", Type: gosnmp.Counter64, Value: s.counterValue(n, true, 1)}
		}),
		add(".1.3.6.1.2.1.31.1.1.1.10.3", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.2.1.31.1.1.1.10.3", Type: gosnmp.Counter64, Value: s.counterValue(n, true, 2)}
		}),
		// Huawei & Cisco scalar device health OIDs
		add(".1.3.6.1.4.1.2011.5.25.31.1.1.1.1.5.0", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.4.1.2011.5.25.31.1.1.1.1.5.0", Type: gosnmp.Integer, Value: 32 + int(n%9)}
		}),
		add(".1.3.6.1.4.1.2011.5.25.31.1.1.1.1.7.0", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.4.1.2011.5.25.31.1.1.1.1.7.0", Type: gosnmp.Integer, Value: 46 + int(n%5)}
		}),
		add(".1.3.6.1.4.1.2011.5.25.31.1.1.1.1.11.0", func(n int64) gosnmp.SnmpPDU {
			return gosnmp.SnmpPDU{Name: ".1.3.6.1.4.1.2011.5.25.31.1.1.1.1.11.0", Type: gosnmp.Integer, Value: 36 + int(n%4)}
		}),
	}
	sort.Slice(entries, func(i, j int) bool {
		return cmpOIDParts(entries[i].parts, entries[j].parts) < 0
	})
	return entries
}

func (s *Server) serveSNMP(ctx context.Context) {
	mib := s.buildMIB()
	decoder := &gosnmp.GoSNMP{}
	buf := make([]byte, 8192)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		n, peer, err := s.udpConn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		req, err := decoder.SnmpDecodePacket(buf[:n])
		if err != nil {
			continue
		}
		pollSeq := s.polls.Add(1)
		var outVars []gosnmp.SnmpPDU

		switch req.PDUType {
		case gosnmp.GetRequest:
			for _, v := range req.Variables {
				vp := parseOIDParts(v.Name)
				found := false
				for _, e := range mib {
					if cmpOIDParts(e.parts, vp) == 0 {
						outVars = append(outVars, e.pduFn(pollSeq))
						found = true
						break
					}
				}
				if !found {
					outVars = append(outVars, gosnmp.SnmpPDU{Name: v.Name, Type: gosnmp.NoSuchInstance, Value: nil})
				}
			}
		case gosnmp.GetNextRequest:
			for _, v := range req.Variables {
				vp := parseOIDParts(v.Name)
				found := false
				for _, e := range mib {
					if cmpOIDParts(e.parts, vp) > 0 {
						outVars = append(outVars, e.pduFn(pollSeq))
						found = true
						break
					}
				}
				if !found {
					outVars = append(outVars, gosnmp.SnmpPDU{Name: v.Name, Type: gosnmp.EndOfMibView, Value: nil})
				}
			}
		case gosnmp.GetBulkRequest:
			nonRep := int(req.NonRepeaters)
			if nonRep > len(req.Variables) {
				nonRep = len(req.Variables)
			}
			maxRep := int(req.MaxRepetitions)
			if maxRep <= 0 {
				maxRep = 10
			}
			for i := 0; i < nonRep; i++ {
				vp := parseOIDParts(req.Variables[i].Name)
				found := false
				for _, e := range mib {
					if cmpOIDParts(e.parts, vp) > 0 {
						outVars = append(outVars, e.pduFn(pollSeq))
						found = true
						break
					}
				}
				if !found {
					outVars = append(outVars, gosnmp.SnmpPDU{Name: req.Variables[i].Name, Type: gosnmp.EndOfMibView, Value: nil})
				}
			}
			for i := nonRep; i < len(req.Variables); i++ {
				cursor := parseOIDParts(req.Variables[i].Name)
				for r := 0; r < maxRep; r++ {
					found := false
					for _, e := range mib {
						if cmpOIDParts(e.parts, cursor) > 0 {
							outVars = append(outVars, e.pduFn(pollSeq))
							cursor = e.parts
							found = true
							break
						}
					}
					if !found {
						outVars = append(outVars, gosnmp.SnmpPDU{Name: req.Variables[i].Name, Type: gosnmp.EndOfMibView, Value: nil})
						break
					}
				}
			}
		default:
			continue
		}

		resp := &gosnmp.SnmpPacket{
			Version:   req.Version,
			Community: req.Community,
			PDUType:   gosnmp.GetResponse,
			RequestID: req.RequestID,
			Variables: outVars,
		}
		rawResp, err := resp.MarshalMsg()
		if err == nil {
			_, _ = s.udpConn.WriteToUDP(rawResp, peer)
		}
	}
}

func (s *Server) serveSSH(ctx context.Context, cfg *ssh.ServerConfig) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		raw, err := s.sshLn.Accept()
		if err != nil {
			return
		}
		go s.handleSSHConn(raw, cfg)
	}
}

func (s *Server) handleSSHConn(raw net.Conn, cfg *ssh.ServerConfig) {
	defer func() { _ = raw.Close() }()
	_, chans, reqs, err := ssh.NewServerConn(raw, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)

	for newCh := range chans {
		if newCh.ChannelType() != "session" {
			_ = newCh.Reject(ssh.UnknownChannelType, "only session supported")
			continue
		}
		ch, requests, err := newCh.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer func() { _ = ch.Close() }()
			for req := range requests {
				if req.Type != "exec" {
					if req.WantReply {
						_ = req.Reply(false, nil)
					}
					continue
				}
				if len(req.Payload) < 4 {
					_ = req.Reply(false, nil)
					continue
				}
				l := binary.BigEndian.Uint32(req.Payload[:4])
				cmd := ""
				if int(4+l) <= len(req.Payload) {
					cmd = strings.TrimSpace(string(req.Payload[4 : 4+l]))
				}
				_ = req.Reply(true, nil)

				if cmd != "display current-configuration" && cmd != "show running-config" {
					_, _ = ch.Write([]byte("error: read-only mock target permits show/display commands only\n"))
					_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{1}))
					return
				}

				rev := s.sshPull.Add(1)
				var cfgText bytes.Buffer
				fmt.Fprintf(&cfgText, "#! SiteWard Mock Switch Config (Read-Only Pull #%d)\n", rev)
				cfgText.WriteString("sysname BJ-A1F-IDF-R01-CORE-M1\n")
				cfgText.WriteString("snmp-agent community read cipher DemoSecretCommunity#2026\n")
				cfgText.WriteString("vlan batch 10 20 30 99\n#\n")
				cfgText.WriteString("interface 25GE1/0/1\n")
				cfgText.WriteString(" description Uplink-to-FW-Cluster\n")
				fmt.Fprintf(&cfgText, " port link-type trunk\n traffic-policy qos-office-%d inbound\n#\n", (rev%2)+1)
				cfgText.WriteString("interface 25GE1/0/2\n")
				cfgText.WriteString(" description Stack-Link-Peer-M2\n")
				cfgText.WriteString(" port trunk allow-pass vlan all\n#\n")
				cfgText.WriteString("return\n")

				_, _ = ch.Write(cfgText.Bytes())
				_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
				return
			}
		}()
	}
}
