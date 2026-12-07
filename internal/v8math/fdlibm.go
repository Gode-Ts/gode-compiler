// The following is adapted from fdlibm (http://www.netlib.org/fdlibm).
//
// ====================================================
// Copyright (C) 1993 by Sun Microsystems, Inc. All rights reserved.
//
// Developed at SunSoft, a Sun Microsystems, Inc. business.
// Permission to use, copy, modify, and distribute this
// software is freely granted, provided that this notice
// is preserved.
// ====================================================
//
// The original source code covered by the above license above has been
// modified significantly by Google Inc.
// Copyright 2016 the V8 project authors. All rights reserved.
//
// V8 license (BSD-style), from the V8 LICENSE file:
//
// Redistribution and use in source and binary forms, with or without
// modification, are permitted provided that the following conditions are
// met:
//
//     * Redistributions of source code must retain the above copyright
//       notice, this list of conditions and the following disclaimer.
//     * Redistributions in binary form must reproduce the above
//       copyright notice, this list of conditions and the following
//       disclaimer in the documentation and/or other materials provided
//       with the distribution.
//     * Neither the name of Google Inc. nor the names of its
//       contributors may be used to endorse or promote products derived
//       from this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
// "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
// LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
// A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
// OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
// SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
// LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
// DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
// THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
// (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
// OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

// Package v8math is a pure-Go port of V8's src/base/ieee754.cc (V8 13.6),
// the fdlibm-derived implementation behind JavaScript's Math.* functions.
// Results are bit-identical to V8 built without V8_USE_LIBM_TRIG_FUNCTIONS.
//
// Porting notes:
//   - Every product whose value reaches an addition or subtraction is wrapped
//     in an explicit float64(...) conversion. The Go spec allows fusing
//     x*y+z into an FMA (arm64, ppc64le, s390x, riscv64) but not across an
//     explicit conversion, so results are identical on every architecture.
//   - Constants that C combines at run time (volatile, or double-typed
//     constants combined with each other) are package-level variables here,
//     so Go never folds them with exact (infinite-precision) constant
//     arithmetic.
//   - Only exact or correctly rounded helpers from package math are used:
//     Float64bits, Float64frombits, Abs, Sqrt, Floor, Inf, NaN.
package v8math

import "math"

// ---------------------------------------------------------------------------
// Word access (EXTRACT_WORDS, GET_HIGH_WORD, ... macros).

func getHighWord(d float64) int32 { return int32(math.Float64bits(d) >> 32) }

func getLowWord(d float64) uint32 { return uint32(math.Float64bits(d)) }

func insertWords(ix0, ix1 uint32) float64 {
	return math.Float64frombits(uint64(ix0)<<32 | uint64(ix1))
}

func setHighWord(d float64, v uint32) float64 {
	bits := math.Float64bits(d)
	bits &= 0x00000000FFFFFFFF
	bits |= uint64(v) << 32
	return math.Float64frombits(bits)
}

func setLowWord(d float64, v uint32) float64 {
	bits := math.Float64bits(d)
	bits &= 0xFFFFFFFF00000000
	bits |= uint64(v)
	return math.Float64frombits(bits)
}

// scalbn(x, n) = x * 2**n, exact whenever the result is normal (the only
// way it is used here, by __kernel_rem_pio2).
func scalbn(x float64, n int32) float64 {
	for n > 1023 {
		x *= 0x1p1023
		n -= 1023
	}
	for n < -1022 {
		x *= 0x1p-1022
		n += 1022
	}
	return float64(x * math.Float64frombits(uint64(int64(n)+1023)<<52))
}

// Run-time constants (C: volatile, or double constant combined with another
// double constant at run time).
var (
	vHuge     = 1.0e+300
	vTiny     = 1.0e-300
	vTwom1000 = 9.33263618503218878990e-302 // 2**-1000
	vTwo1023  = 8.988465674311579539e307    // 0x1p1023
	vPio2Hi   = 1.57079632679489655800e+00  // 0x3FF921FB, 0x54442D18
	vPio2Lo   = 6.12323399573676603587e-17  // 0x3C91A626, 0x33145C07
	vPi       = 3.14159265358979311600e+00  // 0x400921FB, 0x54442D18
	vOne      = 1.0

	// atan2
	vPiO4 = 7.8539816339744827900e-01 // 0x3FE921FB, 0x54442D18
	vPiO2 = 1.5707963267948965580e+00 // 0x3FF921FB, 0x54442D18
	vPiLo = 1.2246467991473531772e-16 // 0x3CA1A626, 0x33145C07
)

// ---------------------------------------------------------------------------
// __ieee754_rem_pio2

// Table of constants for 2/pi, 396 Hex digits (476 decimal) of 2/pi
var twoOverPi = [...]int32{
	0xA2F983, 0x6E4E44, 0x1529FC, 0x2757D1, 0xF534DD, 0xC0DB62, 0x95993C,
	0x439041, 0xFE5163, 0xABDEBB, 0xC561B7, 0x246E3A, 0x424DD2, 0xE00649,
	0x2EEA09, 0xD1921C, 0xFE1DEB, 0x1CB129, 0xA73EE8, 0x8235F5, 0x2EBB44,
	0x84E99C, 0x7026B4, 0x5F7E41, 0x3991D6, 0x398353, 0x39F49C, 0x845F8B,
	0xBDF928, 0x3B1FF8, 0x97FFDE, 0x05980F, 0xEF2F11, 0x8B5A0A, 0x6D1F6D,
	0x367ECF, 0x27CB09, 0xB74F46, 0x3F669E, 0x5FEA2D, 0x7527BA, 0xC7EBE5,
	0xF17B3D, 0x0739F7, 0x8A5292, 0xEA6BFB, 0x5FB11F, 0x8D5D08, 0x560330,
	0x46FC7B, 0x6BABF0, 0xCFBC20, 0x9AF436, 0x1DA9E3, 0x91615E, 0xE61B08,
	0x659985, 0x5F14A0, 0x68408D, 0xFFD880, 0x4D7327, 0x310606, 0x1556CA,
	0x73A8C9, 0x60E27B, 0xC08C6B,
}

var npio2HW = [...]int32{
	0x3FF921FB, 0x400921FB, 0x4012D97C, 0x401921FB, 0x401F6A7A, 0x4022D97C,
	0x4025FDBB, 0x402921FB, 0x402C463A, 0x402F6A7A, 0x4031475C, 0x4032D97C,
	0x40346B9C, 0x4035FDBB, 0x40378FDB, 0x403921FB, 0x403AB41B, 0x403C463A,
	0x403DD85A, 0x403F6A7A, 0x40407E4C, 0x4041475C, 0x4042106C, 0x4042D97C,
	0x4043A28C, 0x40446B9C, 0x404534AC, 0x4045FDBB, 0x4046C6CB, 0x40478FDB,
	0x404858EB, 0x404921FB,
}

// remPio2 returns the remainder of x rem pi/2 in y[0]+y[1].
func remPio2(x float64, y *[2]float64) int32 {
	/*
	 * invpio2:  53 bits of 2/pi
	 * pio2_1:   first  33 bit of pi/2
	 * pio2_1t:  pi/2 - pio2_1
	 * pio2_2:   second 33 bit of pi/2
	 * pio2_2t:  pi/2 - (pio2_1+pio2_2)
	 * pio2_3:   third  33 bit of pi/2
	 * pio2_3t:  pi/2 - (pio2_1+pio2_2+pio2_3)
	 */
	const (
		zero    = 0.00000000000000000000e+00 /* 0x00000000, 0x00000000 */
		half    = 5.00000000000000000000e-01 /* 0x3FE00000, 0x00000000 */
		two24   = 1.67772160000000000000e+07 /* 0x41700000, 0x00000000 */
		invpio2 = 6.36619772367581382433e-01 /* 0x3FE45F30, 0x6DC9C883 */
		pio2_1  = 1.57079632673412561417e+00 /* 0x3FF921FB, 0x54400000 */
		pio2_1t = 6.07710050650619224932e-11 /* 0x3DD0B461, 0x1A626331 */
		pio2_2  = 6.07710050630396597660e-11 /* 0x3DD0B461, 0x1A600000 */
		pio2_2t = 2.02226624879595063154e-21 /* 0x3BA3198A, 0x2E037073 */
		pio2_3  = 2.02226624871116645580e-21 /* 0x3BA3198A, 0x2E000000 */
		pio2_3t = 8.47842766036889956997e-32 /* 0x397B839A, 0x252049C1 */
	)

	var z, w, t, r, fn float64
	var tx [3]float64
	var e0, i, j, nx, n, ix, hx int32

	z = 0
	hx = getHighWord(x) /* high word of x */
	ix = hx & 0x7FFFFFFF
	if ix <= 0x3FE921FB { /* |x| ~<= pi/4 , no need for reduction */
		y[0] = x
		y[1] = 0
		return 0
	}
	if ix < 0x4002D97C { /* |x| < 3pi/4, special case with n=+-1 */
		if hx > 0 {
			z = x - pio2_1
			if ix != 0x3FF921FB { /* 33+53 bit pi is good enough */
				y[0] = z - pio2_1t
				y[1] = (z - y[0]) - pio2_1t
			} else { /* near pi/2, use 33+33+53 bit pi */
				z -= pio2_2
				y[0] = z - pio2_2t
				y[1] = (z - y[0]) - pio2_2t
			}
			return 1
		}
		/* negative x */
		z = x + pio2_1
		if ix != 0x3FF921FB { /* 33+53 bit pi is good enough */
			y[0] = z + pio2_1t
			y[1] = (z - y[0]) + pio2_1t
		} else { /* near pi/2, use 33+33+53 bit pi */
			z += pio2_2
			y[0] = z + pio2_2t
			y[1] = (z - y[0]) + pio2_2t
		}
		return -1
	}
	if ix <= 0x413921FB { /* |x| ~<= 2^19*(pi/2), medium size */
		t = math.Abs(x)
		n = int32(float64(t*invpio2) + half)
		fn = float64(n)
		r = t - float64(fn*pio2_1)
		w = float64(fn * pio2_1t) /* 1st round good to 85 bit */
		if n < 32 && ix != npio2HW[n-1] {
			y[0] = r - w /* quick check no cancellation */
		} else {
			var high uint32
			j = ix >> 20
			y[0] = r - w
			high = uint32(getHighWord(y[0]))
			i = j - int32((high>>20)&0x7FF)
			if i > 16 { /* 2nd iteration needed, good to 118 */
				t = r
				w = float64(fn * pio2_2)
				r = t - w
				w = float64(fn*pio2_2t) - ((t - r) - w)
				y[0] = r - w
				high = uint32(getHighWord(y[0]))
				i = j - int32((high>>20)&0x7FF)
				if i > 49 { /* 3rd iteration need, 151 bits acc */
					t = r /* will cover all possible cases */
					w = float64(fn * pio2_3)
					r = t - w
					w = float64(fn*pio2_3t) - ((t - r) - w)
					y[0] = r - w
				}
			}
		}
		y[1] = (r - y[0]) - w
		if hx < 0 {
			y[0] = -y[0]
			y[1] = -y[1]
			return -n
		}
		return n
	}
	/*
	 * all other (large) arguments
	 */
	if ix >= 0x7FF00000 { /* x is inf or NaN */
		y[0] = x - x
		y[1] = y[0]
		return 0
	}
	/* set z = scalbn(|x|,ilogb(x)-23) */
	low := getLowWord(x)
	z = setLowWord(z, low)
	e0 = (ix >> 20) - 1046 /* e0 = ilogb(z)-23; */
	z = setHighWord(z, uint32(ix-int32(uint32(e0)<<20)))
	for i = 0; i < 2; i++ {
		tx[i] = float64(int32(z))
		z = float64((z - tx[i]) * two24)
	}
	tx[2] = z
	nx = 3
	for tx[nx-1] == zero { /* skip zero term */
		nx--
	}
	var yy [3]float64
	n = kernelRemPio2(tx[:], yy[:], e0, nx, 2, twoOverPi[:])
	y[0], y[1] = yy[0], yy[1]
	if hx < 0 {
		y[0] = -y[0]
		y[1] = -y[1]
		return -n
	}
	return n
}

