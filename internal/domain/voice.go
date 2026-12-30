package domain

// Participant is someone in a voice channel, as its community's members see them, or in a private conversation's call
// (CommunityID ""), as its two people do. Voice lives in memory only: it
// means nothing after a restart.
type Participant struct {
	CommunityID string `json:"community_id"`
	ChannelID   string `json:"channel_id"`
	UserID      string `json:"user_id"`
	Name        string `json:"name"`
	Picture     string `json:"picture,omitempty"`
	AvatarID    string `json:"avatar_id,omitempty"`
	Muted       bool   `json:"muted"`
	Deafened    bool   `json:"deafened"`
	// Talking is whether their audio is loud now, read from the audio level each packet carries.
	Talking bool `json:"talking"`
	// Ringing is whether they call the other person of the conversation, who hasn't answered yet.
	Ringing bool `json:"ringing"`
	// Sharing is whether they share their screen, which the others of the call may watch.
	Sharing bool `json:"sharing"`
}

// Why the SFU ends a peer on its own.
var (
	ErrICEFailed = Coded(ErrInvalid, "voice_ice_failed", "the call couldn't connect, or lost its connection")
	ErrNoMedia   = Coded(ErrInvalid, "voice_no_media", "no sound came from your microphone for too long")
	// ErrScreenFailed ends a screen, shared or watched, whose own connection failed: the call goes on.
	ErrScreenFailed = Coded(ErrInvalid, "screen_failed", "the screen couldn't connect, or lost its connection")
	// ErrScreenSlow ends the watching of a screen on a link too poor for it: the voices go on.
	ErrScreenSlow = Coded(ErrInvalid, "screen_slow", "your connection is too slow to watch this screen")
)

// ICECandidate is a network path a peer's client offers, as the browser's RTCIceCandidateInit has it.
type ICECandidate struct {
	Candidate        string  `json:"candidate"`
	SDPMid           *string `json:"sdpMid,omitempty"`
	SDPMLineIndex    *uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment *string `json:"usernameFragment,omitempty"`
}

// PeerEvents are what a peer of the SFU tells the voice use case.
type PeerEvents struct {
	// Offer is an SDP offer for the peer's client to answer: the first one, then one each time what it hears changes.
	Offer func(sdp string)
	// Talking is whether the peer's audio is loud, on each change.
	Talking func(on bool)
	// Ended is the SFU closing the peer on its own (ErrICEFailed, ErrNoMedia), called on a goroutine of its own.
	Ended func(err error)
}

// ScreenEvents are what a screen of the SFU, shared or watched, tells the voice use case.
type ScreenEvents struct {
	// Offer is the SDP offer for its client to answer, the only one.
	Offer func(sdp string)
	// Ended is the SFU closing it on its own (ErrScreenFailed, ErrScreenSlow), called on a goroutine of its own.
	Ended func(err error)
}

// SFU forwards each peer's audio to the other peers of its room, without decoding it. Peer ids are the caller's,
// unique per join; a peer it doesn't know is ErrNotFound.
type SFU interface {
	// Join opens a peer of user's in room, and sends its first offer through ev. The others' clients get its audio in
	// a stream named after user.
	Join(room, peer, user string, ev PeerEvents) error
	// Answer is the client's answer to the peer's last offer.
	Answer(peer, sdp string) error
	// Candidate adds a network path of the client's.
	Candidate(peer string, c ICECandidate) error
	// Mute stops forwarding the peer's audio (muted) or forwarding audio to it (deafened).
	Mute(peer string, muted, deafened bool) error
	// Leave closes the peer at once: its audio stops reaching the others, and theirs stops reaching it.
	Leave(peer string)

	// Share opens a screen its client sends, and Watch one that takes the screen shared as of to its client: each on a
	// connection of its own, beside the peers' voice. Ids are the caller's, unique per screen shared or watched; one the SFU
	// doesn't know is ErrNotFound.
	Share(screen string, ev ScreenEvents) error
	Watch(screen, of string, ev ScreenEvents) error
	// AnswerScreen is the client's answer to the screen's offer, and ScreenCandidate a network path of its.
	AnswerScreen(screen, sdp string) error
	ScreenCandidate(screen string, c ICECandidate) error
	// StopScreen closes a screen at once; one shared, for all who watch it.
	StopScreen(screen string)
}
