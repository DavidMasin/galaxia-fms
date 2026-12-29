package camera

import (
	_ "embed"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/bidi"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// What is drawn on a clip that is put together: where each camera goes, the words, and the robot's values under the
// pictures. It is drawn here and not by ffmpeg, whose text needs a font from the computer and knows no Hebrew.

// share_font.ttf is look/fonts/rubik.woff2 at one weight, in the only form that Go reads (look/fonts/Rubik-OFL.txt):
//
//	fonttools varLib.instancer look/fonts/rubik.woff2 wght=500 -o share_font.ttf, saved again without GSUB, GPOS and GDEF
//
//go:embed share_font.ttf
var shareFont []byte

var shareFontParsed = sync.OnceValue(func() *opentype.Font {
	parsed, err := opentype.Parse(shareFont)
	if err != nil {
		panic(err) // It is in the program.
	}
	return parsed
})

// The colours of look/tokens.css.
var (
	shareInkColor    = color.RGBA{0x0b, 0x10, 0x13, 0xff}
	sharePanelColor  = color.RGBA{0x15, 0x1e, 0x23, 0xff}
	shareLineColor   = color.RGBA{0x29, 0x36, 0x3d, 0xff}
	shareTextColor   = color.RGBA{0xed, 0xf3, 0xf5, 0xff}
	shareMutedColor  = color.RGBA{0xa3, 0xb4, 0xbc, 0xff}
	shareValueColor  = color.RGBA{0x4f, 0xb9, 0xd8, 0xff}
	shareModeColor   = color.RGBA{0x12, 0x30, 0x3a, 0xff}
	shareCursorColor = color.RGBA{0xff, 0xff, 0xff, 0xff}
	shareLabelBack   = color.RGBA{8, 11, 14, 190} // Ink, partly clear, with its colours already made darker by that.
)

const (
	// The most that every phone of the last years plays: 1080p.
	shareWidth, shareHeight = 1920, 1080
	oneCameraWidth          = 1280 // What the cameras send.
)

type shareCell struct {
	name string
	image.Rectangle
}

// shareLayout says where everything is in the picture.
type shareLayout struct {
	size   image.Point
	scale  float64 // Of the words: 1 in a picture 1280 wide.
	title  image.Rectangle
	cells  []shareCell
	values image.Rectangle
	rows   int
}

func shareEven(value float64) int { return int(math.Round(value/2)) * 2 }

// layShare finds the largest picture that has room for all.
func layShare(cameras []string, large string, columns int, title bool, rows int) shareLayout {
	width := shareWidth
	if len(cameras) == 1 {
		width = oneCameraWidth
	}
	for {
		layout := shareLayoutOf(width, cameras, large, columns, title, rows)
		if layout.size.Y <= shareHeight || width <= 320 {
			return layout
		}
		width -= 16
	}
}

func shareLayoutOf(width int, cameras []string, large string, columns int, title bool, rows int) shareLayout {
	layout := shareLayout{scale: float64(width) / 1280, rows: rows}
	if len(cameras) == 1 {
		large, columns = "", 1
	}
	top := 0
	if title {
		top = shareEven(48 * layout.scale)
		layout.title = image.Rect(0, 0, width, top)
	}
	if slices.Contains(cameras, large) {
		// The large one, and the others one above the other beside it.
		main, others := shareEven(float64(width)*3/4), max(len(cameras)-1, 3)
		height := shareEven(float64(main) * 9 / 16)
		layout.cells = append(layout.cells, shareCell{large, image.Rect(0, top, main, top+height)})
		place := 0
		for _, name := range cameras {
			if name == large {
				continue
			}
			from, to := shareEven(float64(place*height)/float64(others)), shareEven(float64((place+1)*height)/float64(others))
			layout.cells = append(layout.cells, shareCell{name, image.Rect(main, top+from, width, top+to)})
			place++
		}
		top += height
	} else {
		if columns < 1 || columns > len(cameras) {
			columns = int(math.Ceil(math.Sqrt(float64(len(cameras)))))
		}
		height := shareEven(float64(width) / float64(columns) * 9 / 16)
		for i, name := range cameras {
			column, row := i%columns, i/columns
			from, to := shareEven(float64(column*width)/float64(columns)), shareEven(float64((column+1)*width)/float64(columns))
			layout.cells = append(layout.cells, shareCell{name, image.Rect(from, top+row*height, to, top+(row+1)*height)})
		}
		top += (len(cameras) + columns - 1) / columns * height
	}
	if rows > 0 {
		height := shareEven(float64(rows)*58*layout.scale + 26*layout.scale)
		layout.values = image.Rect(0, top, width, top+height)
		top += height
	}
	layout.size = image.Pt(width, top)
	return layout
}

// shareVisual puts a line's letters in the order they stand in from left to right, for Hebrew and Arabic. The bidi package
// finds the parts that are read in one direction, but leaves them in the order they were typed in.
func shareVisual(text string) string {
	paragraph := bidi.Paragraph{}
	if _, err := paragraph.SetString(text); err != nil {
		return text
	}
	order, err := paragraph.Order()
	if err != nil {
		return text
	}
	line, group := []string{}, []string{}
	flush := func() {
		slices.Reverse(group)
		line, group = append(line, group...), nil
	}
	for i := range order.NumRuns() {
		run := order.Run(i)
		part := run.String()
		// A number after Hebrew belongs to it, also in an English line.
		isNumber := !strings.ContainsFunc(part, unicode.IsLetter)
		switch {
		case run.Direction() == bidi.RightToLeft:
			group = append(group, bidi.ReverseString(part))
		case !paragraph.IsLeftToRight() || isNumber && len(group) > 0:
			group = append(group, part)
		default:
			flush()
			line = append(line, part)
		}
	}
	flush()
	return strings.Join(line, "")
}

// sharePen writes in one size.
type sharePen struct {
	face font.Face
	size float64
}

func newSharePen(size float64) sharePen {
	face, err := opentype.NewFace(shareFontParsed(), &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		panic(err)
	}
	return sharePen{face, size}
}

func (pen sharePen) wide(text string) int { return font.MeasureString(pen.face, text).Ceil() }

// write puts one line of text into a picture, its middle at the height of y, and cuts what is too long.
func (pen sharePen) write(on draw.Image, x, y, most int, text string, in color.Color) int {
	letters := []rune(shareVisual(text))
	for len(letters) > 1 && pen.wide(string(letters)) > most {
		letters = append(letters[:len(letters)-2], '…')
	}
	drawer := font.Drawer{Dst: on, Src: image.NewUniform(in), Face: pen.face,
		Dot: fixed.P(x, y+int(math.Round(pen.size*0.35)))}
	drawer.DrawString(string(letters))
	return pen.wide(string(letters))
}

func fillShare(on draw.Image, where image.Rectangle, in color.Color) {
	draw.Draw(on, where, image.NewUniform(in), image.Point{}, draw.Src)
}

// under is what is behind the films: the title, and what is seen where a camera has no film.
func (layout shareLayout) under(title string) *image.RGBA {
	picture := image.NewRGBA(image.Rectangle{Max: layout.size})
	fillShare(picture, picture.Rect, shareInkColor)
	if !layout.title.Empty() {
		fillShare(picture, layout.title, sharePanelColor)
		margin := int(16 * layout.scale)
		newSharePen(24*layout.scale).write(picture, margin, layout.title.Dy()/2, layout.size.X-2*margin, title, shareTextColor)
	}
	words := newSharePen(18 * layout.scale)
	for _, cell := range layout.cells {
		text := "No film here"
		words.write(picture, (cell.Min.X+cell.Max.X-words.wide(text))/2, (cell.Min.Y+cell.Max.Y)/2, cell.Dx(), text, shareMutedColor)
	}
	return picture
}

// over is what is in front of the films: the cameras' names.
func (layout shareLayout) over() *image.RGBA {
	picture := image.NewRGBA(image.Rectangle{Max: layout.size})
	words, height, margin := newSharePen(17*layout.scale), int(28*layout.scale), int(10*layout.scale)
	for _, cell := range layout.cells {
		most := cell.Dx() - 2*margin
		wide := min(words.wide(cell.name), most)
		fillShare(picture, image.Rect(cell.Min.X, cell.Max.Y-height, cell.Min.X+wide+2*margin, cell.Max.Y), shareLabelBack)
		words.write(picture, cell.Min.X+margin, cell.Max.Y-height/2, most, cell.name, shareTextColor)
	}
	return picture
}

// shareValue is one value of the robot in the clip's time: parts, each for one time that the robot was enabled.
type shareValue struct {
	name  string
	flag  bool
	parts []shareValuePart
}

type shareValuePart struct {
	times  []float64
	values []any // float64, bool, or nil where there is none.
	until  float64
}

// at gives the value at a moment, as numberText and valueAt of the replay page do: it holds until the next one.
func (value *shareValue) at(moment float64) any {
	for _, part := range value.parts {
		if moment > part.until {
			continue
		}
		next, found := slices.BinarySearch(part.times, moment)
		for found && next < len(part.times) && part.times[next] == moment {
			next++
		}
		if next > 0 {
			return part.values[next-1]
		}
	}
	return nil
}

func shareValueText(value any) string {
	switch value := value.(type) {
	case bool:
		if value {
			return "On"
		}
		return "Off"
	case float64:
		size, digits := math.Abs(value), 3
		switch {
		case value == math.Trunc(value) && size < 1e6:
			return strconv.FormatFloat(value, 'f', 0, 64)
		case size >= 100:
			digits = 1
		case size >= 1:
			digits = 2
		}
		return strconv.FormatFloat(value, 'f', digits, 64)
	}
	return "–"
}

// shareMode is a time in which the robot was enabled.
type shareMode struct {
	from, to float64
	name     string
}

// shareStrip is the robot's values under the pictures, with a line that moves through them.
type shareStrip struct {
	size       image.Point
	seconds    float64
	left, high int
	scale      float64
	values     []shareValue
	still      *image.RGBA // Everything but the line and the numbers.
	number     sharePen
}

func newShareStrip(layout shareLayout, values []shareValue, modes []shareMode, seconds float64) *shareStrip {
	scale := layout.scale
	made := &shareStrip{size: layout.values.Size(), seconds: seconds, left: int(250 * scale), high: int(58 * scale), scale: scale,
		values: values, number: newSharePen(23 * scale)}
	made.still = image.NewRGBA(image.Rectangle{Max: made.size})
	fillShare(made.still, made.still.Rect, sharePanelColor)
	small := newSharePen(14 * scale)
	plot := image.Rect(made.left, 0, made.size.X, made.size.Y)
	for _, mode := range modes {
		from, to := made.x(max(mode.from, 0)), made.x(min(mode.to, seconds))
		if to <= from {
			continue
		}
		fillShare(made.still, image.Rect(from, 0, to, plot.Max.Y), shareModeColor)
		fillShare(made.still, image.Rect(from, 0, from+1, plot.Max.Y), shareLineColor)
		if small.wide(mode.name) < to-from-8 {
			small.write(made.still, from+int(6*scale), made.size.Y-int(13*scale), to-from, mode.name, shareMutedColor)
		}
	}
	for i := range values {
		made.drawValue(i, small)
	}
	return made
}

func (strip *shareStrip) x(moment float64) int {
	return strip.left + int(math.Round(moment/strip.seconds*float64(strip.size.X-strip.left)))
}

func (strip *shareStrip) drawValue(i int, small sharePen) {
	value, top, margin := &strip.values[i], i*strip.high, int(12*strip.scale)
	fillShare(strip.still, image.Rect(0, top+strip.high-1, strip.size.X, top+strip.high), shareLineColor)
	// Where it is too long its end says more than its start, which is the same for many.
	name := []rune(strings.TrimPrefix(value.name, "/"))
	for len(name) > 2 && small.wide(string(name)) > strip.left-2*margin {
		name = append([]rune("…"), name[2:]...)
	}
	small.write(strip.still, margin, top+int(15*strip.scale), strip.left-margin, string(name), shareMutedColor)

	low, high := math.Inf(1), math.Inf(-1)
	for _, part := range value.parts {
		for n, one := range part.values {
			// What was before the clip does not count, but the one that still held when it began does.
			if n+1 < len(part.times) && part.times[n+1] <= 0 || part.times[n] > strip.seconds {
				continue
			}
			if number, ok := one.(float64); ok {
				low, high = min(low, number), max(high, number)
			}
		}
	}
	if value.flag {
		low, high = 0, 1
	} else if low == high {
		low, high = low-1, high+1
	}
	padding, line := 9*strip.scale, max(int(math.Round(2*strip.scale)), 2)
	y := func(number float64) int {
		return top + int(math.Round(padding+(high-number)/(high-low)*(float64(strip.high)-2*padding)))
	}
	perPixel := strip.seconds / float64(strip.size.X-strip.left)
	before := math.MinInt
	for _, part := range value.parts {
		next := 0
		for x := strip.left; x < strip.size.X; x++ {
			from := float64(x-strip.left) * perPixel
			if from > part.until || len(part.times) == 0 || part.times[0] > from+perPixel {
				before = math.MinInt
				continue
			}
			upper, lower := math.MaxInt, math.MinInt
			take := func(one any) {
				number, ok := one.(float64)
				if is, isFlag := one.(bool); isFlag {
					number, ok = map[bool]float64{true: 1}[is], true
				}
				if !ok {
					before = math.MinInt
					return
				}
				at := y(number)
				if before != math.MinInt {
					upper, lower = min(upper, before), max(lower, before)
				}
				upper, lower, before = min(upper, at), max(lower, at), at
			}
			for next < len(part.times) && part.times[next] <= from+perPixel {
				next++
				if next == len(part.times) || part.times[next] > from {
					take(part.values[next-1])
				}
			}
			if upper == math.MaxInt && next > 0 {
				take(part.values[next-1])
			}
			if upper != math.MaxInt {
				fillShare(strip.still, image.Rect(x, upper-line/2, x+1, lower-line/2+line), shareValueColor)
			}
		}
		before = math.MinInt
	}
	if !value.flag && !math.IsInf(low, 0) {
		// What the graph's top and bottom are.
		for _, one := range []float64{low, high} {
			text := shareValueText(one)
			at := y(one) + int(math.Copysign(5*strip.scale, low+high-2*one))*-1
			at = min(max(at, top+int(8*strip.scale)), top+strip.high-int(8*strip.scale))
			tiny := newSharePen(11 * strip.scale)
			tiny.write(strip.still, strip.left-tiny.wide(text)-int(5*strip.scale), at, strip.left, text, shareMutedColor)
		}
	}
}

// frame draws the strip at a moment into a picture of its size, which is used again each time.
func (strip *shareStrip) frame(on *image.RGBA, moment float64) {
	copy(on.Pix, strip.still.Pix)
	for i := range strip.values {
		strip.number.write(on, int(12*strip.scale), i*strip.high+int(39*strip.scale), strip.left/2,
			shareValueText(strip.values[i].at(moment)), shareTextColor)
	}
	x := min(strip.x(moment), strip.size.X-2)
	fillShare(on, image.Rect(x-1, 0, x+max(int(strip.scale), 1), strip.size.Y), shareCursorColor)
}
