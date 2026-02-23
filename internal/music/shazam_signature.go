package music

import (
	"encoding/base64"
	"math"
	"math/cmplx"

	"gonum.org/v1/gonum/dsp/fourier"
)

const (
	dataURIPrefix = "data:audio/vnd.shazam.sig;base64,"
	sampleRateHz  = 16000
	windowSize    = 2048
	stepSamples   = 128
	numFFTs       = 256
	fftBins       = 1025
)

// frequencyBand constants (match Shazam)
const (
	band250_520   = 0
	band520_1450  = 1
	band1450_3500 = 2
	band3500_5500 = 3
)

// maxPeaksPerBand caps peaks per band to avoid API 413 Payload Too Large.
const maxPeaksPerBand = 500

type frequencyPeak struct {
	fftPassNumber           int
	peakMagnitude           uint16
	correctedPeakFrequencyBin uint16
}

type shazamSignature struct {
	sampleRateHz             int
	numberSamples            int
	frequencyBandToSoundPeaks map[int][]frequencyPeak
}

func generateShazamSignature(samples []float64) (string, int, error) {
	// Use up to 8 seconds to keep signature payload under API limit (413); if longer, take middle 8s
	maxLen := 8 * sampleRateHz
	if len(samples) > maxLen {
		mid := len(samples) / 2
		lo := mid - 4*sampleRateHz
		if lo < 0 {
			lo = 0
		}
		hi := lo + maxLen
		if hi > len(samples) {
			hi = len(samples)
			lo = hi - maxLen
			if lo < 0 {
				lo = 0
			}
		}
		samples = samples[lo:hi]
	}
	if len(samples) > maxLen {
		samples = samples[:maxLen]
	}

	sig := &shazamSignature{
		sampleRateHz:             sampleRateHz,
		numberSamples:            len(samples),
		frequencyBandToSoundPeaks: make(map[int][]frequencyPeak),
	}

	hanning := make([]float64, windowSize)
	for i := 0; i < windowSize; i++ {
		hanning[i] = 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(windowSize-1)))
	}

	ringSamples := make([]float64, windowSize)
	fftOuts := make([][]float64, numFFTs)
	for i := range fftOuts {
		fftOuts[i] = make([]float64, fftBins)
	}
	spreadOuts := make([][]float64, numFFTs)
	for i := range spreadOuts {
		spreadOuts[i] = make([]float64, fftBins)
	}

	fft := fourier.NewFFT(windowSize)
	pos := 0
	numSpreadDone := 0

	for i := 0; i+stepSamples <= len(samples); i += stepSamples {
		batch := samples[i : i+stepSamples]
		copy(ringSamples[pos:], batch)
		pos = (pos + stepSamples) % windowSize

		windowed := make([]float64, windowSize)
		for j := 0; j < windowSize; j++ {
			windowed[j] = ringSamples[(pos+j)%windowSize] * hanning[j]
		}

		// Real FFT -> magnitude spectrum (N/2+1 bins)
		coeff := fft.Coefficients(nil, windowed)
		mag := make([]float64, len(coeff))
		for j := 0; j < len(coeff); j++ {
			mag[j] = cmplx.Abs(coeff[j])
		}
		if len(mag) > fftBins {
			mag = mag[:fftBins]
		} else if len(mag) < fftBins {
			for len(mag) < fftBins {
				mag = append(mag, 0)
			}
		}

		idx := numSpreadDone % numFFTs
		copy(fftOuts[idx], mag)
		copy(spreadOuts[idx], mag)
		numSpreadDone++

		if numSpreadDone >= 46 {
			doPeakRecognition(sig, fftOuts, spreadOuts, numSpreadDone)
		}
	}

	uri, sampleMs, err := sig.encodeToURI()
	if err != nil {
		return "", 0, err
	}
	return uri, sampleMs, nil
}