// ---------------------------------------------------------------------------
// __kernel_cos( x,  y )
// kernel cos function on [-pi/4, pi/4], pi/4 ~ 0.785398164
// Input x is assumed to be bounded by ~pi/4 in magnitude.
// Input y is the tail of x.
func kernelCos(x, y float64) float64 {
	const (
		one = 1.00000000000000000000e+00  /* 0x3FF00000, 0x00000000 */
		C1  = 4.16666666666666019037e-02  /* 0x3FA55555, 0x5555554C */
		C2  = -1.38888888888741095749e-03 /* 0xBF56C16C, 0x16C15177 */
		C3  = 2.48015872894767294178e-05  /* 0x3EFA01A0, 0x19CB1590 */
		C4  = -2.75573143513906633035e-07 /* 0xBE927E4F, 0x809C52AD */
		C5  = 2.08757232129817482790e-09  /* 0x3E21EE9E, 0xBDB4B1C4 */
		C6  = -1.13596475577881948265e-11 /* 0xBDA8FAE9, 0xBE8838D4 */
	)
	var a, iz, z, r, qx float64
	ix := getHighWord(x)
	ix &= 0x7FFFFFFF     /* ix = |x|'s high word*/
	if ix < 0x3E400000 { /* if x < 2**27 */
		if int32(x) == 0 {
			return one /* generate inexact */
		}
	}
	z = float64(x * x)
	r = float64(z * (C1 + float64(z*(C2+float64(z*(C3+float64(z*(C4+float64(z*(C5+float64(z*C6)))))))))))
	if ix < 0x3FD33333 { /* if |x| < 0.3 */
		return one - (float64(0.5*z) - (float64(z*r) - float64(x*y)))
	}
	if ix > 0x3FE90000 { /* x > 0.78125 */
		qx = 0.28125
	} else {
		qx = insertWords(uint32(ix-0x00200000), 0) /* x/4 */
	}
	iz = float64(0.5*z) - qx
	a = one - qx
	return a - (iz - (float64(z*r) - float64(x*y)))
}

// ---------------------------------------------------------------------------
// __kernel_rem_pio2(x,y,e0,nx,prec,ipio2)
//
// __kernel_rem_pio2 return the last three digits of N with
//              y = x - N*pi/2
// so that |y| < pi/2.
//
// See ieee754.cc for the full description of the method and its variables.

var initJK = [...]int32{2, 3, 4, 6} /* initial value for jk */

var pio2Table = [...]float64{
	1.57079625129699707031e+00, /* 0x3FF921FB, 0x40000000 */
	7.54978941586159635335e-08, /* 0x3E74442D, 0x00000000 */
	5.39030252995776476554e-15, /* 0x3CF84698, 0x80000000 */
	3.28200341580791294123e-22, /* 0x3B78CC51, 0x60000000 */
	1.27065575308067607349e-29, /* 0x39F01B83, 0x80000000 */
	1.22933308981111328932e-36, /* 0x387A2520, 0x40000000 */
	2.73370053816464559624e-44, /* 0x36E38222, 0x80000000 */
	2.16741683877804819444e-51, /* 0x3569F31D, 0x00000000 */
}

func kernelRemPio2(x, y []float64, e0, nx, prec int32, ipio2 []int32) int32 {
	const (
		zero   = 0.0
		one    = 1.0
		two24  = 1.67772160000000000000e+07 /* 0x41700000, 0x00000000 */
		twon24 = 5.96046447753906250000e-08 /* 0x3E700000, 0x00000000 */
	)
	PIo2 := &pio2Table

	var jz, jx, jv, jp, jk, carry, n, i, j, k, m, q0, ih int32
	var iq [20]int32
	var z, fw float64
	var f, fq, q [20]float64

	/* initialize jk*/
	jk = initJK[prec]
	jp = jk

	/* determine jx,jv,q0, note that 3>q0 */
	jx = nx - 1
	jv = (e0 - 3) / 24
	if jv < 0 {
		jv = 0
	}
	q0 = e0 - 24*(jv+1)

	/* set up f[0] to f[jx+jk] where f[jx+jk] = ipio2[jv+jk] */
	j = jv - jx
	m = jx + jk
	for i = 0; i <= m; i, j = i+1, j+1 {
		if j < 0 {
			f[i] = zero
		} else {
			f[i] = float64(ipio2[j])
		}
	}

	/* compute q[0],q[1],...q[jk] */
	for i = 0; i <= jk; i++ {
		for j, fw = 0, 0.0; j <= jx; j++ {
			fw += float64(x[j] * f[jx+i-j])
		}
		q[i] = fw
	}

	jz = jk
recompute:
	/* distill q[] into iq[] reversingly */
	for i, j, z = 0, jz, q[jz]; j > 0; i, j = i+1, j-1 {
		fw = float64(int32(float64(twon24 * z)))
		iq[i] = int32(z - float64(two24*fw))
		z = q[j-1] + fw
	}

	/* compute n */
	z = scalbn(z, q0)                                /* actual value of z */
	z -= float64(8.0 * math.Floor(float64(z*0.125))) /* trim off integer >= 8 */
	n = int32(z)
	z -= float64(n)
	ih = 0
	if q0 > 0 { /* need iq[jz-1] to determine n */
		i = iq[jz-1] >> (24 - q0)
		n += i
		iq[jz-1] -= i << (24 - q0)
		ih = iq[jz-1] >> (23 - q0)
	} else if q0 == 0 {
		ih = iq[jz-1] >> 23
	} else if z >= 0.5 {
		ih = 2
	}

	if ih > 0 { /* q > 0.5 */
		n += 1
		carry = 0
		for i = 0; i < jz; i++ { /* compute 1-q */
			j = iq[i]
			if carry == 0 {
				if j != 0 {
					carry = 1
					iq[i] = 0x1000000 - j
				}
			} else {
				iq[i] = 0xFFFFFF - j
			}
		}
		if q0 > 0 { /* rare case: chance is 1 in 12 */
			switch q0 {
			case 1:
				iq[jz-1] &= 0x7FFFFF
			case 2:
				iq[jz-1] &= 0x3FFFFF
			}
		}
		if ih == 2 {
			z = one - z
			if carry != 0 {
				z -= scalbn(one, q0)
			}
		}
	}

	/* check if recomputation is needed */
	if z == zero {
		j = 0
		for i = jz - 1; i >= jk; i-- {
			j |= iq[i]
		}
		if j == 0 { /* need recomputation */
			for k = 1; jk >= k && iq[jk-k] == 0; k++ {
				/* k = no. of terms needed */
			}

			for i = jz + 1; i <= jz+k; i++ { /* add q[jz+1] to q[jz+k] */
				f[jx+i] = float64(ipio2[jv+i])
				for j, fw = 0, 0.0; j <= jx; j++ {
					fw += float64(x[j] * f[jx+i-j])
				}
				q[i] = fw
			}
			jz += k
			goto recompute
		}
	}

	/* chop off zero terms */
	if z == 0.0 {
		jz -= 1
		q0 -= 24
		for iq[jz] == 0 {
			jz--
			q0 -= 24
		}
	} else { /* break z into 24-bit if necessary */
		z = scalbn(z, -q0)
		if z >= two24 {
			fw = float64(int32(float64(twon24 * z)))
			iq[jz] = int32(z - float64(two24*fw))
			jz += 1
			q0 += 24
			iq[jz] = int32(fw)
		} else {
			iq[jz] = int32(z)
		}
	}

	/* convert integer "bit" chunk to floating-point value */
	fw = scalbn(one, q0)
	for i = jz; i >= 0; i-- {
		q[i] = float64(fw * float64(iq[i]))
		fw = float64(fw * twon24)
	}

	/* compute PIo2[0,...,jp]*q[jz,...,0] */
	for i = jz; i >= 0; i-- {
		for fw, k = 0.0, 0; k <= jp && k <= jz-i; k++ {
			fw += float64(PIo2[k] * q[i+k])
		}
		fq[jz-i] = fw
	}

	/* compress fq[] into y[] */
	switch prec {
	case 0:
		fw = 0.0
		for i = jz; i >= 0; i-- {
			fw += fq[i]
		}
		if ih == 0 {
			y[0] = fw
		} else {
			y[0] = -fw
		}
	case 1, 2:
		fw = 0.0
		for i = jz; i >= 0; i-- {
			fw += fq[i]
		}
		if ih == 0 {
			y[0] = fw
		} else {
			y[0] = -fw
		}
		fw = fq[0] - fw
		for i = 1; i <= jz; i++ {
			fw += fq[i]
		}
		if ih == 0 {
			y[1] = fw
		} else {
			y[1] = -fw
		}
	case 3: /* painful */
		for i = jz; i > 0; i-- {
			fw = fq[i-1] + fq[i]
			fq[i] += fq[i-1] - fw
			fq[i-1] = fw
		}
		for i = jz; i > 1; i-- {
			fw = fq[i-1] + fq[i]
			fq[i] += fq[i-1] - fw
			fq[i-1] = fw
		}
		for fw, i = 0.0, jz; i >= 2; i-- {
			fw += fq[i]
		}
		if ih == 0 {
			y[0] = fq[0]
			y[1] = fq[1]
			y[2] = fw
		} else {
			y[0] = -fq[0]
			y[1] = -fq[1]
			y[2] = -fw
		}
	}
	return n & 7
}

