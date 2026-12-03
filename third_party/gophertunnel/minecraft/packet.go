package minecraft

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// packetData holds the data of a Minecraft packet.
type packetData struct {
	h       *packet.Header
	full    []byte
	payload *bytes.Buffer
	// owned specifies if full and payload no longer alias the Decoder's pooled batch buffer, meaning the
	// packetData may be retained after the read callback it was created in returns.
	owned bool
}

// parseData parses the packet data slice passed into a packetData struct.
func parseData(data []byte, conn *Conn) (*packetData, error) {
	buf := bytes.NewBuffer(data)
	header := &packet.Header{}
	if err := header.Read(buf); err != nil {
		// We don't return this as an error as it's not in the hand of the user to control this. Instead,
		// we return to reading a new packet.
		return nil, fmt.Errorf("read packet header: %w", err)
	}
	if conn.packetFunc != nil {
		// The packet func was set, so we call it. The payload is copied so that the function may retain it.
		conn.packetFunc(*header, bytes.Clone(buf.Bytes()), conn.RemoteAddr(), conn.LocalAddr())
	}
	return &packetData{h: header, full: data, payload: buf}, nil
}

// ensureOwned returns a packetData that owns its underlying data, copying it if it still aliases the
// Decoder's pooled batch buffer.
func (p *packetData) ensureOwned() *packetData {
	if p.owned {
		return p
	}
	full := bytes.Clone(p.full)
	payloadOffset := len(p.full) - p.payload.Len()
	var payload []byte
	if payloadOffset < 0 {
		payload = bytes.Clone(p.payload.Bytes())
	} else {
		payload = full[payloadOffset:]
	}
	return &packetData{
		h:       p.h,
		full:    full,
		payload: bytes.NewBuffer(payload),
		owned:   true,
	}
}

type unknownPacketError struct {
	id uint32
}

func (err unknownPacketError) Error() string {
	return fmt.Sprintf("unexpected packet (ID=%v)", err.id)
}

// dumpPacket writes a raw packet hex dump to /tmp/pktdump.log for protocol debugging.
func dumpPacket(id uint32, raw, tail []byte) {
	f, err := os.OpenFile("/tmp/pktdump.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "ID=%d raw=%s tail=%s\n", id, hex.EncodeToString(raw), hex.EncodeToString(tail))
}

// dumpSend writes an outgoing packet hex dump to /tmp/pktsend.log for debugging.
func dumpSend(id uint32, payload []byte) {
	f, err := os.OpenFile("/tmp/pktsend.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "SEND ID=%d len=%d raw=%s\n", id, len(payload), hex.EncodeToString(payload))
}

// dumpInbound writes one ordered inbound packet line (known/unknown) to /tmp/pktin.log for debugging.
func dumpInbound(id uint32, known bool) {
	f, err := os.OpenFile("/tmp/pktin.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "IN ID=%d known=%t\n", id, known)
}

// decode decodes the packet payload held in the packetData and returns the packet.Packet decoded.
func (p *packetData) decode(conn *Conn) (pks []packet.Packet, err error) {
	// Attempt to fetch the packet with the right packet ID from the pool.
	pkFunc, ok := conn.pool[p.h.PacketID]
	dumpInbound(p.h.PacketID, ok)
	var pk packet.Packet
	if !ok {
		// No packet with the ID. This may be a custom packet of some sorts.
		pk = &packet.Unknown{PacketID: p.h.PacketID}
		dumpPacket(p.h.PacketID, bytes.Clone(p.payload.Bytes()), nil)
		if conn.disconnectOnUnknownPacket {
			_ = conn.Close()
			return nil, unknownPacketError{id: p.h.PacketID}
		}
	} else {
		pk = pkFunc()
	}

	defer func() {
		if recoveredErr := recover(); recoveredErr != nil {
			err = fmt.Errorf("decode packet %T: %w", pk, recoveredErr.(error))
		}
		if err != nil && !errors.Is(err, unknownPacketError{}) && conn.disconnectOnInvalidPacket {
			_ = conn.Close()
		}
	}()

	raw := bytes.Clone(p.payload.Bytes())
	r := conn.proto.NewReader(p.payload, conn.shieldID.Load(), conn.readerLimits)
	if setter, ok := r.(interface{ SetNetEase(bool) }); ok {
		setter.SetNetEase(conn.NetEase)
	}
	pk.Marshal(r)
	if p.payload.Len() != 0 {
		dumpPacket(p.h.PacketID, raw, p.payload.Bytes())
		err = fmt.Errorf("decode packet %T: %v unread bytes left: 0x%x", pk, p.payload.Len(), p.payload.Bytes())
	}
	if conn.disconnectOnInvalidPacket && err != nil {
		return nil, err
	}
	return conn.proto.ConvertToLatest(pk, conn), err
}
