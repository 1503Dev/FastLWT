package protocol

type Message struct {
	Protocol   string `json:"p"`
	PortRemote int    `json:"pr"`
	ClientID   string `json:"cid,omitempty"`
	Data       []byte `json:"d,omitempty"`
}