// ---------------------------------------------------------------------------
// __kernel_sin( x, y, iy)
// kernel sin function on [-pi/4, pi/4], pi/4 ~ 0.7854
// Input x is assumed to be bounded by ~pi/4 in magnitude.
// Input y is the tail of x.
// Input iy indicates whether y is 0. (if iy=0, y assume to be 0).
func kernelSin(x, y float64, iy int32) float64 {
	const (
		half = 5.00000000000000000000e-01  /* 0x3FE00000, 0x00000000 */
		S1   = -1.66666666666666324348e-01 /* 0xBFC55555, 0x55555549 */
		S2   = 8.33333333332248946124e-03  /* 0x3F811111, 0x1110F8A6 */
		S3   = -1.98412698298579493134e-04 /* 0xBF2A01A0, 0x19C161D5 */
		S4   = 2.75573137070700676789e-06  /* 0x3EC71DE3, 0x57B1FE7D */
		S5   = -2.50507602534068634195e-08 /* 0xBE5AE5E6, 0x8A2B9CEB */
		S6   = 1.58969099521155010221e-10  /* 0x3DE5D93A, 0x5ACFD57C */
	)
	var z, r, v float64
	ix := getHighWord(x)
	ix &= 0x7FFFFFFF     /* high word of x */
	if ix < 0x3E400000 { /* |x| < 2**-27 */
		if int32(x) == 0 {
			return x /* generate inexact */
		}
	}
	z = float64(x * x)
	v = float64(z * x)
	r = S2 + float64(z*(S3+float64(z*(S4+float64(z*(S5+float64(z*S6)))))))
	if iy == 0 {
		return x + float64(v*(S1+float64(z*r)))
	}
	return x - ((float64(z*(float64(half*y)-float64(v*r))) - y) - float64(v*S1))
}

// ---------------------------------------------------------------------------
// __kernel_tan( x, y, k )
// kernel tan function on [-pi/4, pi/4], pi/4 ~ 0.7854
// Input x is assumed to be bounded by ~pi/4 in magnitude.
// Input y is the tail of x.
// Input k indicates whether tan (if k=1) or
// -1/tan (if k= -1) is returned.

var tanT = [...]float64{
	3.33333333333334091986e-01,  /* 3FD55555, 55555563 */
	1.33333333333201242699e-01,  /* 3FC11111, 1110FE7A */
	5.39682539762260521377e-02,  /* 3FABA1BA, 1BB341FE */
	2.18694882948595424599e-02,  /* 3F9664F4, 8406D637 */
	8.86323982359930005737e-03,  /* 3F8226E3, E96E8493 */
	3.59207910759131235356e-03,  /* 3F6D6D22, C9560328 */
	1.45620945432529025516e-03,  /* 3F57DBC8, FEE08315 */
	5.88041240820264096874e-04,  /* 3F4344D8, F2F26501 */
	2.46463134818469906812e-04,  /* 3F3026F7, 1A8D1068 */
	7.81794442939557092300e-05,  /* 3F147E88, A03792A6 */
	7.14072491382608190305e-05,  /* 3F12B80F, 32F0A7E9 */
	-1.85586374855275456654e-05, /* BEF375CB, DB605373 */
	2.59073051863633712884e-05,  /* 3EFB2A70, 74BF7AD4 */
}

func kernelTan(x, y float64, iy int32) float64 {
	const (
		one    = 1.00000000000000000000e+00 /* 3FF00000, 00000000 */
		pio4   = 7.85398163397448278999e-01 /* 3FE921FB, 54442D18 */
		pio4lo = 3.06161699786838301793e-17 /* 3C81A626, 33145C07 */
	)
	T := &tanT
	var z, r, v, w, s float64

	hx := getHighWord(x)  /* high word of x */
	ix := hx & 0x7FFFFFFF /* high word of |x| */
	if ix < 0x3E300000 {  /* x < 2**-28 */
		if int32(x) == 0 { /* generate inexact */
			low := getLowWord(x)
			if (uint32(ix)|low)|uint32(iy+1) == 0 {
				return one / math.Abs(x)
			} else if iy == 1 {
				return x
			} else { /* compute -1 / (x+y) carefully */
				var a, t float64
				w = x + y
				z = w
				z = setLowWord(z, 0)
				v = y - (z - x)
				a = -one / w
				t = a
				t = setLowWord(t, 0)
				s = one + float64(t*z)
				return t + float64(a*(s+float64(t*v)))
			}
		}
	}
	if ix >= 0x3FE59428 { /* |x| >= 0.6744 */
		if hx < 0 {
			x = -x
			y = -y
		}
		z = pio4 - x
		w = pio4lo - y
		x = z + w
		y = 0.0
	}
	z = float64(x * x)
	w = float64(z * z)
	/*
	 * Break x^5*(T[1]+x^2*T[2]+...) into
	 * x^5(T[1]+x^4*T[3]+...+x^20*T[11]) +
	 * x^5(x^2*(T[2]+x^4*T[4]+...+x^22*[T12]))
	 */
	r = T[1] + float64(w*(T[3]+float64(w*(T[5]+float64(w*(T[7]+float64(w*(T[9]+float64(w*T[11])))))))))
	v = float64(z * (T[2] + float64(w*(T[4]+float64(w*(T[6]+float64(w*(T[8]+float64(w*(T[10]+float64(w*T[12])))))))))))
	s = float64(z * x)
	r = y + float64(z*(float64(s*(r+v))+y))
	r += float64(T[0] * s)
	w = x + r
	if ix >= 0x3FE59428 {
		v = float64(iy)
		return float64(1-((hx>>30)&2)) * (v - float64(2.0*(x-(float64(w*w)/(w+v)-r))))
	}
	if iy == 1 {
		return w
	}
	/*
	 * if allow error up to 2 ulp, simply return
	 * -1.0 / (x+r) here
	 */
	/* compute -1.0 / (x+r) accurately */
	var a, t float64
	z = w
	z = setLowWord(z, 0)
	v = r - (z - x) /* z+v = r+x */
	a = -1.0 / w    /* a = -1.0/w */
	t = a
	t = setLowWord(t, 0)
	s = 1.0 + float64(t*z)
	return t + float64(a*(s+float64(t*v)))
}

// ---------------------------------------------------------------------------
// Inverse trigonometric functions.

const (
	pS0 = 1.66666666666666657415e-01  /* 0x3FC55555, 0x55555555 */
	pS1 = -3.25565818622400915405e-01 /* 0xBFD4D612, 0x03EB6F7D */
	pS2 = 2.01212532134862925881e-01  /* 0x3FC9C155, 0x0E884455 */
	pS3 = -4.00555345006794114027e-02 /* 0xBFA48228, 0xB5688F3B */
	pS4 = 7.91534994289814532176e-04  /* 0x3F49EFE0, 0x7501B288 */
	pS5 = 3.47933107596021167570e-05  /* 0x3F023DE1, 0x0DFDF709 */
	qS1 = -2.40339491173441421878e+00 /* 0xC0033A27, 0x1C8A2D4B */
	qS2 = 2.02094576023350569471e+00  /* 0x40002AE5, 0x9C598AC8 */
	qS3 = -6.88283971605453293030e-01 /* 0xBFE6066C, 0x1B8D0159 */
	qS4 = 7.70381505559019352791e-02  /* 0x3FB3B8C5, 0xB12E9282 */
)

