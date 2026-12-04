package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
)

type BitReader struct {
	data []byte
	pos  int
}

func (br *BitReader) ReadBit() int {
	byteIdx := br.pos / 8
	bitIdx := 7 - (br.pos % 8)
	bit := (br.data[byteIdx] >> bitIdx) & 1
	br.pos++
	return int(bit)

}

func (br *BitReader) ReadBits(n int) uint32 {
	var val uint32
	for i := 0; i < n; i++ {
		val = (val << 1) | uint32(br.ReadBit())
	}
	return val
}

func (br *BitReader) ReadUE() uint32 { // Exp-Golomb unsigned
	zeros := 0
	for br.ReadBit() == 0 {
		zeros++
	}
	if zeros == 0 {
		return 0
	}
	return (1 << zeros) - 1 + br.ReadBits(zeros)
}

var file, _ = os.Create("mout.avi")

func printTohex(val []byte) {
	fmt.Printf("%X\n", val)
}

func toBytes(val uint32) []byte {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, val)
	return buf

}

func tou32(val []byte) uint32 {
	return binary.BigEndian.Uint32(val)
}

func getSclen(content []byte, idx int) int {
	scLen := 0

	if content[idx] == 0 && content[idx+1] == 0 {
		if content[idx+2] == 1 {
			scLen += 3
		} else if content[idx+2] == 0 && content[idx+3] == 1 {
			scLen += 4
		}
	}
	return scLen
}

func removeEmulationPrevention(nal []byte) []byte {
	var out []byte
	zeroCount := 0
	for _, b := range nal {
		if zeroCount >= 2 && b == 0x03 {
			zeroCount = 0
			continue // skip this byte
		}
		if b == 0 {
			zeroCount++
		} else {
			zeroCount = 0
		}
		out = append(out, b)
	}
	return out
}

func toBytes16(val uint16) []byte {
	buf := make([]byte, 2)
	binary.LittleEndian.PutUint16(buf, val)
	return buf
}

func fourCCBytes(s string) []byte {
	return toBytes(binary.LittleEndian.Uint32([]byte(s)))
}

func buildAVCConfig(spsRaw, ppsRaw []byte, profileIdc, profileCompat, levelIdc byte) []byte {
	var buf []byte

	buf = append(buf, 1)
	buf = append(buf, profileIdc)
	buf = append(buf, profileCompat)
	buf = append(buf, levelIdc)
	buf = append(buf, 0xFF)
	buf = append(buf, 0xE1)

	spsLen := uint16(len(spsRaw))
	buf = append(buf, byte(spsLen>>8), byte(spsLen&0xFF))
	buf = append(buf, spsRaw...)
	buf = append(buf, 1)

	ppsLen := uint16(len(ppsRaw))
	buf = append(buf, byte(ppsLen>>8), byte(ppsLen&0xFF))
	buf = append(buf, ppsRaw...)
	return buf
}

