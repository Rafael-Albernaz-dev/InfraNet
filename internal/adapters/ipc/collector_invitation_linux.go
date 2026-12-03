package ipc

import (
	"context"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/collectorssh"
	"infradesktop/internal/modules/foundation"
)

// RedeemCollectorInvitation authenticates a single redemption using a memory-only signer.
func RedeemCollectorInvitation(
	ctx context.Context, endpoint CollectorEndpoint, signer ssh.Signer, hostKey ssh.PublicKey, q Request,
) Response {
	ctx, cancel := context.WithTimeout(ctx, RequestBudget(q.Op))
	defer cancel()
	if q.Op != "access.invite-redeem" {
		return Response{Code: foundation.Invalid}
	}
	server := collectorssh.Server{Host: endpoint.Host, Port: endpoint.Port}
	client, err := server.Open(ctx, &ssh.ClientConfig{
		User: "infranet-collector", HostKeyCallback: ssh.FixedHostKey(hostKey),
		HostKeyAlgorithms: preferredCollectorHostKey(hostKey),
		Auth:              []ssh.AuthMethod{ssh.PublicKeys(signer)},
	})
	if err != nil {
		return Response{Code: foundation.Unavailable}
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()
	return redeemCollectorInvitation(client, q)
}

func redeemCollectorInvitation(client *ssh.Client, q Request) Response {
	session, err := client.NewSession()
	if err != nil {
		return Response{Code: foundation.Unavailable}
	}
	defer session.Close()
	in, err := session.StdinPipe()
	if err != nil {
		return Response{Code: foundation.Unavailable}
	}
	defer in.Close()
	out, err := session.StdoutPipe()
	if err != nil {
		return Response{Code: foundation.Unavailable}
	}
	q.RequestID, err = RandomID()
	if err != nil || session.Start("relay") != nil {
		return Response{Code: foundation.Unavailable}
	}
	q.Capability, q.Version, q.ContractRevision = relayCapabilityPlaceholder, 1, ProductRevision
	response, err := requestResponse(in, out, q)
	if err != nil {
		return Response{Code: foundation.Unavailable}
	}
	if response.Code == foundation.OK && (response.Data == nil || response.Data.ContractRevision != ProductRevision) {
		return Response{Code: foundation.Version}
	}
	return response
}

func preferredCollectorHostKey(key ssh.PublicKey) []string {
	if key.Type() == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{key.Type()}
}