func asinP(z float64) float64 {
	return float64(z * (pS0 + float64(z*(pS1+float64(z*(pS2+float64(z*(pS3+float64(z*(pS4+float64(z*pS5)))))))))))
}

func asinQ(z float64) float64 {
	return 1.0 + float64(z*(qS1+float64(z*(qS2+float64(z*(qS3+float64(z*qS4)))))))
}

// Acos returns the arc cosine of x, as V8's Math.acos.
func Acos(x float64) float64 {
	const (
		one     = 1.00000000000000000000e+00 /* 0x3FF00000, 0x00000000 */
		pi      = 3.14159265358979311600e+00 /* 0x400921FB, 0x54442D18 */
		pio2_hi = 1.57079632679489655800e+00 /* 0x3FF921FB, 0x54442D18 */
		pio2_lo = 6.12323399573676603587e-17 /* 0x3C91A626, 0x33145C07 */
	)
	var z, p, q, r, w, s, c, df float64
	hx := getHighWord(x)
	ix := hx & 0x7FFFFFFF
	if ix >= 0x3FF00000 { /* |x| >= 1 */
		lx := getLowWord(x)
		if uint32(ix-0x3FF00000)|lx == 0 { /* |x|==1 */
			if hx > 0 {
				return 0.0 /* acos(1) = 0  */
			}
			return vPi + float64(2.0*vPio2Lo) /* acos(-1)= pi */
		}
		return math.NaN() // acos(|x|>1) is NaN
	}
	if ix < 0x3FE00000 { /* |x| < 0.5 */
		if ix <= 0x3C600000 {
			return vPio2Hi + vPio2Lo /*if|x|<2**-57*/
		}
		z = float64(x * x)
		p = asinP(z)
		q = asinQ(z)
		r = p / q
		return pio2_hi - (x - (pio2_lo - float64(x*r)))
	} else if hx < 0 { /* x < -0.5 */
		z = float64((one + x) * 0.5)
		p = asinP(z)
		q = asinQ(z)
		s = math.Sqrt(z)
		r = p / q
		w = float64(r*s) - pio2_lo
		return pi - float64(2.0*(s+w))
	}
	/* x > 0.5 */
	z = float64((one - x) * 0.5)
	s = math.Sqrt(z)
	df = s
	df = setLowWord(df, 0)
	c = (z - float64(df*df)) / (s + df)
	p = asinP(z)
	q = asinQ(z)
	r = p / q
	w = float64(r*s) + c
	return float64(2.0 * (df + w))
}

// Acosh returns the inverse hyperbolic cosine of x, as V8's Math.acosh.
func Acosh(x float64) float64 {
	const (
		one = 1.0
		ln2 = 6.93147180559945286227e-01 /* 0x3FE62E42, 0xFEFA39EF */
	)
	var t float64
	bits := math.Float64bits(x)
	hx := int32(bits >> 32)
	lx := uint32(bits)
	if hx < 0x3FF00000 { /* x < 1 */
		return math.NaN()
	} else if hx >= 0x41B00000 { /* x > 2**28 */
		if hx >= 0x7FF00000 { /* x is inf of NaN */
			return x + x
		}
		return Log(x) + ln2 /* acosh(huge)=log(2x) */
	} else if uint32(hx-0x3FF00000)|lx == 0 {
		return 0.0 /* acosh(1) = 0 */
	} else if hx > 0x40000000 { /* 2**28 > x > 2 */
		t = float64(x * x)
		return Log(float64(2.0*x) - one/(x+math.Sqrt(t-one)))
	}
	/* 1<x<2 */
	t = x - one
	return Log1p(t + math.Sqrt(float64(2.0*t)+float64(t*t)))
}

// Asin returns the arc sine of x, as V8's Math.asin.
func Asin(x float64) float64 {
	const (
		one     = 1.00000000000000000000e+00 /* 0x3FF00000, 0x00000000 */
		pio2_hi = 1.57079632679489655800e+00 /* 0x3FF921FB, 0x54442D18 */
		pio2_lo = 6.12323399573676603587e-17 /* 0x3C91A626, 0x33145C07 */
		pio4_hi = 7.85398163397448278999e-01 /* 0x3FE921FB, 0x54442D18 */
	)
	var t, w, p, q, c, r, s float64

	t = 0
	hx := getHighWord(x)
	ix := hx & 0x7FFFFFFF
	if ix >= 0x3FF00000 { /* |x|>= 1 */
		lx := getLowWord(x)
		if uint32(ix-0x3FF00000)|lx == 0 { /* asin(1)=+-pi/2 with inexact */
			return float64(x*pio2_hi) + float64(x*pio2_lo)
		}
		return math.NaN() // asin(|x|>1) is NaN
	} else if ix < 0x3FE00000 { /* |x|<0.5 */
		if ix < 0x3E400000 { /* if |x| < 2**-27 */
			if vHuge+x > one {
				return x /* return x with inexact if x!=0*/
			}
		} else {
			t = float64(x * x)
		}
		p = asinP(t)
		q = asinQ(t)
		w = p / q
		return x + float64(x*w)
	}
	/* 1> |x|>= 0.5 */
	w = one - math.Abs(x)
	t = float64(w * 0.5)
	p = asinP(t)
	q = asinQ(t)
	s = math.Sqrt(t)
	if ix >= 0x3FEF3333 { /* if |x| > 0.975 */
		w = p / q
		t = pio2_hi - (float64(2.0*(s+float64(s*w))) - pio2_lo)
	} else {
		w = s
		w = setLowWord(w, 0)
		c = (t - float64(w*w)) / (s + w)
		r = p / q
		p = float64(float64(2.0*s)*r) - (pio2_lo - float64(2.0*c))
		q = pio4_hi - float64(2.0*w)
		t = pio4_hi - (p - q)
	}
	if hx > 0 {
		return t
	}
	return -t
}

// Asinh returns the inverse hyperbolic sine of x, as V8's Math.asinh.
func Asinh(x float64) float64 {
	const (
		one = 1.00000000000000000000e+00 /* 0x3FF00000, 0x00000000 */
		ln2 = 6.93147180559945286227e-01 /* 0x3FE62E42, 0xFEFA39EF */
	)
	var t, w float64
	hx := getHighWord(x)
	ix := hx & 0x7FFFFFFF
	if ix >= 0x7FF00000 {
		return x + x /* x is inf or NaN */
	}
	if ix < 0x3E300000 { /* |x|<2**-28 */
		if vHuge+x > one {
			return x /* return x inexact except 0 */
		}
	}
	if ix > 0x41B00000 { /* |x| > 2**28 */
		w = Log(math.Abs(x)) + ln2
	} else if ix > 0x40000000 { /* 2**28 > |x| > 2.0 */
		t = math.Abs(x)
		w = Log(float64(2.0*t) + one/(math.Sqrt(float64(x*x)+one)+t))
	} else { /* 2.0 > |x| > 2**-28 */
		t = float64(x * x)
		w = Log1p(math.Abs(x) + t/(one+math.Sqrt(one+t)))
	}
	if hx > 0 {
		return w
	}
	return -w
}

var atanHi = [...]float64{
	4.63647609000806093515e-01, /* atan(0.5)hi 0x3FDDAC67, 0x0561BB4F */
	7.85398163397448278999e-01, /* atan(1.0)hi 0x3FE921FB, 0x54442D18 */
	9.82793723247329054082e-01, /* atan(1.5)hi 0x3FEF730B, 0xD281F69B */
	1.57079632679489655800e+00, /* atan(inf)hi 0x3FF921FB, 0x54442D18 */
}

var atanLo = [...]float64{
	2.26987774529616870924e-17, /* atan(0.5)lo 0x3C7A2B7F, 0x222F65E2 */
	3.06161699786838301793e-17, /* atan(1.0)lo 0x3C81A626, 0x33145C07 */
	1.39033110312309984516e-17, /* atan(1.5)lo 0x3C700788, 0x7AF0CBBD */
	6.12323399573676603587e-17, /* atan(inf)lo 0x3C91A626, 0x33145C07 */
}

var aT = [...]float64{
	3.33333333333329318027e-01,  /* 0x3FD55555, 0x5555550D */
	-1.99999999998764832476e-01, /* 0xBFC99999, 0x9998EBC4 */
	1.42857142725034663711e-01,  /* 0x3FC24924, 0x920083FF */
	-1.11111104054623557880e-01, /* 0xBFBC71C6, 0xFE231671 */
	9.09088713343650656196e-02,  /* 0x3FB745CD, 0xC54C206E */
	-7.69187620504482999495e-02, /* 0xBFB3B0F2, 0xAF749A6D */
	6.66107313738753120669e-02,  /* 0x3FB10D66, 0xA0D03D51 */
	-5.83357013379057348645e-02, /* 0xBFADDE2D, 0x52DEFD9A */
	4.97687799461593236017e-02,  /* 0x3FA97B4B, 0x24760DEB */
	-3.65315727442169155270e-02, /* 0xBFA2B444, 0x2C6A6C2F */
	1.62858201153657823623e-02,  /* 0x3F90AD3A, 0xE322DA11 */
}

