package prop

import (
	"math"
	"time"
)

const (
	singleHopMaxKm = 3750.0
	controlPointKm = 2000.0
	f2HeightKm     = 320.0
	fotFactor      = 0.85
	snrRequired    = 6.0
	snrSigma       = 9.0
	nvisMaxKm      = 500.0
	groundWaveKm   = 75.0
)

// SolarZenithDeg returns the solar zenith angle in degrees at lat/lon and UTC time.
func SolarZenithDeg(lat, lon float64, when time.Time) float64 {
	when = when.UTC()
	doy := float64(when.YearDay())
	hour := float64(when.Hour()) + float64(when.Minute())/60 + float64(when.Second())/3600

	gamma := 2 * math.Pi / 365.0 * (doy - 1 + (hour-12)/24)
	decl := 0.006918 - 0.399912*math.Cos(gamma) + 0.070257*math.Sin(gamma) -
		0.006758*math.Cos(2*gamma) + 0.000907*math.Sin(2*gamma) -
		0.002697*math.Cos(3*gamma) + 0.00148*math.Sin(3*gamma)
	eqtime := 229.18 * (0.000075 + 0.001868*math.Cos(gamma) - 0.032077*math.Sin(gamma) -
		0.014615*math.Cos(2*gamma) - 0.040849*math.Sin(2*gamma))

	tst := hour*60 + eqtime + 4*lon
	ha := rad(tst/4 - 180)
	latR := rad(lat)
	cosZen := math.Sin(latR)*math.Sin(decl) + math.Cos(latR)*math.Cos(decl)*math.Cos(ha)
	if cosZen > 1 {
		cosZen = 1
	}
	if cosZen < -1 {
		cosZen = -1
	}
	return math.Acos(cosZen) * 180 / math.Pi
}

// LocalSolarHours returns local mean solar time in hours [0, 24).
func LocalSolarHours(lon float64, when time.Time) float64 {
	when = when.UTC()
	hour := float64(when.Hour()) + float64(when.Minute())/60 + float64(when.Second())/3600
	lst := hour + lon/15
	for lst < 0 {
		lst += 24
	}
	for lst >= 24 {
		lst -= 24
	}
	return lst
}

func hopCount(distKm float64) int {
	if distKm < singleHopMaxKm {
		return 1
	}
	n := int(math.Ceil(distKm / 3500.0))
	if n < 2 {
		n = 2
	}
	if n > 6 {
		n = 6
	}
	return n
}

func controlPoints(from, to Point, distKm float64) []Point {
	if distKm < singleHopMaxKm {
		return []Point{Midpoint(from, to)}
	}
	d := controlPointKm
	if distKm < 2*controlPointKm {
		d = distKm / 2
	}
	return []Point{
		PointAlong(from, to, d),
		PointAlong(from, to, distKm-d),
	}
}

func foF2MHz(lat, chi, lst, ssn, kp float64) float64 {
	alat := math.Abs(lat)
	latFac := 0.80 + 0.20*math.Cos(rad(alat))
	day := (4.4 + 0.055*ssn) * latFac
	night := (2.5 + 0.021*ssn) * latFac

	var fof2 float64
	if chi < 90 {
		mu := math.Cos(rad(chi))
		if mu < 0 {
			mu = 0
		}
		w := math.Pow(mu, 0.40)
		fof2 = night + (day-night)*w
	} else {
		// Gradual post-sunset decay with a pre-dawn minimum near 04:30 local solar time.
		dip := 0.5 * (1 + math.Cos(2*math.Pi*(lst-4.5)/24))
		fof2 = night * (1 - 0.24*dip)
		if chi < 102 {
			twilight := (102 - chi) / 12
			lit := night + (day-night)*0.20
			fof2 = fof2 + (lit-fof2)*twilight
		}
	}

	if kp >= 5 {
		latStorm := 0.40 + 0.60*(alat/90)
		depress := 1 - 0.08*(kp-4)*latStorm
		if depress < 0.45 {
			depress = 0.45
		}
		fof2 *= depress
	}
	if fof2 < 1.2 {
		fof2 = 1.2
	}
	return fof2
}

func mufFactor(hopKm float64) float64 {
	if hopKm < 1 {
		return 1
	}
	delta := hopKm / (2 * earthRadiusKm)
	numer := earthRadiusKm * math.Sin(delta)
	denom := f2HeightKm + earthRadiusKm*(1-math.Cos(delta))
	theta := math.Atan2(numer, denom)
	c := math.Cos(theta)
	if c < 0.12 {
		c = 0.12
	}
	return 1 / c
}

func skipDistanceKm(freqMHz, foF2 float64) float64 {
	if foF2 <= 0 || freqMHz <= foF2 {
		return 0
	}
	need := freqMHz / foF2
	if mufFactor(4000) < need {
		return 4000
	}
	lo, hi := 40.0, 4000.0
	for i := 0; i < 28; i++ {
		mid := (lo + hi) / 2
		if mufFactor(mid) < need {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

func dLayerAbsorptionDB(freqMHz, chi float64, hops int) float64 {
	if chi >= 90 || freqMHz <= 0 {
		return 0
	}
	mu := math.Cos(rad(chi))
	if mu <= 0 {
		return 0
	}
	denom := (freqMHz + 1.4) * (freqMHz + 1.4)
	return float64(hops) * 560.0 * mu / denom
}

func mufPenaltyDB(freqMHz, muf float64) float64 {
	if muf <= 0 {
		return 40
	}
	fot := fotFactor * muf
	if freqMHz <= fot {
		return 0
	}
	if freqMHz <= muf {
		span := muf - fot
		if span < 0.1 {
			span = 0.1
		}
		return 5.0 * (freqMHz - fot) / span
	}
	ratio := freqMHz / muf
	return 5.0 + 28.0*math.Log(ratio)/math.Log(1.15)
}

func nightHighBandPenaltyDB(freqMHz, chi float64) float64 {
	if freqMHz < 13.5 || chi < 90 {
		return 0
	}
	extra := (freqMHz - 13.5) * 0.7
	dark := (chi - 90) / 20
	if dark > 1 {
		dark = 1
	}
	return extra * dark
}

func normalCDF(x float64) float64 {
	return 0.5 * (1 + math.Erf(x/math.Sqrt2))
}

func reliabilityFromSNR(snr float64) int {
	p := normalCDF((snr - snrRequired) / snrSigma)
	rel := int(math.Round(100 * p))
	if rel < 0 {
		return 0
	}
	if rel > 100 {
		return 100
	}
	return rel
}

func freqMHz(freq float64) float64 {
	if freq >= 1e5 {
		return freq / 1e6
	}
	if freq >= 500 {
		return freq / 1e3
	}
	return freq
}

func isLowBand(freqMHz float64) bool {
	return freqMHz > 0 && freqMHz < 8.0
}

func isHighBand(freqMHz float64) bool {
	return freqMHz >= 13.5
}
