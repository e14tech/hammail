package session

import (
	"context"
	"net"

	"github.com/la5nta/wl2k-go/transport/telnet"

	"github.com/e14tech/hammail/internal/config"
)

// TelnetDialer connects to a Winlink CMS or telnet peer.
type TelnetDialer struct {
	// Password is the telnet login password. Empty uses the CMS default.
	Password string
}

// Dial implements Dialer using wl2k-go telnet.
func (d TelnetDialer) Dial(ctx context.Context, req DialRequest) (net.Conn, error) {
	addr := req.Address
	if addr == "" {
		addr = config.DefaultCMSAddress
	}
	password := d.Password
	if password == "" {
		password = telnet.CMSPassword
	}
	return telnet.DialContext(ctx, addr, req.MyCall, password)
}