// Atan returns the arc tangent of x, as V8's Math.atan.
func Atan(x float64) float64 {
	const one = 1.0
	var w, s1, s2, z float64
	var id int32

	hx := getHighWord(x)
	ix := hx & 0x7FFFFFFF
	if ix >= 0x44100000 { /* if |x| >= 2^66 */
		low := getLowWord(x)
		if ix > 0x7FF00000 || (ix == 0x7FF00000 && low != 0) {
			return x + x /* NaN */
		}
		if hx > 0 {
			return atanHi[3] + atanLo[3]
		}
		return -atanHi[3] - atanLo[3]
	}
	if ix < 0x3FDC0000 { /* |x| < 0.4375 */
		if ix < 0x3E400000 { /* |x| < 2^-27 */
			if vHuge+x > one {
				return x /* raise inexact */
			}
		}
		id = -1
	} else {
		x = math.Abs(x)
		if ix < 0x3FF30000 { /* |x| < 1.1875 */
			if ix < 0x3FE60000 { /* 7/16 <=|x|<11/16 */
				id = 0
				x = (float64(2.0*x) - one) / (2.0 + x)
			} else { /* 11/16<=|x|< 19/16 */
				id = 1
				x = (x - one) / (x + one)
			}
		} else {
			if ix < 0x40038000 { /* |x| < 2.4375 */
				id = 2
				x = (x - 1.5) / (one + float64(1.5*x))
			} else { /* 2.4375 <= |x| < 2^66 */
				id = 3
				x = -1.0 / x
			}
		}
	}
	/* end of argument reduction */
	z = float64(x * x)
	w = float64(z * z)
	/* break sum from i=0 to 10 aT[i]z**(i+1) into odd and even poly */
	s1 = float64(z * (aT[0] + float64(w*(aT[2]+float64(w*(aT[4]+float64(w*(aT[6]+float64(w*(aT[8]+float64(w*aT[10])))))))))))
	s2 = float64(w * (aT[1] + float64(w*(aT[3]+float64(w*(aT[5]+float64(w*(aT[7]+float64(w*aT[9])))))))))
	if id < 0 {
		return x - float64(x*(s1+s2))
	}
	z = atanHi[id] - ((float64(x*(s1+s2)) - atanLo[id]) - x)
	if hx < 0 {
		return -z
	}
	return z
}

// Atan2 returns the arc tangent of y/x, as V8's Math.atan2(y, x).
func Atan2(y, x float64) float64 {
	const zero = 0.0
	var z float64
	var k, m int32

	xb := math.Float64bits(x)
	hx, lx := int32(xb>>32), uint32(xb)
	ix := hx & 0x7FFFFFFF
	yb := math.Float64bits(y)
	hy, ly := int32(yb>>32), uint32(yb)
	iy := hy & 0x7FFFFFFF
	if (uint32(ix)|((lx|uint32(-int32(lx)))>>31)) > 0x7FF00000 ||
		(uint32(iy)|((ly|uint32(-int32(ly)))>>31)) > 0x7FF00000 {
		return x + y /* x or y is NaN */
	}
	if uint32(hx-0x3FF00000)|lx == 0 {
		return Atan(y) /* x=1.0 */
	}
	m = ((hy >> 31) & 1) | ((hx >> 30) & 2) /* 2*sign(x)+sign(y) */

	/* when y = 0 */
	if uint32(iy)|ly == 0 {
		switch m {
		case 0, 1:
			return y /* atan(+-0,+anything)=+-0 */
		case 2:
			return vPi + vTiny /* atan(+0,-anything) = pi */
		case 3:
			return -vPi - vTiny /* atan(-0,-anything) =-pi */
		}
	}
	/* when x = 0 */
	if uint32(ix)|lx == 0 {
		if hy < 0 {
			return -vPiO2 - vTiny
		}
		return vPiO2 + vTiny
	}

	/* when x is INF */
	if ix == 0x7FF00000 {
		if iy == 0x7FF00000 {
			switch m {
			case 0:
				return vPiO4 + vTiny /* atan(+INF,+INF) */
			case 1:
				return -vPiO4 - vTiny /* atan(-INF,+INF) */
			case 2:
				return float64(3.0*vPiO4) + vTiny /*atan(+INF,-INF)*/
			case 3:
				return float64(-3.0*vPiO4) - vTiny /*atan(-INF,-INF)*/
			}
		} else {
			switch m {
			case 0:
				return zero /* atan(+...,+INF) */
			case 1:
				return math.Copysign(0, -1) /* atan(-...,+INF) */
			case 2:
				return vPi + vTiny /* atan(+...,-INF) */
			case 3:
				return -vPi - vTiny /* atan(-...,-INF) */
			}
		}
	}
	/* when y is INF */
	if iy == 0x7FF00000 {
		if hy < 0 {
			return -vPiO2 - vTiny
		}
		return vPiO2 + vTiny
	}

	/* compute y/x */
	k = (iy - ix) >> 20
	if k > 60 { /* |y/x| >  2**60 */
		z = vPiO2 + float64(0.5*vPiLo)
		m &= 1
	} else if hx < 0 && k < -60 {
		z = 0.0 /* 0 > |y|/x > -2**-60 */
	} else {
		z = Atan(math.Abs(y / x)) /* safe to do y/x */
	}
	switch m {
	case 0:
		return z /* atan(+,+) */
	case 1:
		return -z /* atan(-,+) */
	case 2:
		return vPi - (z - vPiLo) /* atan(+,-) */
	default: /* case 3 */
		return (z - vPiLo) - vPi /* atan(-,-) */
	}
}

// ---------------------------------------------------------------------------
// Trigonometric functions.

// Cos returns the cosine of x, as V8's Math.cos.
func Cos(x float64) float64 {
	var y [2]float64
	z := 0.0

	/* High word of x. */
	ix := getHighWord(x)

	/* |x| ~< pi/4 */
	ix &= 0x7FFFFFFF
	if ix <= 0x3FE921FB {
		return kernelCos(x, z)
	} else if ix >= 0x7FF00000 {
		/* cos(Inf or NaN) is NaN */
		return x - x
	}
	/* argument reduction needed */
	n := remPio2(x, &y)
	switch n & 3 {
	case 0:
		return kernelCos(y[0], y[1])
	case 1:
		return -kernelSin(y[0], y[1], 1)
	case 2:
		return -kernelCos(y[0], y[1])
	default:
		return kernelSin(y[0], y[1], 1)
	}
}

// Sin returns the sine of x, as V8's Math.sin.
func Sin(x float64) float64 {
	var y [2]float64
	z := 0.0

	/* High word of x. */
	ix := getHighWord(x)

	/* |x| ~< pi/4 */
	ix &= 0x7FFFFFFF
	if ix <= 0x3FE921FB {
		return kernelSin(x, z, 0)
	} else if ix >= 0x7FF00000 {
		/* sin(Inf or NaN) is NaN */
		return x - x
	}
	/* argument reduction needed */
	n := remPio2(x, &y)
	switch n & 3 {
	case 0:
		return kernelSin(y[0], y[1], 1)
	case 1:
		return kernelCos(y[0], y[1])
	case 2:
		return -kernelSin(y[0], y[1], 1)
	default:
		return -kernelCos(y[0], y[1])
	}
}

// Tan returns the tangent of x, as V8's Math.tan.
func Tan(x float64) float64 {
	var y [2]float64
	z := 0.0

	/* High word of x. */
	ix := getHighWord(x)

	/* |x| ~< pi/4 */
	ix &= 0x7FFFFFFF
	if ix <= 0x3FE921FB {
		return kernelTan(x, z, 1)
	} else if ix >= 0x7FF00000 {
		/* tan(Inf or NaN) is NaN */
		return x - x /* NaN */
	}
	/* argument reduction needed */
	n := remPio2(x, &y)
	/* 1 -> n even, -1 -> n odd */
	return kernelTan(y[0], y[1], 1-((n&1)<<1))
}

// ---------------------------------------------------------------------------
// Exponential functions.

var (
	expHalF  = [2]float64{0.5, -0.5}
	expLn2HI = [2]float64{6.93147180369123816490e-01, /* 0x3FE62E42, 0xFEE00000 */
		-6.93147180369123816490e-01} /* 0xBFE62E42, 0xFEE00000 */
	expLn2LO = [2]float64{1.90821492927058770002e-10, /* 0x3DEA39EF, 0x35793C76 */
		-1.90821492927058770002e-10} /* 0xBDEA39EF, 0x35793C76 */
)

