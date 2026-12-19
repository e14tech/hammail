package prop

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// EngineBuiltin selects the pure-Go estimator.
	EngineBuiltin = "builtin"
	// EngineVOACAP selects voacapl when it is installed.
	EngineVOACAP = "voacapl"
)

// VoacaplAvailable reports whether voacapl and an itshfbc data directory are present.
func VoacaplAvailable() bool {
	if _, err := exec.LookPath("voacapl"); err != nil {
		return false
	}
	return findITSHFBC() != ""
}

func findITSHFBC() string {
	candidates := []string{
		strings.TrimSpace(os.Getenv("ITSHFBC")),
		filepath.Join(os.Getenv("HOME"), "itshfbc"),
		"/usr/share/itshfbc",
		"/usr/local/share/itshfbc",
	}
	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		if st, err := os.Stat(filepath.Join(dir, "run")); err == nil && st.IsDir() {
			return dir
		}
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			if _, err := os.Stat(filepath.Join(dir, "itshfbc.run")); err == nil {
				return dir
			}
		}
	}
	return ""
}

func estimateVOACAP(req Request) (Result, error) {
	bin, err := exec.LookPath("voacapl")
	if err != nil {
		return Result{}, err
	}
	itshfbc := findITSHFBC()
	if itshfbc == "" {
		return Result{}, fmt.Errorf("itshfbc directory not found")
	}
	runDir, err := os.MkdirTemp("", "hammail-voacap-*")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(runDir)

	inName := "hammail.dat"
	outName := "hammail.out"
	if err := os.WriteFile(filepath.Join(runDir, inName), []byte(voacapInput(req)), 0o600); err != nil {
		return Result{}, err
	}

	ctxTimeout := 8 * time.Second
	cmd := exec.Command(bin, "-s", "--run-dir", runDir, itshfbc, inName, outName)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err := <-done:
		if err != nil {
			return Result{}, fmt.Errorf("voacapl: %w", err)
		}
	case <-time.After(ctxTimeout):
		_ = cmd.Process.Kill()
		return Result{}, fmt.Errorf("voacapl timed out")
	}

	body, err := os.ReadFile(filepath.Join(runDir, outName))
	if err != nil {
		return Result{}, err
	}
	rel, snr, err := parseVOACAPOutput(body)
	if err != nil {
		return Result{}, err
	}
	reliability := int(rel*100 + 0.5)
	if reliability > 100 {
		reliability = 100
	}
	if reliability < 0 {
		reliability = 0
	}
	note := "VOACAP path"
	if reliability < 30 {
		note = "VOACAP low reliability"
	} else if reliability >= 60 {
		note = "VOACAP usable path"
	}
	return Result{
		Reliability: reliability,
		EstSNR:      snr,
		Quality:     QualityFor(reliability),
		Note:        note,
		DistanceKm:  DistanceKm(req.From, req.To),
		Engine:      EngineVOACAP,
	}, nil
}

func voacapInput(req Request) string {
	when := req.When.UTC()
	freq := freqMHz(req.Freq)
	ssn := req.Solar.SSN
	if ssn <= 0 {
		ssn = SSNFromSFI(req.Solar.SFI)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "LINEMAX      55       NUMBER OF LINES-PER-PAGE\n")
	fmt.Fprintf(&b, "COEFFS    CCIR\n")
	fmt.Fprintf(&b, "TIME          %2d   %2d    1    1\n", when.Hour(), when.Hour())
	fmt.Fprintf(&b, "MONTH      %d %2d.00\n", when.Year(), int(when.Month()))
	fmt.Fprintf(&b, "SUNSPOT    %.0f.\n", ssn)
	fmt.Fprintf(&b, "LABEL     HamMail TX              HamMail RX\n")
	fmt.Fprintf(&b, "CIRCUIT   %s    %s  S     0\n", voacapCoord(req.From), voacapCoord(req.To))
	fmt.Fprintf(&b, "SYSTEM       1. 145. 0.10  90. 10.0 3.00 0.10\n")
	fmt.Fprintf(&b, "FPROB      1.00 1.00 1.00 0.00\n")
	fmt.Fprintf(&b, "ANTENNA       1    1    2   30     0.000[default/const17.voa  ]  0.0    0.1000\n")
	fmt.Fprintf(&b, "ANTENNA       2    2    2   30     0.000[default/const17.voa  ]  0.0    0.0000\n")
	fmt.Fprintf(&b, "FREQUENCY %.2f 0.00 0.00 0.00 0.00 0.00 0.00 0.00 0.00 0.00 0.00\n", freq)
	fmt.Fprintf(&b, "METHOD       30    0\n")
	fmt.Fprintf(&b, "EXECUTE\n")
	fmt.Fprintf(&b, "QUIT\n")
	return b.String()
}

func voacapCoord(p Point) string {
	ns, lat := "N", p.Lat
	if lat < 0 {
		ns, lat = "S", -lat
	}
	ew, lon := "E", p.Lon
	if lon < 0 {
		ew, lon = "W", -lon
	}
	return fmt.Sprintf("%6.2f%s %7.2f%s", lat, ns, lon, ew)
}

func parseVOACAPOutput(data []byte) (rel float64, snr float64, err error) {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var gotRel, gotSNR bool
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToUpper(fields[0])
		switch key {
		case "REL", "REL.":
			if v, ok := firstFloat(fields[1:]); ok {
				rel = v
				if rel > 1 {
					rel = rel / 100
				}
				gotRel = true
			}
		case "SNR", "SNRDB", "SNRDBW", "SNRW":
			if v, ok := firstFloat(fields[1:]); ok {
				snr = v
				gotSNR = true
			}
		}
	}
	if !gotRel {
		return 0, 0, fmt.Errorf("voacapl output missing REL")
	}
	if !gotSNR {
		snr = snrRequired + snrSigma*invNormApprox(rel)
	}
	return rel, snr, nil
}

func firstFloat(fields []string) (float64, bool) {
	for _, f := range fields {
		f = strings.TrimRight(f, "%")
		v, err := strconv.ParseFloat(f, 64)
		if err == nil {
			return v, true
		}
	}
	return 0, false
}

func invNormApprox(p float64) float64 {
	if p <= 0.001 {
		return -3
	}
	if p >= 0.999 {
		return 3
	}
	// Coarse inverse CDF for fallback SNR only.
	return (p - 0.5) * 4
}
