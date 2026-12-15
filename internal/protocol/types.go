package protocol

type Peer struct {
	Name        string
	IP          string
	Port        int
	FingerPrint string
}

type TransferOffer struct {
	Version int         `json:"version"`
	Sender  string      `json:"sender"`
	Files   []FileEntry `json:"files"`
	Proof   string      `json:"proof"`
}

type OfferResponse struct {
	Accepted bool   `json:"accepted"`
	Token    string `json:"token,omitempty"`
	Name     string `json:"name,omitempty"`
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