// Exp returns e**x, as V8's Math.exp.
func Exp(x float64) float64 {
	const (
		one         = 1.0
		o_threshold = 7.09782712893383973096e+02  /* 0x40862E42, 0xFEFA39EF */
		u_threshold = -7.45133219101941108420e+02 /* 0xC0874910, 0xD52D3051 */
		invln2      = 1.44269504088896338700e+00  /* 0x3FF71547, 0x652B82FE */
		P1          = 1.66666666666666019037e-01  /* 0x3FC55555, 0x5555553E */
		P2          = -2.77777777770155933842e-03 /* 0xBF66C16C, 0x16BEBD93 */
		P3          = 6.61375632143793436117e-05  /* 0x3F11566A, 0xAF25DE2C */
		P4          = -1.65339022054652515390e-06 /* 0xBEBBBD41, 0xC5D26BF1 */
		P5          = 4.13813679705723846039e-08  /* 0x3E663769, 0x72BEA4D0 */
		E           = 2.718281828459045           /* 0x4005BF0A, 0x8B145769 */
	)
	var y, hi, lo, c, t, twopk float64
	var k, xsb int32

	hx := uint32(math.Float64bits(x) >> 32)
	xsb = int32((hx >> 31) & 1) /* sign bit of x */
	hx &= 0x7FFFFFFF            /* high word of |x| */

	/* filter out non-finite argument */
	if hx >= 0x40862E42 { /* if |x|>=709.78... */
		if hx >= 0x7FF00000 {
			lx := getLowWord(x)
			if (hx&0xFFFFF)|lx != 0 {
				return x + x /* NaN */
			}
			if xsb == 0 { /* exp(+-inf)={inf,0} */
				return x
			}
			return 0.0
		}
		if x > o_threshold {
			return vHuge * vHuge /* overflow */
		}
		if x < u_threshold {
			return vTwom1000 * vTwom1000 /* underflow */
		}
	}

	/* argument reduction */
	if hx > 0x3FD62E42 { /* if  |x| > 0.5 ln2 */
		if hx < 0x3FF0A2B2 { /* and |x| < 1.5 ln2 */
			/* TODO(rtoy): We special case exp(1) here to return the correct
			 * value of E, as the computation below would get the last bit
			 * wrong. We should probably fix the algorithm instead.
			 */
			if x == 1.0 {
				return E
			}
			hi = x - expLn2HI[xsb]
			lo = expLn2LO[xsb]
			k = 1 - xsb - xsb
		} else {
			k = int32(float64(invln2*x) + expHalF[xsb])
			t = float64(k)
			hi = x - float64(t*expLn2HI[0]) /* t*ln2HI is exact here */
			lo = float64(t * expLn2LO[0])
		}
		x = hi - lo
	} else if hx < 0x3E300000 { /* when |x|<2**-28 */
		if vHuge+x > one {
			return one + x /* trigger inexact */
		}
	} else {
		k = 0
	}

	/* x is now in primary range */
	t = float64(x * x)
	if k >= -1021 {
		twopk = insertWords(uint32(0x3FF00000+int32(uint32(k)<<20)), 0)
	} else {
		twopk = insertWords(0x3FF00000+(uint32(k+1000)<<20), 0)
	}
	c = x - float64(t*(P1+float64(t*(P2+float64(t*(P3+float64(t*(P4+float64(t*P5)))))))))
	if k == 0 {
		return one - (float64(x*c)/(c-2.0) - x)
	}
	y = one - ((lo - float64(x*c)/(2.0-c)) - hi)
	if k >= -1021 {
		if k == 1024 {
			return y * 2.0 * vTwo1023
		}
		return y * twopk
	}
	return y * twopk * vTwom1000
}

// Expm1 returns e**x - 1, as V8's Math.expm1.
func Expm1(x float64) float64 {
	const (
		one         = 1.0
		o_threshold = 7.09782712893383973096e+02 /* 0x40862E42, 0xFEFA39EF */
		ln2_hi      = 6.93147180369123816490e-01 /* 0x3FE62E42, 0xFEE00000 */
		ln2_lo      = 1.90821492927058770002e-10 /* 0x3DEA39EF, 0x35793C76 */
		invln2      = 1.44269504088896338700e+00 /* 0x3FF71547, 0x652B82FE */
		/* Scaled Q's: Qn_here = 2**n * Qn_above, for R(2*z) where z = hxs =
		   x*x/2: */
		Q1 = -3.33333333333331316428e-02 /* BFA11111 111110F4 */
		Q2 = 1.58730158725481460165e-03  /* 3F5A01A0 19FE5585 */
		Q3 = -7.93650757867487942473e-05 /* BF14CE19 9EAADBB7 */
		Q4 = 4.00821782732936239552e-06  /* 3ED0CFCA 86E65239 */
		Q5 = -2.01099218183624371326e-07 /* BE8AFDB7 6E09C32D */
	)
	var y, hi, lo, c, t, e, hxs, hfx, r1, twopk float64
	var k int32

	hx := uint32(math.Float64bits(x) >> 32)
	xsb := hx & 0x80000000 /* sign bit of x */
	hx &= 0x7FFFFFFF       /* high word of |x| */

	/* filter out huge and non-finite argument */
	if hx >= 0x4043687A { /* if |x|>=56*ln2 */
		if hx >= 0x40862E42 { /* if |x|>=709.78... */
			if hx >= 0x7FF00000 {
				low := getLowWord(x)
				if (hx&0xFFFFF)|low != 0 {
					return x + x /* NaN */
				}
				if xsb == 0 { /* exp(+-inf)={inf,-1} */
					return x
				}
				return -1.0
			}
			if x > o_threshold {
				return vHuge * vHuge /* overflow */
			}
		}
		if xsb != 0 { /* x < -56*ln2, return -1.0 with inexact */
			if x+vTiny < 0.0 { /* raise inexact */
				return vTiny - one /* return -1 */
			}
		}
	}

	/* argument reduction */
	if hx > 0x3FD62E42 { /* if  |x| > 0.5 ln2 */
		if hx < 0x3FF0A2B2 { /* and |x| < 1.5 ln2 */
			if xsb == 0 {
				hi = x - ln2_hi
				lo = ln2_lo
				k = 1
			} else {
				hi = x + ln2_hi
				lo = -ln2_lo
				k = -1
			}
		} else {
			if xsb == 0 {
				k = int32(float64(invln2*x) + 0.5)
			} else {
				k = int32(float64(invln2*x) + -0.5)
			}
			t = float64(k)
			hi = x - float64(t*ln2_hi) /* t*ln2_hi is exact here */
			lo = float64(t * ln2_lo)
		}
		x = hi - lo
		c = (hi - x) - lo
	} else if hx < 0x3C900000 { /* when |x|<2**-54, return x */
		t = vHuge + x /* return x with inexact flags when x!=0 */
		return x - (t - (vHuge + x))
	} else {
		k = 0
	}

	/* x is now in primary range */
	hfx = float64(0.5 * x)
	hxs = float64(x * hfx)
	r1 = one + float64(hxs*(Q1+float64(hxs*(Q2+float64(hxs*(Q3+float64(hxs*(Q4+float64(hxs*Q5)))))))))
	t = 3.0 - float64(r1*hfx)
	e = float64(hxs * ((r1 - t) / (6.0 - float64(x*t))))
	if k == 0 {
		return x - (float64(x*e) - hxs) /* c is 0 */
	}
	twopk = insertWords(uint32(0x3FF00000+int32(uint32(k)<<20)), 0) /* 2^k */
	e = float64(x*(e-c)) - c
	e -= hxs
	if k == -1 {
		return float64(0.5*(x-e)) - 0.5
	}
	if k == 1 {
		if x < -0.25 {
			return float64(-2.0 * (e - (x + 0.5)))
		}
		return one + float64(2.0*(x-e))
	}
	if k <= -2 || k > 56 { /* suffice to return exp(x)-1 */
		y = one - (e - x)
		// TODO(mvstanton): is this replacement for the hex float
		// sufficient?
		// if (k == 1024) y = y*2.0*0x1p1023;
		if k == 1024 {
			y = float64(float64(y*2.0) * 8.98846567431158e+307)
		} else {
			y = float64(y * twopk)
		}
		return y - one
	}
	t = one
	if k < 20 {
		t = setHighWord(t, uint32(0x3FF00000-(0x200000>>k))) /* t=1-2^-k */
		y = t - (e - x)
		y = float64(y * twopk)
	} else {
		t = setHighWord(t, uint32((0x3FF-k)<<20)) /* 2^-k */
		y = x - (e + t)
		y += one
		y = float64(y * twopk)
	}
	return y
}

// Atanh returns the inverse hyperbolic tangent of x, as V8's Math.atanh.
func Atanh(x float64) float64 {
	const (
		one  = 1.0
		zero = 0.0
	)
	var t float64
	bits := math.Float64bits(x)
	hx := int32(bits >> 32)
	lx := uint32(bits)
	ix := hx & 0x7FFFFFFF
	if (uint32(ix) | ((lx | uint32(-int32(lx))) >> 31)) > 0x3FF00000 {
		/* |x|>1 */
		return math.NaN()
	}
	if ix == 0x3FF00000 {
		if x > 0 {
			return math.Inf(1)
		}
		return math.Inf(-1)
	}
	if ix < 0x3E300000 && (vHuge+x) > zero {
		return x /* x<2**-28 */
	}
	x = setHighWord(x, uint32(ix))
	if ix < 0x3FE00000 { /* x < 0.5 */
		t = x + x
		t = float64(0.5 * Log1p(t+float64(t*x)/(one-x)))
	} else {
		t = float64(0.5 * Log1p((x+x)/(one-x)))
	}
	if hx >= 0 {
		return t
	}
	return -t
}

// ---------------------------------------------------------------------------
// Logarithms.

