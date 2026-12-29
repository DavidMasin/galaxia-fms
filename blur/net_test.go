package blur

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"image"
	"image/jpeg"
	"math/rand"
	"os"
	"slices"
	"testing"
)

// testPicture is a grey picture with one face, 320 x 180, as yuv420p.
func testPicture(t testing.TB) (picture []byte, width, height int) {
	file, err := os.Open("testdata/face.jpg")
	require.NoError(t, err)
	defer file.Close()
	decoded, err := jpeg.Decode(file)
	require.NoError(t, err)
	from := decoded.(*image.YCbCr)
	size := from.Bounds().Size()
	picture = make([]byte, size.X*size.Y*3/2)
	parts := planesOf(picture, size.X, size.Y)
	for y := range size.Y {
		for x := range size.X {
			parts[0].data[y*size.X+x] = byte(16 + int(from.Y[from.YOffset(x, y)])*219/255)
			if x%2 == 0 && y%2 == 0 {
				parts[1].data[y/2*parts[1].width+x/2] = from.Cb[from.COffset(x, y)]
				parts[2].data[y/2*parts[2].width+x/2] = from.Cr[from.COffset(x, y)]
			}
		}
	}
	return picture, size.X, size.Y
}

func TestFindsAFace(t *testing.T) {
	picture, width, height := testPicture(t)
	finder, err := NewFinder(width, height)
	require.NoError(t, err)
	for range 2 { // The second time in memory that was used before.
		found := finder.Find(picture, 0.6)
		require.Len(t, found, 1)
		x, y := found[0].center()
		assert.InDelta(t, 216, x, 8)
		assert.InDelta(t, 85, y, 10)
		assert.InDelta(t, 40, found[0].Width, 15)
	}
	grey := make([]byte, len(picture))
	fillBytes(grey, 120)
	assert.Empty(t, finder.Find(grey, 0.3))

	// What is blurred is no face any more.
	count, err := Picture(picture, width, height, Settings{Faces: true})
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	assert.Empty(t, finder.Find(picture, 0.5))
}

func fillBytes(data []byte, value byte) {
	for i := range data {
		data[i] = value
	}
}

func TestTheFastWayIsTheSame(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	var from [4][]float32
	for i := range from {
		for range 61 {
			from[i] = append(from[i], random.Float32()*4-2)
		}
	}
	by := [4]float32{0.5, -1.25, 3, 0.1}
	for length := range 61 {
		slow, quick := slices.Clone(from[0][:length]), slices.Clone(from[0][:length])
		addFourSlow(slow, from[0], from[1], from[2], from[3], &by)
		addFour(quick, from[0], from[1], from[2], from[3], &by)
		assert.InDeltaSlice(t, slow, quick, 1e-5)
	}
}

func BenchmarkFind(b *testing.B) {
	finder, err := NewFinder(1280, 720)
	require.NoError(b, err)
	picture := make([]byte, 1280*720*3/2)
	rand.New(rand.NewSource(1)).Read(picture)
	for b.Loop() {
		finder.Find(picture, 0.5)
	}
}
