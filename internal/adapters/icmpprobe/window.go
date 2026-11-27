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

func StreamWindow(ctx context.Context, ip netip.Addr, output io.Writer) equipment.Code {
	cmd := exec.CommandContext(ctx, "/usr/bin/ping", "-n", "-O", "-W", "1", "--", ip.String())
	cmd.Env = []string{"LC_ALL=C"}
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = time.Second
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return equipment.Unavailable
	}
	defer out.Close()
	scanner := bufio.NewScanner(out)
	for scanner.Scan() {
		line := localPingRow(scanner.Text(), ip.String())
		if line == "" {
			continue
		}
		// ignored: A disconnected consumer makes output unneeded.
		if _, err := output.Write([]byte(line + "\r\n")); err != nil {
			// ignored: interrupt the producer before joining it.
			_ = cmd.Process.Signal(os.Interrupt)
			break
		}
	}
	err = cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		return equipment.RadioCodeDeadlineExceeded
	}
	if ctx.Err() != nil {
		return equipment.Cancelled
	}
	if err != nil || scanner.Err() != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

var linuxPingReply = regexp.MustCompile(`^([0-9]+) bytes from (.+): icmp_seq=([0-9]+) ttl=([0-9]+) time([=<])([0-9.]+) ms`)
var linuxPingLoss = regexp.MustCompile(`^no answer yet for icmp_seq=([0-9]+)$`)

func localPingRow(line, target string) string {
	if reply := linuxPingReply.FindStringSubmatch(line); reply != nil {
		return reply[3] + "  " + reply[2] + "  " + reply[1] + "  " + reply[4] + "  " + reply[6] + "ms"
	}
	if miss := linuxPingLoss.FindStringSubmatch(line); miss != nil {
		return miss[1] + "  " + target + "  timeout"
	}
	if strings.Contains(line, " packets transmitted, ") || strings.HasPrefix(line, "rtt ") {
		return line
	}
	return ""
}
