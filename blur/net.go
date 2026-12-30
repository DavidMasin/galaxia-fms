package blur

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"math"
	"sync"
)

// The face finder is YuNet, a small neural network made for finding faces (https://github.com/opencv/opencv_zoo,
// face_detection_yunet_2023mar.onnx, MIT licence in yunet_LICENSE). The file holds its numbers; the few kinds of step
// it is made of are written out here, so that it needs no other program and no library, and no picture goes anywhere.

//go:embed yunet_2023mar.onnx
var yunetFile []byte

// layer is a convolution: 1x1 over all channels, or 3x3.
type layer struct {
	weights  []float32
	bias     []float32
	in       int // Channels that each output takes from: 1 for one that treats each channel by itself.
	size     int // 1 or 3.
	channels int // Out.
}

type network struct {
	layers map[string]*layer // By the name of what comes out.
}

// protoFields calls each with the fields of a protobuf message, the form of an ONNX file.
func protoFields(data []byte, each func(number, value uint64, bytes []byte) error) error {
	broken := errors.New("the face finder's file is broken")
	for len(data) > 0 {
		key, n := binary.Uvarint(data)
		if n <= 0 {
			return broken
		}
		data = data[n:]
		var value uint64
		var bytes []byte
		switch key & 7 {
		case 0:
			if value, n = binary.Uvarint(data); n <= 0 {
				return broken
			}
			data = data[n:]
		case 2:
			length, n := binary.Uvarint(data)
			if n <= 0 || length > uint64(len(data)-n) {
				return broken
			}
			bytes, data = data[n:n+int(length)], data[n+int(length):]
		case 1, 5:
			size := map[uint64]int{1: 8, 5: 4}[key&7]
			if len(data) < size {
				return broken
			}
			data = data[size:]
		default:
			return broken
		}
		if err := each(key>>3, value, bytes); err != nil {
			return err
		}
	}
	return nil
}