// Log returns the natural logarithm of x, as V8's Math.log.
func Log(x float64) float64 {
	const (
		ln2_hi = 6.93147180369123816490e-01 /* 3fe62e42 fee00000 */
		ln2_lo = 1.90821492927058770002e-10 /* 3dea39ef 35793c76 */
		two54  = 1.80143985094819840000e+16 /* 43500000 00000000 */
		Lg1    = 6.666666666666735130e-01   /* 3FE55555 55555593 */
		Lg2    = 3.999999999940941908e-01   /* 3FD99999 9997FA04 */
		Lg3    = 2.857142874366239149e-01   /* 3FD24924 94229359 */
		Lg4    = 2.222219843214978396e-01   /* 3FCC71C5 1D8E78AF */
		Lg5    = 1.818357216161805012e-01   /* 3FC74664 96CB03DE */
		Lg6    = 1.531383769920937332e-01   /* 3FC39A09 D078C69F */
		Lg7    = 1.479819860511658591e-01   /* 3FC2F112 DF3E5244 */
		zero   = 0.0
	)
	var hfsq, f, s, z, R, w, t1, t2, dk float64
	var k, i, j int32

	bits := math.Float64bits(x)
	hx := int32(bits >> 32)
	lx := uint32(bits)

	k = 0
	if hx < 0x00100000 { /* x < 2**-1022  */
		if uint32(hx&0x7FFFFFFF)|lx == 0 {
			return math.Inf(-1) /* log(+-0)=-inf */
		}
		if hx < 0 {
			return math.NaN() /* log(-#) = NaN */
		}
		k -= 54
		x *= two54 /* subnormal number, scale up x */
		hx = getHighWord(x)
	}
	if hx >= 0x7FF00000 {
		return x + x
	}
	k += (hx >> 20) - 1023
	hx &= 0x000FFFFF
	i = (hx + 0x95F64) & 0x100000
	x = setHighWord(x, uint32(hx|(i^0x3FF00000))) /* normalize x or x/2 */
	k += i >> 20
	f = x - 1.0
	if (0x000FFFFF & (2 + hx)) < 3 { /* -2**-20 <= f < 2**-20 */
		if f == zero {
			if k == 0 {
				return zero
			}
			dk = float64(k)
			return float64(dk*ln2_hi) + float64(dk*ln2_lo)
		}
		R = float64(float64(f*f) * (0.5 - float64(0.33333333333333333*f)))
		if k == 0 {
			return f - R
		}
		dk = float64(k)
		return float64(dk*ln2_hi) - ((R - float64(dk*ln2_lo)) - f)
	}
	s = f / (2.0 + f)
	dk = float64(k)
	z = float64(s * s)
	i = hx - 0x6147A
	w = float64(z * z)
	j = 0x6B851 - hx
	t1 = float64(w * (Lg2 + float64(w*(Lg4+float64(w*Lg6)))))
	t2 = float64(z * (Lg1 + float64(w*(Lg3+float64(w*(Lg5+float64(w*Lg7)))))))
	i |= j
	R = t2 + t1
	if i > 0 {
		hfsq = float64(float64(0.5*f) * f)
		if k == 0 {
			return f - (hfsq - float64(s*(hfsq+R)))
		}
		return float64(dk*ln2_hi) - ((hfsq - (float64(s*(hfsq+R)) + float64(dk*ln2_lo))) - f)
	}
	if k == 0 {
		return f - float64(s*(f-R))
	}
	return float64(dk*ln2_hi) - ((float64(s*(f-R)) - float64(dk*ln2_lo)) - f)
}

// Log1p returns log(1+x), as V8's Math.log1p.
func Log1p(x float64) float64 {
	const (
		ln2_hi = 6.93147180369123816490e-01 /* 3fe62e42 fee00000 */
		ln2_lo = 1.90821492927058770002e-10 /* 3dea39ef 35793c76 */
		two54  = 1.80143985094819840000e+16 /* 43500000 00000000 */
		Lp1    = 6.666666666666735130e-01   /* 3FE55555 55555593 */
		Lp2    = 3.999999999940941908e-01   /* 3FD99999 9997FA04 */
		Lp3    = 2.857142874366239149e-01   /* 3FD24924 94229359 */
		Lp4    = 2.222219843214978396e-01   /* 3FCC71C5 1D8E78AF */
		Lp5    = 1.818357216161805012e-01   /* 3FC74664 96CB03DE */
		Lp6    = 1.531383769920937332e-01   /* 3FC39A09 D078C69F */
		Lp7    = 1.479819860511658591e-01   /* 3FC2F112 DF3E5244 */
		zero   = 0.0
	)
	var hfsq, f, c, s, z, R, u float64
	var k, hu int32

	hx := getHighWord(x)
	ax := hx & 0x7FFFFFFF

	k = 1
	if hx < 0x3FDA827A { /* 1+x < sqrt(2)+ */
		if ax >= 0x3FF00000 { /* x <= -1.0 */
			if x == -1.0 {
				return math.Inf(-1) /* log1p(-1)=+inf */
			}
			return math.NaN() // log1p(x<-1)=NaN
		}
		if ax < 0x3E200000 { /* |x| < 2**-29 */
			if two54+x > zero && /* raise inexact */
				ax < 0x3C900000 { /* |x| < 2**-54 */
				return x
			}
			return x - float64(float64(x*x)*0.5)
		}
		if hx > 0 || hx <= -0x402D413C /* (int32_t)0xBFD2BEC4 */ {
			k = 0
			f = x
			hu = 1
		} /* sqrt(2)/2- <= 1+x < sqrt(2)+ */
	}
	if hx >= 0x7FF00000 {
		return x + x
	}
	if k != 0 {
		if hx < 0x43400000 {
			u = 1.0 + x
			hu = getHighWord(u)
			k = (hu >> 20) - 1023
			if k > 0 { /* correction term */
				c = 1.0 - (u - x)
			} else {
				c = x - (u - 1.0)
			}
			c /= u
		} else {
			u = x
			hu = getHighWord(u)
			k = (hu >> 20) - 1023
			c = 0
		}
		hu &= 0x000FFFFF
		/*
		 * The approximation to sqrt(2) used in thresholds is not
		 * critical.  However, the ones used above must give less
		 * strict bounds than the one here so that the k==0 case is
		 * never reached from here, since here we have committed to
		 * using the correction term but don't use it if k==0.
		 */
		if hu < 0x6A09E { /* u ~< sqrt(2) */
			u = setHighWord(u, uint32(hu|0x3FF00000)) /* normalize u */
		} else {
			k += 1
			u = setHighWord(u, uint32(hu|0x3FE00000)) /* normalize u/2 */
			hu = (0x00100000 - hu) >> 2
		}
		f = u - 1.0
	}
	hfsq = float64(float64(0.5*f) * f)
	if hu == 0 { /* |f| < 2**-20 */
		if f == zero {
			if k == 0 {
				return zero
			}
			c += float64(float64(k) * ln2_lo)
			return float64(float64(k)*ln2_hi) + c
		}
		R = float64(hfsq * (1.0 - float64(0.66666666666666666*f)))
		if k == 0 {
			return f - R
		}
		return float64(float64(k)*ln2_hi) - ((R - (float64(float64(k)*ln2_lo) + c)) - f)
	}
	s = f / (2.0 + f)
	z = float64(s * s)
	R = float64(z * (Lp1 + float64(z*(Lp2+float64(z*(Lp3+float64(z*(Lp4+float64(z*(Lp5+float64(z*(Lp6+float64(z*Lp7)))))))))))))
	if k == 0 {
		return f - (hfsq - float64(s*(hfsq+R)))
	}
	return float64(float64(k)*ln2_hi) - ((hfsq - (float64(s*(hfsq+R)) + (float64(float64(k)*ln2_lo) + c))) - f)
}

const (
	kLg1 = 6.666666666666735130e-01 /* 3FE55555 55555593 */
	kLg2 = 3.999999999940941908e-01 /* 3FD99999 9997FA04 */
	kLg3 = 2.857142874366239149e-01 /* 3FD24924 94229359 */
	kLg4 = 2.222219843214978396e-01 /* 3FCC71C5 1D8E78AF */
	kLg5 = 1.818357216161805012e-01 /* 3FC74664 96CB03DE */
	kLg6 = 1.531383769920937332e-01 /* 3FC39A09 D078C69F */
	kLg7 = 1.479819860511658591e-01 /* 3FC2F112 DF3E5244 */
)

// kLog1p returns log(1+f) - f for 1+f in ~[sqrt(2)/2, sqrt(2)].
func kLog1p(f float64) float64 {
	var hfsq, s, z, R, w, t1, t2 float64

	s = f / (2.0 + f)
	z = float64(s * s)
	w = float64(z * z)
	t1 = float64(w * (kLg2 + float64(w*(kLg4+float64(w*kLg6)))))
	t2 = float64(z * (kLg1 + float64(w*(kLg3+float64(w*(kLg5+float64(w*kLg7)))))))
	R = t2 + t1
	hfsq = float64(float64(0.5*f) * f)
	return float64(s * (hfsq + R))
}

// Log2 returns the base 2 logarithm of x, as V8's Math.log2.
func Log2(x float64) float64 {
	const (
		two54   = 1.80143985094819840000e+16 /* 0x43500000, 0x00000000 */
		ivln2hi = 1.44269504072144627571e+00 /* 0x3FF71547, 0x65200000 */
		ivln2lo = 1.67517131648865118353e-10 /* 0x3DE705FC, 0x2EEFA200 */
	)
	var f, hfsq, hi, lo, r, val_hi, val_lo, w, y float64
	var i, k int32

	bits := math.Float64bits(x)
	hx := int32(bits >> 32)
	lx := uint32(bits)

	k = 0
	if hx < 0x00100000 { /* x < 2**-1022  */
		if uint32(hx&0x7FFFFFFF)|lx == 0 {
			return math.Inf(-1) /* log(+-0)=-inf */
		}
		if hx < 0 {
			return math.NaN() /* log(-#) = NaN */
		}
		k -= 54
		x *= two54 /* subnormal number, scale up x */
		hx = getHighWord(x)
	}
	if hx >= 0x7FF00000 {
		return x + x
	}
	if hx == 0x3FF00000 && lx == 0 {
		return 0.0 /* log(1) = +0 */
	}
	k += (hx >> 20) - 1023
	hx &= 0x000FFFFF
	i = (hx + 0x95F64) & 0x100000
	x = setHighWord(x, uint32(hx|(i^0x3FF00000))) /* normalize x or x/2 */
	k += i >> 20
	y = float64(k)
	f = x - 1.0
	hfsq = float64(float64(0.5*f) * f)
	r = kLog1p(f)

	/* See ieee754.cc for the discussion of extra precision here. */
	hi = f - hfsq
	hi = setLowWord(hi, 0)
	lo = (f - hi) - hfsq + r
	val_hi = float64(hi * ivln2hi)
	val_lo = float64((lo+hi)*ivln2lo) + float64(lo*ivln2hi)

	/* spadd(val_hi, val_lo, y), except for not using double_t: */
	w = y + val_hi
	val_lo += (y - w) + val_hi
	val_hi = w

	return val_lo + val_hi
}