func Muxer(filepath string) {

	// fmt.Println(filepath)

	arr := strings.Split(filepath, ".")
	ext := arr[len(arr)-1]

	if ext != "h264" {
		panic("invalid file type expected filename.h264")
	}
	content, err := os.ReadFile(filepath)

	if err != nil {
		fmt.Println("here")
		panic(err)
	}

	nalType := content[4] & 0x1F
	fmt.Println(nalType)
	// printTohex(data)

	var startCodeIndices []int

	for i := 0; i < len(content)-3; i++ {
		if content[i] == 0 && content[i+1] == 0 {
			if content[i+2] == 1 {
				startCodeIndices = append(startCodeIndices, i)
				i += 2
			} else if content[i+2] == 0 && content[i+3] == 1 {
				startCodeIndices = append(startCodeIndices, i)
				i += 3
			}
		}
	}

	var ppsStartIdx int
	var ppsFound bool
	var ppsRaw []byte

	for i, startIndex := range startCodeIndices {
		scLen := getSclen(content, startIndex)
		nalType := content[startIndex+scLen] & 0x1F

		// fmt.Println("nalType = ", nalType)

		if nalType == 8 && !ppsFound {
			ppsStartIdx = startIndex + scLen

			if i+1 < len(startCodeIndices) {
				ppsEndIndex := startCodeIndices[i+1]
				ppsRaw = content[ppsStartIdx:ppsEndIndex]
				fmt.Println("pps bytes:", ppsRaw)
			}

		}

	}

	spsStart := startCodeIndices[0] + getSclen(content, 0)
	spsEnd := startCodeIndices[0+1]

	spsNal := content[spsStart:spsEnd]

	data := removeEmulationPrevention(spsNal)

	br := &BitReader{data: data, pos: 8} // pos=8 kyunki byte 0 (NAL header) already skip kiya

	profileIdc := br.ReadBits(8)
	fmt.Println(profileIdc)

	// profile_idc already padha (100) — pos ab byte 1 ke baad
	_ = br.ReadBits(8) // constraint_set flags (6 bits) + reserved (2 bits) — combined 8 bits hi hote hain, skip as one byte
	// levelIdc
	_ = br.ReadBits(8)
	// spsId
	_ = br.ReadUE()

	// High Profile (100) ke liye extra fields — ye Baseline mein NAHI hote
	chromaFormatIdc := br.ReadUE()
	if chromaFormatIdc == 3 {
		_ = br.ReadBits(1) // separate_colour_plane_flag
	}
	// bitDepthLumaMinus8
	_ = br.ReadUE()
	// bitDepthChromaMinus8
	_ = br.ReadUE()
	_ = br.ReadBits(1) // qpprime_y_zero_transform_bypass_flag
	seqScalingMatrixPresent := br.ReadBits(1)
	if seqScalingMatrixPresent == 1 {
		fmt.Println("got here")
		// scaling list parsing — skip kar abhi, rare hota hai is bit ko 1 milna
		// agar yahan phas gaya toh bata, alag se handle karna padega
	}

	// log2MaxFrameNumMinus4
	_ = br.ReadUE()
	picOrderCntType := br.ReadUE()

	if picOrderCntType == 0 {
		_ = br.ReadUE() // log2_max_pic_order_cnt_lsb_minus4
	} else if picOrderCntType == 1 {
		// aur extra fields — tere stream mein shaayad ye case nahi aayega, abhi ignore
	}

	_ = br.ReadUE()    // max_num_ref_frames
	_ = br.ReadBits(1) // gaps_in_frame_num_value_allowed_flag

	picWidthInMbsMinus1 := br.ReadUE()
	picHeightInMapUnitsMinus1 := br.ReadUE()

	width := (picWidthInMbsMinus1 + 1) * 16
	height := (picHeightInMapUnitsMinus1 + 1) * 16

	fmt.Println("width:", width, "height:", height)

	frameMbsOnlyFlag := br.ReadBits(1)

	if frameMbsOnlyFlag == 0 {
		_ = br.ReadBits(1)
	}

	_ = br.ReadBits(1)

	frameCroppingFlag := br.ReadBits(1)

	var cropTop, cropBottom, cropLeft, cropRight uint32

	if frameCroppingFlag == 1 {
		cropLeft = br.ReadUE()
		cropRight = br.ReadUE()
		cropTop = br.ReadUE()
		cropBottom = br.ReadUE()

	}

	fmt.Println("frameMbsOnlyFlag:", frameMbsOnlyFlag, "croppingFlag:", frameCroppingFlag)
	fmt.Println(cropTop, cropBottom, cropLeft, cropRight)

	vuiPresent := br.ReadBits(1)

	fmt.Println("vuiPresent", vuiPresent)

	aspectRatioPresent := br.ReadBits(1)

	fmt.Println("aspectRatioPresent", aspectRatioPresent)

	var fps float64

	if aspectRatioPresent == 1 {
		aspecRatioIdc := br.ReadBits(8)

		fmt.Println("aspecRatioIdc=", aspecRatioIdc)

		if aspecRatioIdc == 255 {
			_ = br.ReadBits(16)
			_ = br.ReadBits(16)
		}
	}

	overScanPresent := br.ReadBits(1)

	if overScanPresent == 1 {
		_ = br.ReadBits(1)
	}

	videoSignalPresent := br.ReadBits(1)

	if videoSignalPresent == 1 {
		_ = br.ReadBits(3)
		_ = br.ReadBits(1)
		colourPresent := br.ReadBits(1)
		if colourPresent == 1 {
			_ = br.ReadBits(8)
			_ = br.ReadBits(8)
			_ = br.ReadBits(8)
		}
	}

	chromaLocPresent := br.ReadBits(1)

	if chromaLocPresent == 1 {
		_ = br.ReadUE()
		_ = br.ReadUE()
	}

	timingPresent := br.ReadBits(1)

	fmt.Println("timingPresent=", timingPresent)

	if timingPresent == 1 {
		numUnitsInTick := br.ReadBits(32)
		timeScale := br.ReadBits(32)
		fixedFrameRateFlag := br.ReadBits(1)

		fps = float64(timeScale) / (2.0 * float64(numUnitsInTick))
		fmt.Println("numUnitsInTick:", numUnitsInTick, "timeScale:", timeScale, "fps:", fps, "fixed:", fixedFrameRateFlag)
	}

	avcConfig := buildAVCConfig(spsNal, ppsRaw, 100, 0, 31)
	fmt.Printf("%X\n", avcConfig)

	// return

	count1 := 0
	count5 := 0
	count7 := 0
	count8 := 0
	skipped := 0

	for _, idx := range startCodeIndices {
		scLen := getSclen(content, idx)
		nalType := content[idx+scLen] & 0x1F

		switch nalType {
		case 1:
			count1++
		case 5:
			count5++
		case 7:
			count7++
		case 8:
			count8++
		default:
			skipped++
		}
	}

	// // fmt.Println(startCodeIndices)
	// fmt.Printf("count1 = %v count5 = %v count7 = %v count8 = %v skipped = %v", count1, count5, count7, count8, skipped)

	totalFrames := uint32(count1 + count5)

	file.Write(toBytes(RIFF))
	sizePos, _ := file.Seek(0, io.SeekCurrent)
	file.Write(toBytes(0))
	file.Write(toBytes(FILE_TYPE))

	file.Write(toBytes(LIST))
	hdrlSizePos, _ := file.Seek(0, io.SeekCurrent)
	file.Write(toBytes(0))
	file.Write(toBytes(hdrl))

	file.Write(toBytes(avih))
	file.Write(toBytes(56))

	microSecPerFrame := uint32(1000000 / fps)

	file.Write(toBytes(microSecPerFrame)) // 1 MicroSecPerFrame
	file.Write(toBytes(0))                // 2 MaxBytesPerSec
	file.Write(toBytes(0))                // 3 PaddingGranularity
	file.Write(toBytes(0x10))             // 4 Flags
	file.Write(toBytes(totalFrames))      // 5 TotalFrames
	file.Write(toBytes(0))                // 6 InitialFrames
	file.Write(toBytes(1))                // 7 Streams = 1 (FIX — 0xFFFFFFFF nahi)
	file.Write(toBytes(0))                // 8 SuggestedBufferSize
	file.Write(toBytes(width))            // 9 Width = 1280 (FIX — packed value nahi)
	file.Write(toBytes(height))           // 10 Height = 720 (FIX — separate field)
	file.Write(toBytes(0))                // 11 Reserved[0]
	file.Write(toBytes(0))                // 12 Reserved[1]
	file.Write(toBytes(0))                // 13 Reserved[2]
	file.Write(toBytes(0))                // 14 Reserved[3]

	file.Write(toBytes(LIST))
	strlSizePos, _ := file.Seek(0, io.SeekCurrent)
	file.Write(toBytes(0))
	file.Write(toBytes(strl))

	file.Write(toBytes(STRH))
	file.Write(toBytes(56))

	file.Write(toBytes(vids))
	file.Write(fourCCBytes("H264"))
	file.Write(toBytes(0))
	file.Write(toBytes(0))
	file.Write(toBytes(0))
	file.Write(toBytes(1))
	file.Write(toBytes(uint32(fps)))
	file.Write(toBytes(0))
	file.Write(toBytes(totalFrames))
	file.Write(toBytes(0))
	file.Write(toBytes(4294967295))
	file.Write(toBytes(0))
	file.Write([]byte{0, 0, 0, 0})
	file.Write(toBytes16(uint16(width)))
	file.Write(toBytes16(uint16(height)))

	strlEnd, _ := file.Seek(0, io.SeekCurrent)
	file.Seek(strlSizePos, io.SeekStart)
	file.Write(toBytes(uint32(strlEnd - strlSizePos - 4)))
	file.Seek(strlEnd, io.SeekStart)

	bsize := uint32(40 + len(avcConfig))
	file.Write(toBytes(STRF))
	file.Write(toBytes(bsize))
	file.Write(toBytes(bsize))
	file.Write(toBytes(width))
	file.Write(toBytes(height))
	file.Write(toBytes(1))
	file.Write(fourCCBytes("H264"))
	file.Write(toBytes(width * height * 3))
	file.Write(toBytes(0))
	file.Write(toBytes(0))
	file.Write(toBytes(0))
	file.Write(toBytes(0))

	file.Write(avcConfig)
	if bsize%2 != 0 {
		file.Write([]byte{0}) // padding byte — RIFF even-alignment rule
	}

	hdrlEnd, _ := file.Seek(0, io.SeekCurrent)
	file.Seek(hdrlSizePos, io.SeekStart)
	file.Write(toBytes(uint32(hdrlEnd - hdrlSizePos - 4)))
	file.Seek(hdrlEnd, io.SeekStart)

	file.Write(toBytes(LIST))
	moviSizePos, _ := file.Seek(0, io.SeekCurrent)
	file.Write(toBytes(0))
	file.Write(toBytes(movi))
	moviDataStart, _ := file.Seek(0, io.SeekCurrent)

	type frameEntry struct {
		offset     uint32
		size       uint32
		iskeyframe bool
	}

	var frameEntries []frameEntry

	for i, idx := range startCodeIndices {
		scLen := getSclen(content, idx)
		nalType := content[idx+scLen] & 0x1F

		if nalType != 1 && nalType != 5 {
			continue
		}

		var nalEnd int

		if i+1 < len(startCodeIndices) {
			nalEnd = startCodeIndices[i+1]
		} else {
			nalEnd = len(content)
		}

		nalData := content[idx+scLen : nalEnd]

		lenpreFixed := make([]byte, 4)
		binary.BigEndian.PutUint32(lenpreFixed, uint32(len(nalData)))
		frameData := append(lenpreFixed, nalData...)

		chunkOffset, _ := file.Seek(0, io.SeekCurrent)

		file.Write(toBytes(dc))
		file.Write(toBytes(uint32(len(frameData))))
		file.Write(frameData)

		frameEntries = append(frameEntries, frameEntry{
			offset:     uint32(chunkOffset),
			size:       uint32(len(frameData)),
			iskeyframe: nalType == 5,
		})

	}

	moviEnd, _ := file.Seek(0, io.SeekCurrent)
	file.Seek(moviSizePos, io.SeekStart)
	file.Write(toBytes(uint32(moviEnd - moviSizePos - 4)))
	file.Seek(moviEnd, io.SeekStart)

	file.Write(toBytes(idx1))
	idx1IdxPos, _ := file.Seek(0, io.SeekCurrent)
	file.Write(toBytes(0))

	for _, entry := range frameEntries {
		file.Write(toBytes(dc))
		if entry.iskeyframe {
			file.Write(toBytes(0x10)) // AVIIF_KEYFRAME
		} else {
			file.Write(toBytes(0))
		}
		file.Write(toBytes(entry.offset - uint32(moviDataStart))) // RELATIVE offset!
		file.Write(toBytes(entry.size))
	}

	idx1End, _ := file.Seek(0, io.SeekCurrent)
	file.Seek(idx1IdxPos, io.SeekStart)
	file.Write(toBytes(uint32(idx1End - idx1IdxPos - 4)))
	file.Seek(idx1End, io.SeekStart)

	endPos, _ := file.Seek(0, io.SeekCurrent)
	actualSize := uint32(endPos - 8)
	file.Seek(sizePos, io.SeekStart)
	file.Write(toBytes(actualSize))
	file.Seek(endPos, io.SeekStart)

	// if err != nil {
	// 	panic(err)
	// }

	fmt.Printf("written to mout.avi")
}
