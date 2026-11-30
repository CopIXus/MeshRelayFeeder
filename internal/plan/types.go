package plan

// Profile describes RF coverage for an SDR stick type.
type Profile struct {
	Name            string
	SampleRateMHz   float64
	UsableSpanMHz   float64 // rtlsdr: 2.0, airspy_mini: 4.8, airspy_r2: 8.0
	DCNotchKHz      float64 // 25
	EdgeGuardKHz    float64 // 50
	// Phase8AnalogInSDRTrunk is an optional capability flag for evaluation only.
	// When false (default), Plan still splits analog (rtl_airband) and digital (SDRTrunk) roles.
	Phase8AnalogInSDRTrunk bool
}

// ReceiverIn is one physical receiver available to the planner.
type ReceiverIn struct {
	ID              string
	Profile         string
	LockedCenterMHz float64 // 0 = free
	LockedRole      string  // "" | analog | digital
}

// ChannelIn is one logical channel to place on a receiver.
type ChannelIn struct {
	ID            string
	Name          string
	FrequencyMHz  float64
	Digital       bool
	SystemID      string
	Priority      int // lower = higher priority; list order if equal
}

// SystemIn is a digital radio system definition.
type SystemIn struct {
	ID             string
	Protocol       string // dmr|p25
	Kind           string // conventional|trunked
	FrequenciesMHz []float64
	ControlMHz     []float64
	VoiceMHz       []float64
}

// Previous captures the last known allocation for stability.
type Previous struct {
	ChannelToReceiver map[string]string
	ReceiverCenter    map[string]float64
	ReceiverRole      map[string]string
}

// ChannelOut is the planner result for one channel.
type ChannelOut struct {
	ChannelID  string
	ReceiverID string // empty if waiting
	Status     string // active | waiting
	Reason     string
}

// ReceiverOut is the planner result for one receiver.
type ReceiverOut struct {
	ReceiverID string
	Role       string // analog | digital
	CenterMHz  float64
	ChannelIDs []string
	SpareMHz   float64
	Profile    string
}

// Assignment is the full planner output.
type Assignment struct {
	Receivers           []ReceiverOut
	Channels            []ChannelOut
	MoreReceiversNeeded int
	MoreReceiverProfile string
	Notes               []string
}