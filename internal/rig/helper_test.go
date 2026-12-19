package rig

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("HAMMAIL_RIGCTLD_HELPER") == "1" {
		os.Exit(runHelperRigctld(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func runHelperRigctld(args []string) int {
	if containsArg(args, "--list") || containsArg(args, "-l") {
		fmt.Print(sampleRigctldList)
		return 0
	}
	if containsArg(args, "--fail-early") {
		fmt.Fprintln(os.Stderr, "rig_open: no such serial port")
		return 2
	}

	port := 4532
	host := "127.0.0.1"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-t", "--port":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					port = n
				}
			}
		case "-T", "--listen-addr":
			if i+1 < len(args) {
				host = args[i+1]
			}
		}
	}

	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen: %v\n", err)
		return 2
	}
	fmt.Fprintln(os.Stderr, "helper-rigctld ready")
	freq := int64(14074000)
	mode := "USB"
	passband := 2400
	for {
		conn, err := ln.Accept()
		if err != nil {
			return 0
		}
		go func(conn net.Conn) {
			defer conn.Close()
			rd := bufio.NewReader(conn)
			for {
				line, err := rd.ReadString('\n')
				if err != nil {
					return
				}
				line = strings.TrimSpace(line)
				switch {
				case strings.HasPrefix(line, "F "):
					var hz float64
					fmt.Sscanf(line, "F %f", &hz)
					freq = int64(hz + 0.5)
					fmt.Fprint(conn, "RPRT 0\n")
				case line == "f":
					fmt.Fprintf(conn, "%d\n", freq)
				case line == "m":
					fmt.Fprintf(conn, "%s\n%d\n", mode, passband)
				case strings.HasPrefix(line, "T "):
					fmt.Fprint(conn, "RPRT 0\n")
				default:
					fmt.Fprint(conn, "RPRT -1\n")
				}
			}
		}(conn)
	}
}

func containsArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

const sampleRigctldList = ` Rig #  Mfg                    Model                   Version         Status      Macro
     1  Hamlib                 Dummy                   20221128.0      Stable      RIG_MODEL_DUMMY
     2  Hamlib                 NET rigctl              20230328.0      Stable      RIG_MODEL_NETRIGCTL
  1035  Yaesu                  FT-991                  20230328.15     Stable      RIG_MODEL_FT991
  3073  Icom                   IC-7300                 20230109.10     Stable      RIG_MODEL_IC7300
 29001  ADAT www.adat.ch       ADT-200A                20191206.0      Stable      RIG_MODEL_ADT_200A
`