// Log10 returns the base 10 logarithm of x, as V8's Math.log10.
func Log10(x float64) float64 {
	const (
		two54     = 1.80143985094819840000e+16 /* 0x43500000, 0x00000000 */
		ivln10    = 4.34294481903251816668e-01
		log10_2hi = 3.01029995663611771306e-01 /* 0x3FD34413, 0x509F6000 */
		log10_2lo = 3.69423907715893078616e-13 /* 0x3D59FEF3, 0x11F12B36 */
	)
	var y float64
	var i, k int32

	bits := math.Float64bits(x)
	hx := int32(bits >> 32)
	lx := uint32(bits)

	k = 0
	if hx < 0x00100000 { /* x < 2**-1022  */
		if uint32(hx&0x7FFFFFFF)|lx == 0 {
			return math.Inf(-1) /* log(+-0)=-inf */
		}
		if hx < 0 {
			return math.NaN() /* log(-#) = NaN */
		}
		k -= 54
		x *= two54 /* subnormal number, scale up x */
		hx = getHighWord(x)
		lx = getLowWord(x)
	}
	if hx >= 0x7FF00000 {
		return x + x
	}
	if hx == 0x3FF00000 && lx == 0 {
		return 0.0 /* log(1) = +0 */
	}
	k += (hx >> 20) - 1023

	i = int32((uint32(k) & 0x80000000) >> 31)
	hx = (hx & 0x000FFFFF) | ((0x3FF - i) << 20)
	y = float64(k + i)
	x = setHighWord(x, uint32(hx))
	x = setLowWord(x, lx)

	z := float64(y*log10_2lo) + float64(ivln10*Log(x))
	return z + float64(y*log10_2hi)
}

// Cbrt returns the cube root of x, as V8's Math.cbrt.
func Cbrt(x float64) float64 {
	const (
		B1 = 715094163 /* B1 = (1023-1023/3-0.03306235651)*2**20 */
		B2 = 696219795 /* B2 = (1023-1023/3-54/3-0.03306235651)*2**20 */

		/* |1/cbrt(x) - p(x)| < 2**-23.5 (~[-7.93e-8, 7.929e-8]). */
		P0 = 1.87595182427177009643   /* 0x3FFE03E6, 0x0F61E692 */
		P1 = -1.88497979543377169875  /* 0xBFFE28E0, 0x92F02420 */
		P2 = 1.621429720105354466140  /* 0x3FF9F160, 0x4A49D6C2 */
		P3 = -0.758397934778766047437 /* 0xBFE844CB, 0xBEE751D9 */
		P4 = 0.145996192886612446982  /* 0x3FC2B000, 0xD4E4EDD7 */
	)
	var r, s, w float64
	t := 0.0

	bits := math.Float64bits(x)
	hx := uint32(bits >> 32)
	low := uint32(bits)
	sign := hx & 0x80000000 /* sign= sign(x) */
	hx ^= sign
	if hx >= 0x7FF00000 {
		return x + x /* cbrt(NaN,INF) is itself */
	}

	/*
	 * Rough cbrt to 5 bits. See ieee754.cc for the explanation.
	 */
	if hx < 0x00100000 { /* zero or subnormal? */
		if hx|low == 0 {
			return x /* cbrt(0) is itself */
		}
		t = setHighWord(t, 0x43500000) /* set t= 2**54 */
		t *= x
		high := uint32(getHighWord(t))
		t = insertWords(sign|((high&0x7FFFFFFF)/3+B2), 0)
	} else {
		t = insertWords(sign|(hx/3+B1), 0)
	}

	/*
	 * New cbrt to 23 bits:
	 *    cbrt(x) = t*cbrt(x/t**3) ~= t*P(t**3/x)
	 * where P(r) is a polynomial of degree 4 that approximates 1/cbrt(r)
	 * to within 2**-23.5 when |r - 1| < 1/10.
	 */
	r = float64(float64(t*t) * (t / x))
	t = float64(t * ((P0 + float64(r*(P1+float64(r*P2)))) + float64(float64(float64(r*r)*r)*(P3+float64(r*P4)))))

	/*
	 * Round t away from zero to 23 bits (sloppily except for ensuring that
	 * the result is larger in magnitude than cbrt(x) but not much more than
	 * 2 23-bit ulps larger).
	 */
	tb := math.Float64bits(t)
	tb = (tb + 0x80000000) & 0xFFFFFFFFC0000000
	t = math.Float64frombits(tb)

	/* one step Newton iteration to 53 bits with error < 0.667 ulps */
	s = float64(t * t)    /* t*t is exact */
	r = x / s             /* error <= 0.5 ulps; |r| < |t| */
	w = t + t             /* t+t is exact */
	r = (r - t) / (w + r) /* r-t is exact; w+r ~= 3*t */
	t = t + float64(t*r)  /* error <= 0.5 + 0.5/3 + epsilon */

	return t
}

// ---------------------------------------------------------------------------
// Hyperbolic functions.

// Cosh returns the hyperbolic cosine of x, as V8's Math.cosh.
func Cosh(x float64) float64 {
	const (
		KCOSH_OVERFLOW = 710.4758600739439
		one            = 1.0
		half           = 0.5
	)

	/* High word of |x|. */
	ix := getHighWord(x)
	ix &= 0x7FFFFFFF

	// |x| in [0,0.5*log2], return 1+expm1(|x|)^2/(2*exp(|x|))
	if ix < 0x3FD62E43 {
		t := Expm1(math.Abs(x))
		w := one + t
		// For |x| < 2^-55, cosh(x) = 1
		if ix < 0x3C800000 {
			return w
		}
		return one + float64(t*t)/(w+w)
	}

	// |x| in [0.5*log2, 22], return (exp(|x|)+1/exp(|x|)/2
	if ix < 0x40360000 {
		t := Exp(math.Abs(x))
		return float64(half*t) + half/t
	}

	// |x| in [22, log(maxdouble)], return half*exp(|x|)
	if ix < 0x40862E42 {
		return half * Exp(math.Abs(x))
	}

	// |x| in [log(maxdouble), overflowthreshold]
	if math.Abs(x) <= KCOSH_OVERFLOW {
		w := Exp(float64(half * math.Abs(x)))
		t := float64(half * w)
		return t * w
	}

	/* x is INF or NaN */
	if ix >= 0x7FF00000 {
		return x * x
	}

	// |x| > overflowthreshold.
	return vHuge * vHuge
}

// Sinh returns the hyperbolic sine of x, as V8's Math.sinh.
func Sinh(x float64) float64 {
	const (
		KSINH_OVERFLOW = 710.4758600739439
		TWO_M28        = 3.725290298461914e-9 // 2^-28, empty lower half
		LOG_MAXD       = 709.7822265625       // 0x40862E42 00000000, empty lower half
		shuge          = 1.0e307
	)

	h := 0.5
	if x < 0 {
		h = -0.5
	}
	// |x| in [0, 22]. return sign(x)*0.5*(E+E/(E+1))
	ax := math.Abs(x)
	if ax < 22 {
		// For |x| < 2^-28, sinh(x) = x
		if ax < TWO_M28 {
			return x
		}
		t := Expm1(ax)
		if ax < 1 {
			return h * (float64(2*t) - float64(t*t)/(t+1))
		}
		return h * (t + t/(t+1))
	}
	// |x| in [22, log(maxdouble)], return 0.5 * exp(|x|)
	if ax < LOG_MAXD {
		return h * Exp(ax)
	}
	// |x| in [log(maxdouble), overflowthreshold]
	// overflowthreshold = 710.4758600739426
	if ax <= KSINH_OVERFLOW {
		w := Exp(float64(0.5 * ax))
		t := float64(h * w)
		return t * w
	}
	// |x| > overflowthreshold or is NaN.
	// Return Infinity of the appropriate sign or NaN.
	return x * shuge
}

// Tanh returns the hyperbolic tangent of x, as V8's Math.tanh.
func Tanh(x float64) float64 {
	const (
		one = 1.0
		two = 2.0
	)
	var t, z float64

	jx := getHighWord(x)
	ix := jx & 0x7FFFFFFF

	/* x is INF or NaN */
	if ix >= 0x7FF00000 {
		if jx >= 0 {
			return one/x + one /* tanh(+-inf)=+-1 */
		}
		return one/x - one /* tanh(NaN) = NaN */
	}

	/* |x| < 22 */
	if ix < 0x40360000 { /* |x|<22 */
		if ix < 0x3E300000 { /* |x|<2**-28 */
			if vHuge+x > one {
				return x /* tanh(tiny) = tiny with inexact */
			}
		}
		if ix >= 0x3FF00000 { /* |x|>=1  */
			t = Expm1(float64(two * math.Abs(x)))
			z = one - two/(t+two)
		} else {
			t = Expm1(float64(-two * math.Abs(x)))
			z = -t / (t + two)
		}
		/* |x| >= 22, return +-1 */
	} else {
		z = vOne - vTiny /* raise inexact flag */
	}
	if jx >= 0 {
		return z
	}
	return -z
}
