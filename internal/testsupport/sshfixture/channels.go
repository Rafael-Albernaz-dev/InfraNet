package sshfixture

import (
	"time"

	"golang.org/x/crypto/ssh"
)

func (s *Server) handleChannels(channels <-chan ssh.NewChannel, peerDone <-chan struct{}) {
	for channel := range channels {
		if channel.ChannelType() != "session" {
			// ignored: best-effort rejection of non-session channel in test fixture.
			_ = channel.Reject(ssh.Prohibited, "only session")
			continue
		}
		ch, reqs, err := channel.Accept()
		if err != nil {
			continue
		}
		s.handleSession(ch, reqs, peerDone)
	}
}
func (s *Server) handleSession(ch ssh.Channel, reqs <-chan *ssh.Request, peerDone <-chan struct{}) {
	defer ch.Close()
	for req := range reqs {
		if s.config.Terminal != nil && req.Type == "pty-req" {
			s.acceptPTY(req)
			continue
		}
		if s.config.Terminal != nil && req.Type == "shell" {
			s.serveTerminal(ch, req, reqs)
			return
		}
		if req.Type != "exec" {
			// ignored: fixture rejects non-exec session requests.
			_ = req.Reply(false, nil)
			continue
		}
		var exec struct{ Command string }
		if ssh.Unmarshal(req.Payload, &exec) != nil {
			// ignored: malformed exec payload in fixture.
			_ = req.Reply(false, nil)
			return
		}
		s.Commands.Add(1)
		// ignored: exec reply error stops once session writes fail.
		_ = req.Reply(true, nil)
		if s.config.Stream != nil && s.config.Stream(exec.Command, ch) {
			return
		}
		if !s.waitForCommand(exec.Command, peerDone) {
			return
		}
		if s.config.DisconnectCommand != nil && s.config.DisconnectCommand(exec.Command) {
			return
		}
		s.writeCommandResult(ch, exec.Command)
		return
	}
}
func (s *Server) waitForCommand(command string, peerDone <-chan struct{}) bool {
	if s.config.Hold != nil {
		select {
		case <-s.config.Hold:
		case <-peerDone:
			return false
		case <-s.closed:
			return false
		}
	}
	if delay := s.commandDelay(command); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-peerDone:
			return false
		case <-s.closed:
			return false
		}
	}
	return true
}
func (s *Server) writeCommandResult(ch ssh.Channel, command string) {
	out, ok := s.output(command)
	status := s.config.ExitStatus
	if !ok {
		status = 1
	}
	// ignored: the cancellation under test may have closed the synthetic peer.
	_, err := ch.Stderr().Write([]byte(s.config.Stderr))
	if err != nil {
		return
	}
	// ignored: the cancellation under test may have closed the synthetic peer.
	_, err = ch.Write([]byte(out))
	if err != nil {
		return
	}
	// ignored: no receiver remains after cancellation; session cleanup still runs.
	_, err = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
	if err != nil {
		return
	}
}
