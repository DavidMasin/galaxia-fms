package blur

import (
	"math"
)

// Blurring here means: the picture in the area is thrown away but for the mean colours of a few large spots, and those
// run into each other. An ordinary soft blur can partly be undone; this cannot, as the rest is not there any more.

// plane is one of the three parts of a yuv420p picture.
type plane struct {
	data          []byte
	width, height int
}

func planesOf(picture []byte, width, height int) [3]plane {
	size, w, h := width*height, (width+1)/2, (height+1)/2
	return [3]plane{{picture[:size], width, height}, {picture[size : size+w*h], w, h}, {picture[size+w*h : size+2*w*h], w, h}}
}

// cover blurs a box of a yuv420p picture, in spots of about so many pixels.
func cover(picture []byte, width, height int, box Box, spot float64) {
	// Even borders, so that brightness and colour are covered in the same places.
	left, top := int(math.Floor(max(box.X, 0)/2)), int(math.Floor(max(box.Y, 0)/2))
	right := int(math.Ceil(min(box.X+box.Width, float64(width)) / 2))
	bottom := int(math.Ceil(min(box.Y+box.Height, float64(height)) / 2))
	if right <= left || bottom <= top {
		return
	}
	across := max(int(math.Round(float64(right-left)*2/spot)), 1)
	down := max(int(math.Round(float64(bottom-top)*2/spot)), 1)
	for i, part := range planesOf(picture, width, height) {
		scale := 1
		if i == 0 {
			scale = 2
		}
		part.cover(left*scale, top*scale, min(right*scale, part.width), min(bottom*scale, part.height), across, down)
	}
}

func (part plane) cover(left, top, right, bottom, across, down int) {
	width, height := right-left, bottom-top
	if width <= 0 || height <= 0 {
		return
	}
	across, down = min(across, width), min(down, height)
	means := make([]float32, across*down)
	for j := range down {
		y0, y1 := top+j*height/down, top+(j+1)*height/down
		for i := range across {
			x0, x1 := left+i*width/across, left+(i+1)*width/across
			sum := 0
			for y := y0; y < y1; y++ {
				for _, value := range part.data[y*part.width+x0 : y*part.width+x1] {
					sum += int(value)
				}
			}
			means[j*across+i] = float32(sum) / float32((x1-x0)*(y1-y0))
		}
	}
	// Between the middles of the spots the colours go over into each other.
	spots := func(at, size, count int) (first, second int, part float32) {
		place := (float32(at)+0.5)*float32(count)/float32(size) - 0.5
		first = int(math.Floor(float64(place)))
		part = place - float32(first)
		return max(first, 0), min(first+1, count-1), part
	}
	type column struct {
		first, second int
		part          float32
	}
	columns := make([]column, width)
	for x := range columns {
		columns[x].first, columns[x].second, columns[x].part = spots(x, width, across)
	}
	line := make([]float32, across)
	for y := range height {
		first, second, share := spots(y, height, down)
		for i := range line {
			a, b := means[first*across+i], means[second*across+i]
			line[i] = a + (b-a)*share
		}
		row := part.data[(top+y)*part.width+left : (top+y)*part.width+right]
		for x, column := range columns {
			a, b := line[column.first], line[column.second]
			row[x] = byte(a + (b-a)*column.part + 0.5)
		}
	}
}

// coverAll blurs a camera's areas and the faces of one picture. The spots of all come from the picture as it was.
func coverAll(picture []byte, width, height int, areas []Area, faces []Box) {
	for _, area := range areas {
		box := Box{X: area.X * float64(width), Y: area.Y * float64(height),
			Width: area.Width * float64(width), Height: area.Height * float64(height)}
		// Few enough spots that nothing written in it can be read, and no more than somebody is wide.
		cover(picture, width, height, box, min(max(min(box.Width, box.Height)/4, 24), 64))
	}
	for _, box := range faces {
		cover(picture, width, height, box, max(box.Width/4, 6))
	}
}
