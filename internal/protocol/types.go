package protocol

type Peer struct {
	Name        string
	IP          string
	Port        int
	FingerPrint string
}

type TransferOffer struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
	Proof    string `json:"proof"`
}

type OfferResponse struct {
	Accepted bool   `json:"accpected"`
	Token    string `json:"token,omitempty"`
	Error    string `json:"error,omitempty"`
}
