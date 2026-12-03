package icmpprobe

import (
	"bufio"
	"context"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
)

func StreamWindow(ctx context.Context, ip netip.Addr, output io.Writer) (equipment.Code, bool) {
	cmd := exec.CommandContext(ctx, "/usr/bin/ping", "-n", "-O", "-W", "1", "--", ip.String())
	cmd.Env = []string{"LC_ALL=C"}
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = time.Second
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return equipment.Unavailable, false
	}
	defer out.Close()
	scanner := bufio.NewScanner(out)
	received := false
	for scanner.Scan() {
		line, reply := localPingRow(scanner.Text(), ip.String())
		if line == "" {
			continue
		}
		// ignored: A disconnected consumer makes output unneeded.
		if _, err := output.Write([]byte(line + "\r\n")); err != nil {
			// ignored: interrupt the producer before joining it.
			_ = cmd.Process.Signal(os.Interrupt)
			break
		}
		received = received || reply
	}
	err = cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		return equipment.RadioCodeDeadlineExceeded, received
	}
	if ctx.Err() != nil {
		return equipment.Cancelled, received
	}
	if err != nil || scanner.Err() != nil {
		return equipment.Unavailable, received
	}
	return equipment.OK, received
}

var linuxPingReply = regexp.MustCompile(`^([0-9]+) bytes from (.+): icmp_seq=([0-9]+) ttl=([0-9]+) time([=<])([0-9.]+) ms`)
var linuxPingLoss = regexp.MustCompile(`^no answer yet for icmp_seq=([0-9]+)$`)

func localPingRow(line, target string) (string, bool) {
	if reply := linuxPingReply.FindStringSubmatch(line); reply != nil {
		return reply[3] + "  " + reply[2] + "  " + reply[1] + "  " + reply[4] + "  " + reply[6] + "ms", true
	}
	if miss := linuxPingLoss.FindStringSubmatch(line); miss != nil {
		return miss[1] + "  " + target + "  timeout", false
	}
	if strings.Contains(line, " packets transmitted, ") || strings.HasPrefix(line, "rtt ") {
		return line, false
	}
	return "", false
}
