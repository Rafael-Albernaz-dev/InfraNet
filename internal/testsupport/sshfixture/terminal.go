package sshfixture

import "golang.org/x/crypto/ssh"

func (s *Server) acceptPTY(req *ssh.Request) {
	var data struct {
		Term       string
		Columns    uint32
		Rows       uint32
		PixelWidth uint32
		PixelRows  uint32
		Modes      string
	}
	err := ssh.Unmarshal(req.Payload, &data)
	if err == nil && s.config.OnPTY != nil {
		s.config.OnPTY(data.Term, data.Columns, data.Rows)
	}
	// ignored: a fixture client may disconnect before receiving the reply.
	_ = req.Reply(err == nil, nil)
}

func (s *Server) serveTerminal(ch ssh.Channel, request *ssh.Request, updates <-chan *ssh.Request) {
	if request.Reply(true, nil) != nil {
		return
	}
	go s.watchTerminalResize(updates)
	s.config.Terminal(ch)
}

func (s *Server) watchTerminalResize(updates <-chan *ssh.Request) {
	for update := range updates {
		var resize struct{ Columns, Rows, PixelWidth, PixelRows uint32 }
		ok := update.Type == "window-change" && ssh.Unmarshal(update.Payload, &resize) == nil
		if ok && s.config.OnResize != nil {
			s.config.OnResize(resize.Columns, resize.Rows)
		}
		// ignored: window-change normally requests no reply.
		_ = update.Reply(ok, nil)
	}
}
