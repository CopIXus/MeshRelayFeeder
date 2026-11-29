package mrs1

import "encoding/binary"

// JoinPacket builds a JOIN (0x03) for username onto channel.
func JoinPacket(username string, channel int) []byte {
	b := []byte{PacketTypeJoin}
	b = PutStr(b, username)
	return binary.BigEndian.AppendUint32(b, uint32(channel))
}

// LeavePacket builds a LEAVE (0x04).
func LeavePacket() []byte { return []byte{PacketTypeLeave} }

// HeartbeatPacket builds a HEARTBEAT (0x02).
func HeartbeatPacket(username string) []byte {
	b := []byte{PacketTypeHeartbeat}
	return PutStr(b, username)
}

// OpusAudioPacket builds AUDIO_OPUS (0x10): u16 nameLen | name | u32 audioLen | opus.
func OpusAudioPacket(username string, opus []byte) []byte {
	b := make([]byte, 0, 1+2+len(username)+4+len(opus))
	b = append(b, PacketTypeAudioOpus)
	b = PutStr(b, username)
	b = binary.BigEndian.AppendUint32(b, uint32(len(opus)))
	return append(b, opus...)
}

// FloorRequestPacket builds FLOOR_REQUEST (0x20): i32 channel | str user | u8 priority.
func FloorRequestPacket(channel int, username string, priority uint8) []byte {
	b := make([]byte, 0, 1+4+2+len(username)+1)
	b = append(b, PacketTypeFloorRequest)
	b = binary.BigEndian.AppendUint32(b, uint32(channel))
	b = PutStr(b, username)
	return append(b, priority)
}
