package blur

import "golang.org/x/sys/cpu"

var fast = cpu.X86.HasAVX2 && cpu.X86.HasFMA

//go:noescape
func addFourFast(to, a, b, c, d *float32, count int, by *[4]float32)

// addFour is addFourSlow, eight numbers at a time where the processor can.
func addFour(to, a, b, c, d []float32, by *[4]float32) {
	many := 0
	if fast {
		if many = len(to) &^ 7; many > 0 {
			_, _, _, _ = a[many-1], b[many-1], c[many-1], d[many-1]
			addFourFast(&to[0], &a[0], &b[0], &c[0], &d[0], many, by)
		}
	}
	addFourSlow(to[many:], a[many:], b[many:], c[many:], d[many:], by)
}
