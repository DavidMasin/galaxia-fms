//go:build !amd64

package blur

func addFour(to, a, b, c, d []float32, by *[4]float32) { addFourSlow(to, a, b, c, d, by) }