func doPeakRecognition(sig *shazamSignature, fftOuts, spreadOuts [][]float64, numSpreadDone int) {
	mod := func(a, b int) int {
		r := a % b
		if r < 0 {
			return r + b
		}
		return r
	}
	idx46 := mod(numSpreadDone-46, numFFTs)
	idx49 := mod(numSpreadDone-49, numFFTs)
	fft46 := fftOuts[idx46]
	fft49 := fftOuts[idx49]
	for binPos := 1; binPos < len(fft46)-1; binPos++ {
		m46 := fft46[binPos]
		if m46 < 1.0/64 {
			continue
		}
		// Node: fftMinus46[binPosition] >= fftMinus49[binPosition - 1]
		if binPos-1 >= len(fft49) || m46 < fft49[binPos-1] {
			continue
		}
		// Neighbors in fftMinus49 at binPosition + offset (node: fftMinus49[binPosition + neighborOffset])
		maxNeighbor := 0.0
		for _, off := range []int{-10, -7, -4, -3, 1, 2, 5, 8} {
			j := binPos + off
			if j >= 0 && j < len(fft49) {
				v := fft49[j]
				if v > maxNeighbor {
					maxNeighbor = v
				}
			}
		}
		if m46 <= maxNeighbor {
			continue
		}
		// Node: spreadFFTsOutput.list[pyMod(spreadFFTsOutput.position + otherOffset, bufferSize)]![binPosition - 1]
		maxOther := maxNeighbor
		for _, off := range []int{-53, -45, 165, 172, 179, 186, 193, 200, 214, 221, 228, 235, 242, 249} {
			o := mod(numSpreadDone+off, numFFTs)
			if o >= 0 && o < len(spreadOuts) && binPos-1 < len(spreadOuts[o]) {
				v := spreadOuts[o][binPos-1]
				if v > maxOther {
					maxOther = v
				}
			}
		}
		if m46 <= maxOther {
			continue
		}

		fftNumber := numSpreadDone - 46
		magLog := math.Log(math.Max(1.0/64, m46))*1477.3 + 6144
		peakMag := uint16(math.Round(magLog)) & 0xFFFF
		magBefore := math.Log(math.Max(1.0/64, fft46[binPos-1]))*1477.3 + 6144
		magAfter := math.Log(math.Max(1.0/64, fft46[binPos+1]))*1477.3 + 6144
		peakVar1 := magLog*2 - magBefore - magAfter
		if peakVar1 <= 0 {
			continue
		}
		peakVar2 := (magAfter - magBefore) * 32 / peakVar1
		correctedBin := (binPos*64 + int(math.Round(peakVar2))) & 0xFFFF
		freqHz := float64(correctedBin) * (float64(sampleRateHz) / 2 / 1024 / 64)

		var band int
		switch {
		case freqHz < 250:
			continue
		case freqHz < 520:
			band = band250_520
		case freqHz < 1450:
			band = band520_1450
		case freqHz < 3500:
			band = band1450_3500
		case freqHz <= 5500:
			band = band3500_5500
		default:
			continue
		}

		if len(sig.frequencyBandToSoundPeaks[band]) >= maxPeaksPerBand {
			continue
		}
		sig.frequencyBandToSoundPeaks[band] = append(sig.frequencyBandToSoundPeaks[band], frequencyPeak{
			fftPassNumber:           fftNumber,
			peakMagnitude:           peakMag,
			correctedPeakFrequencyBin: uint16(correctedBin),
		})
	}
}

func (s *shazamSignature) encodeToURI() (string, int, error) {
	bin := s.encodeToBinary()
	sampleMs := int(float64(s.numberSamples) / float64(s.sampleRateHz) * 1000)
	return dataURIPrefix + base64.StdEncoding.EncodeToString(bin), sampleMs, nil
}

func (s *shazamSignature) encodeToBinary() []byte {
	// RawSignatureHeader: magic1=0xcafe2580, magic2=0x94119c00, sampleRate 16000 -> id 3 << 27, etc.
	sampleRateID := 3 // 16000
	header := []uint32{
		0xcafe2580,
		0, // crc32 filled later
		0, // sizeMinusHeader filled later
		0x94119c00,
		0, 0, 0,
		uint32(sampleRateID) << 27,
		0, 0,
		uint32(s.numberSamples + int(float64(s.sampleRateHz)*0.24)),
		(15 << 19) + 0x40000,
	}

	var contents []byte
	bands := []int{band250_520, band520_1450, band1450_3500, band3500_5500}
	for _, band := range bands {
		peaks := s.frequencyBandToSoundPeaks[band]
		if len(peaks) == 0 {
			continue
		}
		var peaksBuf []byte
		fftPass := 0
		for _, p := range peaks {
			if p.fftPassNumber < fftPass {
				continue
			}
			delta := p.fftPassNumber - fftPass
			if delta >= 0xFF {
				peaksBuf = append(peaksBuf, 0xFF)
				peaksBuf = appendUint32LE(peaksBuf, uint32(p.fftPassNumber))
				fftPass = p.fftPassNumber
				delta = 0
			}
			peaksBuf = append(peaksBuf, byte(delta))
			peaksBuf = appendUint16LE(peaksBuf, p.peakMagnitude-1)
			peaksBuf = appendUint16LE(peaksBuf, p.correctedPeakFrequencyBin-1)
			fftPass = p.fftPassNumber
		}
		contents = append(contents, appendUint32LE(nil, 0x60030040+uint32(band))...)
		contents = append(contents, appendUint32LE(nil, uint32(len(peaksBuf)))...)
		contents = append(contents, peaksBuf...)
		pad := (4 - (len(peaksBuf) % 4)) % 4
		for i := 0; i < pad; i++ {
			contents = append(contents, 0)
		}
	}

	header[2] = uint32(len(contents) + 8)
	headerBytes := writeUint32LE(header)
	full := append(headerBytes, appendUint32LE(nil, 0x40000000)...)
	full = append(full, appendUint32LE(nil, uint32(len(contents)+8))...)
	full = append(full, contents...)
	crc := crc32Go(full[8:])
	header[1] = crc
	copy(full, writeUint32LE(header))
	return full
}

func appendUint32LE(b []byte, v uint32) []byte {
	return append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}
func appendUint16LE(b []byte, v uint16) []byte {
	return append(b, byte(v), byte(v>>8))
}
func writeUint32LE(u []uint32) []byte {
	b := make([]byte, 0, len(u)*4)
	for _, v := range u {
		b = append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	}
	return b
}

func crc32Go(data []byte) uint32 {
	table := make([]uint32, 256)
	for n := 0; n < 256; n++ {
		c := uint32(n)
		for k := 0; k < 8; k++ {
			if (c & 1) != 0 {
				c = 0xEDB88320 ^ (c >> 1)
			} else {
				c = c >> 1
			}
		}
		table[n] = c
	}
	crc := uint32(0xFFFFFFFF)
	for i := 0; i < len(data); i++ {
		crc = (crc >> 8) ^ table[(crc^uint32(data[i]))&0xFF]
	}
	return crc ^ 0xFFFFFFFF
}

// Ensure we don't have unused import