// loadNetwork reads the numbers of all convolutions.
var loadNetwork = sync.OnceValues(func() (*network, error) {
	type tensor struct {
		shape []int
		data  []float32
	}
	tensors := map[string]tensor{}
	type step struct {
		kind    string
		in, out []string
	}
	var steps []step
	readTensor := func(data []byte) error {
		name, one := "", tensor{}
		err := protoFields(data, func(number, value uint64, bytes []byte) error {
			switch number {
			case 1:
				if bytes == nil {
					one.shape = append(one.shape, int(value))
				}
				for len(bytes) > 0 {
					size, n := binary.Uvarint(bytes)
					if n <= 0 {
						return errors.New("the face finder's file is broken")
					}
					one.shape, bytes = append(one.shape, int(size)), bytes[n:]
				}
			case 8:
				name = string(bytes)
			case 9:
				for ; len(bytes) >= 4; bytes = bytes[4:] {
					one.data = append(one.data, math.Float32frombits(binary.LittleEndian.Uint32(bytes)))
				}
			}
			return nil
		})
		tensors[name] = one
		return err
	}
	readStep := func(data []byte) error {
		one := step{}
		err := protoFields(data, func(number, _ uint64, bytes []byte) error {
			switch number {
			case 1:
				one.in = append(one.in, string(bytes))
			case 2:
				one.out = append(one.out, string(bytes))
			case 4:
				one.kind = string(bytes)
			}
			return nil
		})
		steps = append(steps, one)
		return err
	}
	err := protoFields(yunetFile, func(number, _ uint64, bytes []byte) error {
		if number != 7 { // The graph.
			return nil
		}
		return protoFields(bytes, func(number, _ uint64, bytes []byte) error {
			switch number {
			case 1:
				return readStep(bytes)
			case 5:
				return readTensor(bytes)
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	result := &network{layers: map[string]*layer{}}
	for _, one := range steps {
		if one.kind != "Conv" {
			continue
		}
		weights, bias := tensors[one.in[1]], tensors[one.in[2]]
		if len(weights.shape) != 4 || len(weights.data) != weights.shape[0]*weights.shape[1]*weights.shape[2]*weights.shape[3] ||
			len(bias.data) != weights.shape[0] {
			return nil, errors.New("the face finder's file is not the one this program knows")
		}
		result.layers[one.out[0]] = &layer{weights.data, bias.data, weights.shape[1], weights.shape[2], weights.shape[0]}
	}
	return result, nil
})

// planes are the numbers between two steps: one plane of width*height for each channel.
type planes struct {
	channels, width, height int
	data                    []float32
}

func (all *planes) row(channel, y int) []float32 {
	at := (channel*all.height + y) * all.width
	return all.data[at : at+all.width]
}

// scratch lends out the memory of planes, as every picture needs the same again.
type scratch struct {
	free map[int][][]float32
}

func (memory *scratch) take(channels, width, height int) *planes {
	size := channels * width * height
	if free := memory.free[size]; len(free) > 0 {
		memory.free[size] = free[:len(free)-1]
		return &planes{channels, width, height, free[len(free)-1]}
	}
	return &planes{channels, width, height, make([]float32, size)}
}

func (memory *scratch) give(all *planes) {
	memory.free[len(all.data)] = append(memory.free[len(all.data)], all.data)
}

func addFourSlow(to, a, b, c, d []float32, by *[4]float32) {
	a, b, c, d = a[:len(to)], b[:len(to)], c[:len(to)], d[:len(to)]
	for i := range to {
		to[i] += a[i]*by[0] + b[i]*by[1] + c[i]*by[2] + d[i]*by[3]
	}
}

// rows adds up any number of rows, each times its number.
type rows struct {
	from  [4][]float32
	by    [4]float32
	count int
}

func (sum *rows) add(to, from []float32, by float32) {
	sum.from[sum.count], sum.by[sum.count] = from, by
	if sum.count++; sum.count == 4 {
		addFour(to, sum.from[0], sum.from[1], sum.from[2], sum.from[3], &sum.by)
		sum.count = 0
	}
}

func (sum *rows) finish(to []float32) {
	for sum.count > 0 {
		sum.add(to, to, 0)
	}
}

// point is a 1x1 convolution. It takes what it is given back into the memory.
func (one *layer) point(memory *scratch, from *planes) *planes {
	result := memory.take(one.channels, from.width, from.height)
	// Row by row, so that what is added up stays in the processor's own memory.
	for y := range from.height {
		for channel := range one.channels {
			to, sum := result.row(channel, y), rows{}
			fill(to, one.bias[channel])
			for i, weight := range one.weights[channel*one.in : (channel+1)*one.in] {
				sum.add(to, from.row(i, y), weight)
			}
			sum.finish(to)
		}
	}
	memory.give(from)
	return result
}

func fill(row []float32, value float32) {
	for i := range row {
		row[i] = value
	}
}

// each is a 3x3 convolution of every channel by itself, with nothing around the picture.
func (one *layer) each(memory *scratch, from *planes, relu bool) *planes {
	result := memory.take(one.channels, from.width, from.height)
	wide := make([][]float32, 3)
	for i := range wide {
		wide[i] = make([]float32, from.width+2)
	}
	for channel := range one.channels {
		weights := one.weights[channel*9 : channel*9+9]
		load := func(into []float32, y int) {
			if y < 0 || y >= from.height {
				clear(into)
				return
			}
			copy(into[1:], from.row(channel, y))
		}
		load(wide[0], -1)
		load(wide[1], 0)
		for y := range from.height {
			load(wide[2], y+1)
			to, sum := result.row(channel, y), rows{}
			fill(to, one.bias[channel])
			for i, row := range wide {
				for x := range 3 {
					sum.add(to, row[x:x+from.width], weights[i*3+x])
				}
			}
			sum.finish(to)
			if relu {
				for i, value := range to {
					to[i] = max(value, 0)
				}
			}
			wide[0], wide[1], wide[2] = wide[1], wide[2], wide[0]
		}
	}
	memory.give(from)
	return result
}

// first is the first step: 3x3 over all channels, taking every second pixel.
func (one *layer) first(memory *scratch, from *planes) *planes {
	width, height := from.width/2, from.height/2
	result := memory.take(one.channels, width, height)
	// The same pixels in the order in which they are needed: for each of the three columns one row of every second pixel.
	picked := make([][]float32, one.in*9)
	for i := range picked {
		picked[i] = make([]float32, width)
	}
	for y := range height {
		for channel := range one.in {
			for i := range 3 {
				line := y*2 + i - 1
				for x := range 3 {
					into := picked[channel*9+i*3+x]
					if line < 0 || line >= from.height {
						clear(into)
						continue
					}
					row := from.row(channel, line)
					for k := range into {
						if at := k*2 + x - 1; at >= 0 && at < len(row) {
							into[k] = row[at]
						} else {
							into[k] = 0
						}
					}
				}
			}
		}
		for channel := range one.channels {
			to, sum := result.row(channel, y), rows{}
			fill(to, one.bias[channel])
			for i, weight := range one.weights[channel*one.in*9 : (channel+1)*one.in*9] {
				sum.add(to, picked[i], weight)
			}
			sum.finish(to)
			for i, value := range to {
				to[i] = max(value, 0)
			}
		}
	}
	return result
}

// halve takes the largest of every four pixels.
func halve(memory *scratch, from *planes) *planes {
	result := memory.take(from.channels, from.width/2, from.height/2)
	for channel := range from.channels {
		for y := range result.height {
			to, a, b := result.row(channel, y), from.row(channel, y*2), from.row(channel, y*2+1)
			for x := range to {
				to[x] = max(a[x*2], a[x*2+1], b[x*2], b[x*2+1])
			}
		}
	}
	memory.give(from)
	return result
}

// addDoubled adds a picture of half the size to another one.
func addDoubled(to, small *planes) {
	for channel := range to.channels {
		for y := range to.height {
			row, from := to.row(channel, y), small.row(channel, y/2)
			for x := range row {
				row[x] += from[x/2]
			}
		}
	}
}

func (memory *scratch) copy(from *planes) *planes {
	result := memory.take(from.channels, from.width, from.height)
	copy(result.data, from.data)
	return result
}

// level is what the network says for a picture of one of three sizes: for each spot how sure it is of a face, and where.
type level struct {
	step                 int // Pixels of the picture to a spot.
	class, object, place *planes
}

// run gives the three levels for a picture whose sides are divisible by 32.
func (net *network) run(memory *scratch, picture *planes) []level {
	unit := func(from *planes, point, each string) *planes {
		return net.layers[each].each(memory, net.layers[point].point(memory, from), true)
	}
	at := net.layers["419"].first(memory, picture)
	at = halve(memory, unit(at, "185", "422"))
	at = unit(unit(at, "190", "425"), "194", "428")
	at = halve(memory, unit(unit(at, "198", "431"), "202", "434"))
	at = unit(unit(at, "207", "437"), "211", "440")
	fine := memory.copy(at)
	at = halve(memory, at)
	at = unit(unit(at, "216", "443"), "220", "446")
	middle := memory.copy(at)
	at = halve(memory, at)
	at = unit(unit(at, "225", "449"), "229", "452")
	coarse := unit(at, "233", "455")
	addDoubled(middle, coarse)
	middle = unit(middle, "243", "458")
	addDoubled(fine, middle)
	fine = unit(fine, "253", "461")
	head := func(from *planes, point, each string) *planes {
		return net.layers[each].each(memory, net.layers[point].point(memory, memory.copy(from)), false)
	}
	levels := []level{
		{8, head(fine, "257", "258"), head(fine, "269", "270"), head(fine, "263", "264")},
		{16, head(middle, "259", "260"), head(middle, "271", "272"), head(middle, "265", "266")},
		{32, head(coarse, "261", "262"), head(coarse, "273", "274"), head(coarse, "267", "268")},
	}
	for _, used := range []*planes{fine, middle, coarse} {
		memory.give(used)
	}
	return levels
}
