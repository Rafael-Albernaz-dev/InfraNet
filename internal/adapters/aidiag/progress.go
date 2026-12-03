package aidiag

type AskPhase string

const (
	PhasePrepare AskPhase = "prepare"
	PhaseConnect AskPhase = "connect"
	PhaseTool    AskPhase = "tool"
	PhaseWrite   AskPhase = "write"
)

func (p AskPhase) Label() string {
	switch p {
	case PhasePrepare:
		return "Preparando os dados"
	case PhaseConnect:
		return "Conectando ao MCP"
	default:
		return "Escrevendo a resposta"
	}
}

func (p AskPhase) Result() string {
	switch p {
	case PhasePrepare:
		return "Falhou na preparação dos dados"
	case PhaseConnect:
		return "Falhou na conexão ao MCP"
	default:
		return "Falhou na escrita da resposta"
	}
}

type Progress struct {
	Phase   AskPhase `json:"phase"`
	Done    bool     `json:"done"`
	Tool    string   `json:"tool,omitempty"`
	Target  string   `json:"target,omitempty"`
	Window  string   `json:"window,omitempty"`
	Thought string   `json:"thought,omitempty"`

	toolFailed bool
}

func (req AskRequest) report(progress Progress) {
	if req.Progress != nil {
		req.Progress(progress)
	}
}
