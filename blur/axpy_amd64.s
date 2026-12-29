#include "textflag.h"

// func addFourFast(to, a, b, c, d *float32, count int, by *[4]float32)
// to[i] += a[i]*by[0] + b[i]*by[1] + c[i]*by[2] + d[i]*by[3], for a count that eight divides.
TEXT ·addFourFast(SB), NOSPLIT, $0-56
	MOVQ to+0(FP), DI
	MOVQ a+8(FP), R8
	MOVQ b+16(FP), R9
	MOVQ c+24(FP), R10
	MOVQ d+32(FP), R11
	MOVQ count+40(FP), CX
	MOVQ by+48(FP), SI
	VBROADCASTSS 0(SI), Y0
	VBROADCASTSS 4(SI), Y1
	VBROADCASTSS 8(SI), Y2
	VBROADCASTSS 12(SI), Y3
	SHLQ $2, CX
	XORQ AX, AX
	JMP  check

next:
	VMOVUPS (DI)(AX*1), Y4
	VFMADD231PS (R8)(AX*1), Y0, Y4
	VFMADD231PS (R9)(AX*1), Y1, Y4
	VFMADD231PS (R10)(AX*1), Y2, Y4
	VFMADD231PS (R11)(AX*1), Y3, Y4
	VMOVUPS Y4, (DI)(AX*1)
	ADDQ $32, AX

check:
	CMPQ AX, CX
	JLT  next
	VZEROUPPER
	RET
