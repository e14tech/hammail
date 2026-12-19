// Package prop estimates HF ionospheric path quality for Winlink RMS channel selection.
package prop

import (
	"fmt"
	"math"
	"time"
)

const (
	// QualityGood is the green path-quality tier (>= 60% reliability).
	QualityGood = "Good"
	// QualityFair is the amber path-quality tier (30-59% reliability).
	QualityFair = "Fair"
	// QualityPoor is the red path-quality tier (< 30% reliability).
	QualityPoor = "Poor"
)

// Request is one HF path evaluation.
type Request struct {
	From   Point
	To     Point
	Freq   float64 // Hz or MHz
	When   time.Time
	Solar  Conditions
	Engine string
}

// Result is the per-gateway propagation estimate.
type Result struct {
	Reliability int
	EstSNR      float64
	Quality     string
	Note        string
	MUF         float64
	FoF2        float64
	DistanceKm  float64
	Engine      string
}

// QualityFor maps a reliability percentage onto Good / Fair / Poor.
func QualityFor(reliability int) string {
	switch {
	case reliability >= 60:
		return QualityGood
	case reliability >= 30:
		return QualityFair
	default:
		return QualityPoor
	}
}

// Estimate computes path reliability with the selected engine.
// voacapl is used only when requested and available; otherwise the built-in model runs.
func Estimate(req Request) Result {
	if req.When.IsZero() {
		req.When = time.Now().UTC()
	} else {
		req.When = req.When.UTC()
	}
	if req.Solar.SFI <= 0 {
		req.Solar = DefaultConditions()
	}
	if req.Solar.SSN <= 0 {
		req.Solar.SSN = SSNFromSFI(req.Solar.SFI)
	}
	if req.Engine == EngineVOACAP && VoacaplAvailable() {
		if got, err := estimateVOACAP(req); err == nil {
			return got
		}
	}
	return EstimateBuiltin(req)
}

// EstimateBuiltin runs the pure-Go ionospheric model.
func EstimateBuiltin(req Request) Result {
	freq := freqMHz(req.Freq)
	dist := DistanceKm(req.From, req.To)
	res := Result{
		DistanceKm: dist,
		Engine:     EngineBuiltin,
	}
	if freq <= 0 {
		res.Note = "Missing frequency"
		res.Quality = QualityPoor
		return res
	}
	if freq >= 30 {
		return estimateVHF(res, freq, dist)
	}

	ssn := req.Solar.SSN
	kp := req.Solar.Kp
	if !req.Solar.HasKp && kp == 0 {
		kp = DefaultKp
	}

	hops := hopCount(dist)
	hopKm := dist / float64(hops)
	points := controlPoints(req.From, req.To, dist)

	minMUF := math.MaxFloat64
	minFoF2 := math.MaxFloat64
	chiSum := 0.0
	nightPoints := 0
	for _, p := range points {
		chi := SolarZenithDeg(p.Lat, p.Lon, req.When)
		lst := LocalSolarHours(p.Lon, req.When)
		fof2 := foF2MHz(p.Lat, chi, lst, ssn, kp)
		muf := fof2 * mufFactor(hopKm)
		if muf < minMUF {
			minMUF = muf
		}
		if fof2 < minFoF2 {
			minFoF2 = fof2
		}
		chiSum += chi
		if chi >= 90 {
			nightPoints++
		}
	}
	chi := chiSum / float64(len(points))
	res.MUF = minMUF
	res.FoF2 = minFoF2

	skipKm := skipDistanceKm(freq, minFoF2)
	inSkip := isHighBand(freq) && skipKm > 0 && dist < skipKm && dist >= groundWaveKm
	nvis := dist <= nvisMaxKm && freq < minFoF2
	ground := dist < groundWaveKm && isLowBand(freq)

	snr := 23.0 - 7.5*math.Log10(math.Max(dist, 40)/400)
	if hops > 1 {
		snr -= 3.5 * float64(hops-1)
	}
	absorp := dLayerAbsorptionDB(freq, chi, hops)
	snr -= absorp
	snr -= mufPenaltyDB(freq, minMUF)
	snr -= nightHighBandPenaltyDB(freq, chi)
	if inSkip {
		gap := (skipKm - dist) / math.Max(skipKm, 1)
		snr -= 12 + 16*gap
	}
	if nvis && isLowBand(freq) {
		snr += 4
	}
	if ground {
		snr += 8
	}

	res.EstSNR = snr
	res.Reliability = reliabilityFromSNR(snr)
	res.Quality = QualityFor(res.Reliability)
	res.Note = pathNote(freq, dist, chi, minMUF, minFoF2, absorp, inSkip, nvis, ground, nightPoints == len(points))
	return res
}

func estimateVHF(res Result, freq, dist float64) Result {
	_ = freq
	switch {
	case dist <= 40:
		res.EstSNR = 18
		res.Note = "VHF/UHF local path"
	case dist <= 80:
		res.EstSNR = 8
		res.Note = "VHF/UHF near line of sight"
	default:
		res.EstSNR = -8
		res.Note = "VHF/UHF beyond line of sight"
	}
	res.Reliability = reliabilityFromSNR(res.EstSNR)
	res.Quality = QualityFor(res.Reliability)
	return res
}

func pathNote(freq, dist, chi, muf, fof2, absorp float64, skip, nvis, ground, night bool) string {
	switch {
	case skip:
		return "Skip zone"
	case ground:
		return "Ground wave"
	case freq > muf && night && isHighBand(freq):
		return "Nighttime F2 collapse"
	case freq > muf:
		return "Above MUF"
	case absorp >= 8 && isLowBand(freq) && chi < 80:
		return "Daytime D-layer absorption"
	case nvis && isLowBand(freq):
		return "NVIS path"
	case freq <= fotFactor*muf && dist >= 400:
		return "Good F2 path"
	case freq <= muf:
		return "Near MUF"
	default:
		return fmt.Sprintf("foF2 %.1f MHz", fof2)
	}
}
