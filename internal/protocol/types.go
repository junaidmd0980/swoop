package protocol

type Peer struct {
	Name        string
	IP          string
	Port        int
	FingerPrint string
}

type TransferOffer struct {
	Version int `json:"version"`
	Files   []FileEntry
	Proof   string `json:"proof"`
}

type OfferResponse struct {
	Accepted bool   `json:"accepted"`
	Token    string `json:"token,omitempty"`
	Error    string `json:"error,omitempty"`
}

type FileEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Progress struct {
	Phase        string
	File         string
	Index, Count int
	Done, Total  int64
}
